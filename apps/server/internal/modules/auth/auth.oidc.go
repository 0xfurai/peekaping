package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"peekaping/internal/config"
	"peekaping/internal/installsettings"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/zap"
	"golang.org/x/oauth2"
)

const (
	// ssoCallbackPath is the web app's page the provider returns to, under the public URL
	ssoCallbackPath = "/sso/callback"
	// ssoFlowLifetime is how long someone may take to sign in at the provider
	ssoFlowLifetime = 10 * time.Minute
	// oidcRequestTimeout bounds each request to the provider
	oidcRequestTimeout = 10 * time.Second
	// oidcRetryAfter is how long a failed discovery is answered from memory, so that sign-ins at a
	// provider that is down don't queue up behind its timeout
	oidcRetryAfter = 5 * time.Second
	// ssoFlowPurpose is what the key of the flow tokens is derived for
	ssoFlowPurpose = "sso-flow"
)

var (
	// ErrSSOOff is for an SSO request to an install that has no provider set up
	ErrSSOOff = errors.New("SSO is not set up on this server")
	// ErrSSOUnavailable is for a provider that can't be reached or whose discovery document can't be used
	ErrSSOUnavailable = errors.New("the SSO provider could not be reached")
	// ErrSSOExpired is for a sign-in that took too long, was started in another browser or was tampered with
	ErrSSOExpired = errors.New("this sign-in has expired or was not started in this browser")
	// ErrSSORefused is for a code or an ID token that the provider or the server did not accept
	ErrSSORefused = errors.New("the SSO provider's answer was not accepted")
)

// SSOIdentity is a user as the provider vouches for them
type SSOIdentity struct {
	Issuer, Subject, Email string
	// EmailVerified is whether the provider says the user owns the address
	EmailVerified bool
}

// SSOFlow is a sign-in that was started: where to send the browser, and the token that proves in
// the callback that this browser started it
type SSOFlow struct {
	AuthorizationURL, Token string
}

// ssoFlowClaims are what a sign-in has to remember until the provider returns. They travel in a
// token that the server signs and the browser keeps, so nothing is stored and any api replica can
// finish what another started. The browser may read them: they are secrets of its own sign-in.
type ssoFlowClaims struct {
	State       string `json:"state"`
	Nonce       string `json:"nonce"`
	Verifier    string `json:"verifier"`
	RedirectURL string `json:"redirect"`
	jwt.RegisteredClaims
}

// OIDCClient talks to the install's OpenID Connect provider: the authorization code flow with PKCE,
// a state and a nonce. It says who the provider signed in, and nothing about accounts.
type OIDCClient struct {
	settings config.OIDC
	install  *installsettings.Resolver
	tokens   *TokenMaker
	logger   *zap.SugaredLogger
	http     *http.Client

	mu       sync.Mutex
	provider *oidc.Provider
	failedAt time.Time
}

func NewOIDCClient(cfg *config.Config, install *installsettings.Resolver, tokens *TokenMaker, logger *zap.SugaredLogger) *OIDCClient {
	return &OIDCClient{
		settings: cfg.OIDC(), install: install, tokens: tokens,
		logger: logger.Named("[sso]"), http: &http.Client{Timeout: oidcRequestTimeout, CheckRedirect: refuseDowngrade},
	}
}

// Enabled is whether the install has a provider. A nil client is an install without one.
func (c *OIDCClient) Enabled() bool { return c != nil && c.settings.Enabled() }

// ProviderName is how the sign-in button names the provider, or nil without one
func (c *OIDCClient) ProviderName() *string {
	if !c.Enabled() {
		return nil
	}
	name := c.settings.ProviderName
	return &name
}

// discover returns the provider, reading its discovery document on the first sign-in and not at
// startup: a provider that is down must not keep Peekaping from monitoring. It is kept once read.
func (c *OIDCClient) discover() (*oidc.Provider, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.provider != nil {
		return c.provider, nil
	}
	if time.Since(c.failedAt) < oidcRetryAfter {
		return nil, ErrSSOUnavailable
	}
	// Not the request's context: a visitor who leaves must not fail the discovery for the others
	ctx, cancel := context.WithTimeout(oidc.ClientContext(context.Background(), c.http), oidcRequestTimeout)
	defer cancel()
	provider, err := oidc.NewProvider(ctx, c.settings.IssuerURL)
	if err != nil {
		c.failedAt = time.Now()
		c.logger.Errorw("Failed to read the SSO provider's discovery document. OIDC_ISSUER_URL must be exactly the issuer the provider states, with or without the slash at the end", "error", err)
		return nil, ErrSSOUnavailable
	}
	if err := c.checkTransport(provider); err != nil {
		c.failedAt = time.Now()
		c.logger.Errorw("The SSO provider's discovery document can't be used", "error", err)
		return nil, ErrSSOUnavailable
	}
	c.provider = provider
	return provider, nil
}

// checkTransport refuses a provider that is reached over https and names an endpoint that is not: the
// client's secret and the tokens would travel in the clear. An issuer that is http itself is the
// operator's choice, as for a provider on the same network, and is only warned about.
func (c *OIDCClient) checkTransport(provider *oidc.Provider) error {
	if !isHTTPS(c.settings.IssuerURL) {
		c.logger.Warnw("OIDC_ISSUER_URL is http: the client secret and the tokens of SSO sign-ins travel unencrypted, so use it only on a network you trust")
		return nil
	}
	var document struct {
		Keys string `json:"jwks_uri"`
	}
	if err := provider.Claims(&document); err != nil {
		return err
	}
	endpoint := provider.Endpoint()
	for _, address := range []string{endpoint.AuthURL, endpoint.TokenURL, document.Keys, provider.UserInfoEndpoint()} {
		if address != "" && !isHTTPS(address) {
			return fmt.Errorf("the issuer is https, but its endpoint %s is not", address)
		}
	}
	return nil
}

func isHTTPS(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && parsed.Scheme == "https"
}

// refuseDowngrade stops a redirect of the provider from https to http, which would carry the
// client's secret or a token on in the clear
func refuseDowngrade(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
		return errors.New("the provider redirects from https to http")
	}
	return nil
}

func (c *OIDCClient) oauth(provider *oidc.Provider, redirectURL string) *oauth2.Config {
	return &oauth2.Config{
		ClientID: c.settings.ClientID, ClientSecret: c.settings.ClientSecret,
		Endpoint: provider.Endpoint(), RedirectURL: redirectURL, Scopes: c.settings.Scopes,
	}
}

// Start begins a sign-in
func (c *OIDCClient) Start(ctx context.Context) (*SSOFlow, error) {
	if !c.Enabled() {
		return nil, ErrSSOOff
	}
	provider, err := c.discover()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	claims := ssoFlowClaims{
		State: rand.Text(), Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier(),
		RedirectURL:      strings.TrimRight(c.install.PublicURL(ctx), "/") + ssoCallbackPath,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(now.Add(ssoFlowLifetime))},
	}
	token, err := c.tokens.signFor(ctx, ssoFlowPurpose, claims)
	if err != nil {
		return nil, err
	}
	return &SSOFlow{
		AuthorizationURL: c.oauth(provider, claims.RedirectURL).AuthCodeURL(claims.State, oidc.Nonce(claims.Nonce), oauth2.S256ChallengeOption(claims.Verifier)),
		Token:            token,
	}, nil
}

// Finish spends the code the provider returned with and says who signed in. flowToken is what Start
// gave this browser. The provider accepts a code once, so a replayed callback is refused there.
func (c *OIDCClient) Finish(ctx context.Context, flowToken, state, code string) (*SSOIdentity, error) {
	if !c.Enabled() {
		return nil, ErrSSOOff
	}
	var flow ssoFlowClaims
	if err := c.tokens.verifyFor(ctx, ssoFlowPurpose, flowToken, &flow); err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(flow.State), []byte(state)) != 1 {
		return nil, ErrSSOExpired
	}
	provider, err := c.discover()
	if err != nil {
		return nil, err
	}
	ctx = oidc.ClientContext(ctx, c.http)
	tokens, err := c.oauth(provider, flow.RedirectURL).Exchange(ctx, code, oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		// The error may quote the provider's answer, which holds no token when it is an error
		c.logger.Warnw("The SSO provider did not accept a sign-in's code", "error", err)
		return nil, ErrSSORefused
	}
	idToken, err := c.verifiedIDToken(ctx, provider, tokens, flow.Nonce)
	if err != nil {
		c.logger.Warnw("The ID token of an SSO sign-in was refused", "error", err)
		return nil, ErrSSORefused
	}
	return c.identity(ctx, provider, tokens, idToken)
}

func (c *OIDCClient) verifiedIDToken(ctx context.Context, provider *oidc.Provider, tokens *oauth2.Token, nonce string) (*oidc.IDToken, error) {
	raw, ok := tokens.Extra("id_token").(string)
	if !ok || raw == "" {
		return nil, errors.New("the provider returned no ID token")
	}
	idToken, err := provider.Verifier(&oidc.Config{ClientID: c.settings.ClientID}).Verify(ctx, raw)
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(nonce)) != 1 {
		return nil, errors.New("the nonce is not the one of this sign-in")
	}
	if idToken.Subject == "" {
		return nil, errors.New("the subject is empty")
	}
	return idToken, nil
}

// emailClaims are the claims about the address. Some providers send email_verified as a string.
type emailClaims struct {
	Email    string `json:"email"`
	Verified any    `json:"email_verified"`
}

func (e emailClaims) verified() bool {
	switch v := e.Verified.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(v, "true")
	}
	return false
}

// identity reads the address from the ID token, and from the userinfo endpoint when the ID token
// doesn't hold it or doesn't say whether it is verified (Authelia, for one, leaves both out)
func (c *OIDCClient) identity(ctx context.Context, provider *oidc.Provider, tokens *oauth2.Token, idToken *oidc.IDToken) (*SSOIdentity, error) {
	var claims emailClaims
	if err := idToken.Claims(&claims); err != nil {
		c.logger.Warnw("The claims of an SSO sign-in's ID token can't be read", "error", err)
		return nil, ErrSSORefused
	}
	if (claims.Email == "" || claims.Verified == nil) && provider.UserInfoEndpoint() != "" {
		info, err := c.userInfo(ctx, provider, tokens, idToken.Subject)
		if err != nil {
			// The ID token stands on its own: without a verified address the sign-in is refused later
			c.logger.Warnw("The SSO provider's userinfo can't be used", "error", err)
		} else if info.Email != "" && (claims.Email == "" || strings.EqualFold(claims.Email, info.Email)) {
			claims = info
		}
	}
	return &SSOIdentity{
		Issuer: idToken.Issuer, Subject: idToken.Subject,
		Email: strings.TrimSpace(claims.Email), EmailVerified: claims.verified() || c.settings.TrustEmail,
	}, nil
}

func (c *OIDCClient) userInfo(ctx context.Context, provider *oidc.Provider, tokens *oauth2.Token, subject string) (emailClaims, error) {
	var claims emailClaims
	info, err := provider.UserInfo(ctx, oauth2.StaticTokenSource(tokens))
	if err != nil {
		return claims, err
	}
	// The answer must be about the user of the ID token (OpenID Connect Core, 5.3.2)
	if info.Subject != subject {
		return claims, errors.New("userinfo is about another user than the ID token")
	}
	return claims, info.Claims(&claims)
}

// keyFor derives the key that signs one purpose's tokens from the install's access token secret, so
// that no token of one kind is ever accepted as another
func (maker *TokenMaker) keyFor(ctx context.Context, purpose string) ([]byte, error) {
	secret, err := maker.accessSecret(ctx)
	if err != nil {
		return nil, err
	}
	return deriveKey(secret, purpose), nil
}

func deriveKey(secret, purpose string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(purpose))
	return mac.Sum(nil)
}

func (maker *TokenMaker) signFor(ctx context.Context, purpose string, claims jwt.Claims) (string, error) {
	key, err := maker.keyFor(ctx, purpose)
	if err != nil {
		return "", err
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(key)
}

// verifyFor reads a token that signFor made for the purpose, or returns ErrSSOExpired
func (maker *TokenMaker) verifyFor(ctx context.Context, purpose, token string, claims jwt.Claims) error {
	key, err := maker.keyFor(ctx, purpose)
	if err != nil {
		return err
	}
	_, err = jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return ErrSSOExpired
	}
	return nil
}
