package apitest

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"peekaping/internal/config"
	"peekaping/internal/modules/auth"
	"peekaping/internal/modules/workspace"
	"peekaping/internal/smtpclient/smtptest"

	"github.com/golang-jwt/jwt/v5"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

// PP-38: SSO sign-in with an OpenID Connect provider.

const (
	ssoStartPath    = "/api/v1/auth/sso/start"
	ssoCallbackPath = "/api/v1/auth/sso/callback"
	ssoTwoFAPath    = "/api/v1/auth/sso/2fa"
	ssoClientID     = "peekaping"
	ssoClientSecret = "client-secret"
)

// provider is an OpenID Connect provider. It checks what a real one checks: the client, the redirect
// address, the PKCE verifier and that a code is spent once.
type provider struct {
	*httptest.Server
	key *rsa.PrivateKey

	mu    sync.Mutex
	codes map[string]grant
	// userinfo is what the userinfo endpoint answers
	userinfo map[string]any
	// change alters the ID token's claims before it is signed
	change func(jwt.MapClaims)
	// signWith signs the ID token instead of key
	signWith *rsa.PrivateKey
}

type grant struct {
	claims                 jwt.MapClaims
	challenge, redirectURI string
}

func newProvider(t *testing.T) *provider {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	p := &provider{key: key, codes: map[string]grant{}}
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, status int, body any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{
			"issuer": p.URL, "authorization_endpoint": p.URL + "/authorize", "token_endpoint": p.URL + "/token",
			"jwks_uri": p.URL + "/keys", "userinfo_endpoint": p.URL + "/userinfo",
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		answer(w, http.StatusOK, map[string]any{"keys": []map[string]any{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "k1",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, _ *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		answer(w, http.StatusOK, p.userinfo)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		id, secret, _ := r.BasicAuth()
		p.mu.Lock()
		defer p.mu.Unlock()
		code := r.FormValue("code")
		given, ok := p.codes[code]
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if !ok || id != ssoClientID || secret != ssoClientSecret || r.FormValue("redirect_uri") != given.redirectURI ||
			base64.RawURLEncoding.EncodeToString(sum[:]) != given.challenge {
			answer(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
			return
		}
		delete(p.codes, code)
		if p.change != nil {
			p.change(given.claims)
		}
		signer := p.key
		if p.signWith != nil {
			signer = p.signWith
		}
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, given.claims)
		token.Header["kid"] = "k1"
		signed, err := token.SignedString(signer)
		if err != nil {
			answer(w, http.StatusInternalServerError, nil)
			return
		}
		answer(w, http.StatusOK, map[string]any{"access_token": "at", "token_type": "Bearer", "expires_in": 60, "id_token": signed})
	})
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

func withSSO(p *provider) func(*config.Config) {
	return func(cfg *config.Config) {
		cfg.OIDCIssuerURL, cfg.OIDCClientID, cfg.OIDCClientSecret = p.URL, ssoClientID, ssoClientSecret
		cfg.OIDCProviderName = "Home ID"
	}
}

func withAutoCreate(cfg *config.Config)       { cfg.OIDCAutoCreateUsers = true }
func withTrustedEmail(cfg *config.Config)     { cfg.OIDCTrustEmail = true }
func withoutPasswordLogin(cfg *config.Config) { cfg.DisablePasswordLogin = true }
func person(subject, email string) jwt.MapClaims {
	return jwt.MapClaims{"sub": subject, "email": email, "email_verified": true}
}

// approve is the person signing in at the provider's page: it returns the code and the state the
// provider sends the browser back with
func (p *provider) approve(t *testing.T, authorizationURL string, claims jwt.MapClaims) (code, state string) {
	t.Helper()
	parsed, err := url.Parse(authorizationURL)
	require.NoError(t, err)
	query := parsed.Query()
	require.Equal(t, p.URL+"/authorize", parsed.Scheme+"://"+parsed.Host+parsed.Path)
	require.Equal(t, "code", query.Get("response_type"))
	require.Equal(t, "S256", query.Get("code_challenge_method"))
	require.Equal(t, clientURL+"/sso/callback", query.Get("redirect_uri"))
	now := time.Now()
	full := jwt.MapClaims{"iss": p.URL, "aud": ssoClientID, "iat": now.Unix(), "exp": now.Add(time.Minute).Unix(), "nonce": query.Get("nonce")}
	for name, value := range claims {
		full[name] = value
	}
	code = rand.Text()
	p.mu.Lock()
	defer p.mu.Unlock()
	p.codes[code] = grant{claims: full, challenge: query.Get("code_challenge"), redirectURI: query.Get("redirect_uri")}
	return code, query.Get("state")
}

type ssoFlow struct {
	AuthorizationURL string `json:"authorizationUrl"`
	Flow             string `json:"flow"`
}

type ssoSession struct {
	Login      *registered `json:"login"`
	TwoFAToken *string     `json:"twoFaToken"`
}

func (a *app) startSSO(t *testing.T) ssoFlow {
	t.Helper()
	return decode[ssoFlow](t, a.request(t, http.MethodPost, ssoStartPath, nil), http.StatusOK)
}

// ssoAs signs the person in at the provider and finishes the sign-in here
func (a *app) ssoAs(t *testing.T, p *provider, claims jwt.MapClaims, inviteToken string) *httptest.ResponseRecorder {
	t.Helper()
	flow := a.startSSO(t)
	code, state := p.approve(t, flow.AuthorizationURL, claims)
	return a.request(t, http.MethodPost, ssoCallbackPath, map[string]any{"flow": flow.Flow, "state": state, "code": code, "inviteToken": inviteToken})
}

func (a *app) ssoSignedIn(t *testing.T, p *provider, claims jwt.MapClaims, inviteToken string) credentials {
	t.Helper()
	session := decode[ssoSession](t, a.ssoAs(t, p, claims, inviteToken), http.StatusOK)
	require.NotNil(t, session.Login)
	require.Nil(t, session.TwoFAToken)
	return bearer(session.Login.AccessToken)
}

func requireSSOError(t *testing.T, w *httptest.ResponseRecorder, status int, code auth.SSOErrorCode) {
	t.Helper()
	require.Equal(t, status, w.Code, w.Body.String())
	var body auth.SSOErrorResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, code, body.Error.Code)
}

type ssoConfig struct {
	SSOProviderName *string `json:"ssoProviderName"`
	PasswordLogin   bool    `json:"passwordLogin"`
	SignupOpen      bool    `json:"signupOpen"`
}

func (a *app) ssoConfig(t *testing.T) ssoConfig {
	t.Helper()
	return decode[ssoConfig](t, a.request(t, http.MethodGet, configPath, nil), http.StatusOK)
}

func TestSSO_IsOffWithoutAProvider(t *testing.T) {
	a := newAppWithAdmin(t)

	got := a.ssoConfig(t)

	assert.Nil(t, got.SSOProviderName)
	assert.True(t, got.PasswordLogin)
	assert.Equal(t, http.StatusNotFound, a.request(t, http.MethodPost, ssoStartPath, nil).Code)
	assert.Equal(t, http.StatusNotFound, a.request(t, http.MethodPost, ssoCallbackPath, map[string]any{"flow": "f", "state": "s", "code": "c"}).Code)
}

func TestSSO_TheFirstSignInLinksTheAccountWithTheVerifiedEmail(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend func(*config.Config)) {
		p := newProvider(t)
		a := newAppWithAdmin(t, backend, selfHosted, withSSO(p))
		require.Equal(t, "Home ID", *a.ssoConfig(t).SSOProviderName)
		admin := a.meOf(t, a.asAdmin)

		me := a.meOf(t, a.ssoSignedIn(t, p, person("u1", strings.ToUpper(adminEmail)), ""))

		assert.Equal(t, admin.User.ID, me.User.ID)
		assert.Equal(t, admin.Workspaces, me.Workspaces)
		assert.Equal(t, 1, a.count(t, "users"))
		assert.Equal(t, 1, a.count(t, "user_identities"))

		// From then on the identity decides: another address, unverified, is still the same person
		again := a.meOf(t, a.ssoSignedIn(t, p, jwt.MapClaims{"sub": "u1", "email": "new@example.com", "email_verified": false}, ""))
		assert.Equal(t, admin.User.ID, again.User.ID)
		assert.Equal(t, adminEmail, again.User.Email)

		// The provider's user was made anew: the verified address gives them the account
		anew := a.meOf(t, a.ssoSignedIn(t, p, person("u2", adminEmail), ""))
		assert.Equal(t, admin.User.ID, anew.User.ID)
		assert.Equal(t, 1, a.count(t, "user_identities"))

		// The password still works
		assert.Equal(t, http.StatusOK, a.login(t, map[string]any{"email": adminEmail, "password": adminPassword}).Code)
	})
}

func TestSSO_AnEmailTheProviderDoesNotVouchForOpensNoAccount(t *testing.T) {
	p := newProvider(t)
	a := newAppWithAdmin(t, selfHosted, withSSO(p), withAutoCreate)

	for name, claims := range map[string]jwt.MapClaims{
		"says it is not verified": {"sub": "u1", "email": adminEmail, "email_verified": false},
		"says nothing":            {"sub": "u1", "email": adminEmail},
		"says so as text":         {"sub": "u1", "email": adminEmail, "email_verified": "false"},
	} {
		t.Run(name, func(t *testing.T) {
			requireSSOError(t, a.ssoAs(t, p, claims, ""), http.StatusForbidden, auth.SSOEmailUnverified)
		})
	}
	requireSSOError(t, a.ssoAs(t, p, jwt.MapClaims{"sub": "u1"}, ""), http.StatusForbidden, auth.SSONoEmail)
	assert.Equal(t, 0, a.count(t, "user_identities"))
	assert.Equal(t, 1, a.count(t, "users"))
}

func TestSSO_TrustEmailAcceptsAProviderThatDoesNotSayTheEmailIsVerified(t *testing.T) {
	p := newProvider(t)
	a := newAppWithAdmin(t, selfHosted, withSSO(p), withTrustedEmail)

	me := a.meOf(t, a.ssoSignedIn(t, p, jwt.MapClaims{"sub": "u1", "email": adminEmail}, ""))

	assert.Equal(t, adminEmail, me.User.Email)
}

func TestSSO_ReadsTheEmailFromUserinfoWhenTheIDTokenHasNone(t *testing.T) {
	p := newProvider(t)
	a := newAppWithAdmin(t, selfHosted, withSSO(p))

	p.userinfo = map[string]any{"sub": "someone-else", "email": adminEmail, "email_verified": true}
	requireSSOError(t, a.ssoAs(t, p, jwt.MapClaims{"sub": "u1"}, ""), http.StatusForbidden, auth.SSONoEmail)

	// The verified address of userinfo says nothing about another address in the ID token
	p.userinfo = map[string]any{"sub": "u1", "email": "other@example.com", "email_verified": true}
	requireSSOError(t, a.ssoAs(t, p, jwt.MapClaims{"sub": "u1", "email": adminEmail}, ""), http.StatusForbidden, auth.SSOEmailUnverified)

	p.userinfo = map[string]any{"sub": "u1", "email": adminEmail, "email_verified": true}
	assert.Equal(t, adminEmail, a.meOf(t, a.ssoSignedIn(t, p, jwt.MapClaims{"sub": "u1"}, "")).User.Email)
}

func TestSSO_SomeoneWithoutAnAccountIsRefusedUnlessAccountsAreMade(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend func(*config.Config)) {
		p := newProvider(t)
		a := newAppWithAdmin(t, backend, selfHosted, withSSO(p))
		requireSSOError(t, a.ssoAs(t, p, person("u1", "new@example.com"), ""), http.StatusForbidden, auth.SSONoAccount)
		assert.Equal(t, 1, a.count(t, "users"))

		b := newAppWithAdmin(t, backend, selfHosted, withSSO(p), withAutoCreate)
		creds := b.ssoSignedIn(t, p, person("u1", "new@example.com"), "")
		me := b.meOf(t, creds)
		assert.Equal(t, "new@example.com", me.User.Email)
		assert.False(t, me.User.InstanceAdmin)
		require.Len(t, me.Workspaces, 1)
		assert.Equal(t, "member", me.Workspaces[0].Role)
		assert.Equal(t, b.meOf(t, b.asAdmin).Workspaces[0].ID, me.Workspaces[0].ID)

		// The account has no password, and none signs in to it
		assert.Equal(t, http.StatusBadRequest, b.login(t, map[string]any{"email": "new@example.com", "password": ""}).Code)
		assert.Equal(t, http.StatusUnauthorized, b.login(t, map[string]any{"email": "new@example.com", "password": adminPassword}).Code)
		assert.False(t, me.User.HasPassword)
		assert.True(t, b.meOf(t, b.asAdmin).User.HasPassword)
	})
}

func TestSSO_AnAutoCreatedUserCountsAgainstTheMembersLimit(t *testing.T) {
	p := newProvider(t)
	a := newAppWithAdmin(t, selfHosted, withSSO(p), withAutoCreate, func(cfg *config.Config) { cfg.WorkspaceLimitMembers = 1 })

	w := a.ssoAs(t, p, person("u1", "new@example.com"), "")

	assert.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "LIMIT_REACHED")
	assert.Equal(t, 1, a.count(t, "users"))
}

func TestSSO_TheInstallsFirstUserBecomesItsOwnerAndInstanceAdmin(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend func(*config.Config)) {
		p := newProvider(t)
		a := newApp(t, backend, selfHosted, withSSO(p), withoutPasswordLogin)

		me := a.meOf(t, a.ssoSignedIn(t, p, person("u1", adminEmail), ""))

		assert.True(t, me.User.InstanceAdmin)
		require.Len(t, me.Workspaces, 1)
		assert.Equal(t, "owner", me.Workspaces[0].Role)
		requireSSOError(t, a.ssoAs(t, p, person("u2", "second@example.com"), ""), http.StatusForbidden, auth.SSONoAccount)
	})
}

func TestSSO_AnInviteGivesTheNewUserItsWorkspaceAndRole(t *testing.T) {
	p := newProvider(t)
	a := newAppWithAdmin(t, selfHosted, withSSO(p))
	invite := decode[struct {
		Token string `json:"token"`
	}](t, a.request(t, http.MethodPost, "/api/v1/workspace/invites", map[string]any{"email": "bob@example.com", "role": "admin"}, a.asAdmin), http.StatusCreated)

	other := a.ssoAs(t, p, person("u9", "eve@example.com"), invite.Token)
	assert.Equal(t, http.StatusForbidden, other.Code, "the invite is for another address")
	assert.Equal(t, 1, a.count(t, "users"))

	me := a.meOf(t, a.ssoSignedIn(t, p, person("u1", "bob@example.com"), invite.Token))
	require.Len(t, me.Workspaces, 1)
	assert.Equal(t, "admin", me.Workspaces[0].Role)
	assert.False(t, me.User.InstanceAdmin)

	spent := a.ssoAs(t, p, person("u9", "bob2@example.com"), invite.Token)
	assert.Equal(t, http.StatusGone, spent.Code)
}

func TestSSO_OpenSignupGivesANewUserAWorkspaceOfTheirOwnThatRuns(t *testing.T) {
	p := newProvider(t)
	mail := smtptest.Start(t)
	a := newAppWithAdmin(t, withOpenSignup(mail), withSSO(p))

	me := a.meOf(t, a.ssoSignedIn(t, p, person("u1", "new@example.com"), ""))

	require.Len(t, me.Workspaces, 1)
	assert.Equal(t, "owner", me.Workspaces[0].Role)
	assert.False(t, me.Workspaces[0].Suspended)
	assert.NotEqual(t, a.meOf(t, a.asAdmin).Workspaces[0].ID, me.Workspaces[0].ID)
}

func TestSSO_OpenSignupsAreLimitedPerClientAddress(t *testing.T) {
	p := newProvider(t)
	mail := smtptest.Start(t)
	a := newAppWithAdmin(t, withOpenSignup(mail), withSSO(p))
	var last *httptest.ResponseRecorder
	made := 0
	for i := range 6 {
		last = a.ssoAs(t, p, person(fmt.Sprintf("u%d", i), fmt.Sprintf("new%d@example.com", i)), "")
		if last.Code == http.StatusOK {
			made++
		}
	}

	assert.Equal(t, http.StatusTooManyRequests, last.Code, last.Body.String())
	assert.Equal(t, made+1, a.count(t, "users"))
	a.ssoSignedIn(t, p, person("u0", "new0@example.com"), "") // whoever has an account still gets in
}

func TestSSO_NoAccountIsMadeWithoutAWorkspaceToJoin(t *testing.T) {
	p := newProvider(t)
	a := newAppWithAdmin(t, selfHosted, withSSO(p), withAutoCreate)
	require.NoError(t, a.container.Invoke(func(db *bun.DB) error {
		_, err := db.NewRaw("DELETE FROM workspaces").Exec(t.Context())
		return err
	}))

	requireSSOError(t, a.ssoAs(t, p, person("u1", "new@example.com"), ""), http.StatusForbidden, auth.SSONoAccount)

	assert.Equal(t, 1, a.count(t, "users"))
}

// Whoever signed up with someone else's address must not share the account with its owner
func TestSSO_AnAccountWhoseAddressWasNeverVerifiedIsNotLinked(t *testing.T) {
	p := newProvider(t)
	mail := smtptest.Start(t)
	a := newAppWithAdmin(t, withOpenSignup(mail), withSSO(p))
	a.signedUp(t, "victim@example.com")

	requireSSOError(t, a.ssoAs(t, p, person("u1", "victim@example.com"), ""), http.StatusForbidden, auth.SSOAccountUnverified)

	a.verifyWithMail(t, mail, "victim@example.com")
	a.ssoSignedIn(t, p, person("u1", "victim@example.com"), "")
}

func TestSSO_ADisabledAccountIsRefused(t *testing.T) {
	p := newProvider(t)
	a := newAppWithAdmin(t, selfHosted, withSSO(p))
	a.createUser(t, "bob@example.com")
	disable := func(on bool) {
		require.NoError(t, a.container.Invoke(func(db *bun.DB) error {
			_, err := db.Exec("UPDATE users SET active = ? WHERE email = 'bob@example.com'", !on)
			return err
		}))
	}

	disable(true)
	requireSSOError(t, a.ssoAs(t, p, person("u1", "bob@example.com"), ""), http.StatusForbidden, auth.SSOAccountDisabled)
	disable(false)
	a.ssoSignedIn(t, p, person("u1", "bob@example.com"), "")
	disable(true)
	requireSSOError(t, a.ssoAs(t, p, person("u1", "bob@example.com"), ""), http.StatusForbidden, auth.SSOAccountDisabled)
}

func TestSSO_AnAccountWithTwoFactorOnIsAskedForItsCode(t *testing.T) {
	p := newProvider(t)
	a := newAppWithAdmin(t, selfHosted, withSSO(p))
	w := a.request(t, http.MethodPost, "/api/v1/auth/2fa/setup", map[string]any{"email": adminEmail, "password": adminPassword}, a.asAdmin)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var setup struct {
		Secret string `json:"secret"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &setup))
	code := func() string {
		code, err := totp.GenerateCode(setup.Secret, time.Now())
		require.NoError(t, err)
		return code
	}
	// Linked before 2FA goes on. Someone else gets the address at the provider later
	a.ssoSignedIn(t, p, person("u0", adminEmail), "")
	require.Equal(t, http.StatusOK, a.request(t, http.MethodPost, "/api/v1/auth/2fa/verify", map[string]any{"email": adminEmail, "code": code()}, a.asAdmin).Code)
	subject := func() (subject string) {
		require.NoError(t, a.container.Invoke(func(db *bun.DB) error {
			return db.NewRaw("SELECT subject FROM user_identities").Scan(t.Context(), &subject)
		}))
		return subject
	}

	session := decode[ssoSession](t, a.ssoAs(t, p, person("u1", adminEmail), ""), http.StatusOK)
	require.Nil(t, session.Login, "no session before the code")
	require.NotNil(t, session.TwoFAToken)
	finish := func(token, code string) *httptest.ResponseRecorder {
		return a.request(t, http.MethodPost, ssoTwoFAPath, map[string]any{"twoFaToken": token, "code": code})
	}

	assert.Equal(t, http.StatusUnauthorized, a.request(t, http.MethodGet, "/api/v1/me", nil, bearer(*session.TwoFAToken)).Code, "the token is no session")
	requireSSOError(t, finish(a.accessToken, code()), http.StatusBadRequest, auth.SSOExpired)
	requireSSOError(t, finish(a.startSSO(t).Flow, code()), http.StatusBadRequest, auth.SSOExpired)
	requireSSOError(t, finish(*session.TwoFAToken, "abcdef"), http.StatusBadRequest, auth.SSOWrongCode)
	assert.Equal(t, "u0", subject(), "a sign-in without the code changes no link")
	login := decode[registered](t, finish(*session.TwoFAToken, code()), http.StatusOK)
	assert.Equal(t, "u1", subject())

	// Two users of the provider sign in, and the one who came later is linked first
	older := decode[ssoSession](t, a.ssoAs(t, p, person("u2", adminEmail), ""), http.StatusOK)
	newer := decode[ssoSession](t, a.ssoAs(t, p, person("u3", adminEmail), ""), http.StatusOK)
	require.Equal(t, http.StatusOK, finish(*newer.TwoFAToken, code()).Code)
	requireSSOError(t, finish(*older.TwoFAToken, code()), http.StatusBadRequest, auth.SSOExpired)
	assert.Equal(t, "u3", subject(), "the older sign-in does not take the newer link's place")
	assert.Equal(t, adminEmail, a.meOf(t, bearer(login.AccessToken)).User.Email)

	for range 10 {
		finish(*session.TwoFAToken, "abcdef")
	}
	limited := finish(*session.TwoFAToken, code())
	assert.Equal(t, http.StatusTooManyRequests, limited.Code, "guessing is limited per account")
	wait, err := strconv.Atoi(limited.Header().Get("Retry-After"))
	require.NoError(t, err)
	assert.Greater(t, wait, 500, "Retry-After is the account's whole wait of 10 minutes")
}

func TestSSO_ACallbackThatThisBrowserDidNotStartIsRefused(t *testing.T) {
	p := newProvider(t)
	a := newAppWithAdmin(t, selfHosted, withSSO(p))
	callback := func(flow, state, code string) *httptest.ResponseRecorder {
		return a.request(t, http.MethodPost, ssoCallbackPath, map[string]any{"flow": flow, "state": state, "code": code})
	}
	mine, theirs := a.startSSO(t), a.startSSO(t)
	code, state := p.approve(t, theirs.AuthorizationURL, person("u1", adminEmail))
	_, myState := p.approve(t, mine.AuthorizationURL, person("u1", adminEmail))

	requireSSOError(t, callback(mine.Flow, state, code), http.StatusBadRequest, auth.SSOExpired)
	// Another sign-in's code fails the PKCE check even with this browser's own state
	requireSSOError(t, callback(mine.Flow, myState, code), http.StatusBadRequest, auth.SSORefused)
	requireSSOError(t, callback(a.accessToken, state, code), http.StatusBadRequest, auth.SSOExpired)
	requireSSOError(t, callback(theirs.Flow+"x", state, code), http.StatusBadRequest, auth.SSOExpired)

	require.Equal(t, http.StatusOK, callback(theirs.Flow, state, code).Code)
	requireSSOError(t, callback(theirs.Flow, state, code), http.StatusBadRequest, auth.SSORefused)
}

func TestSSO_AnIDTokenThatIsNotForThisSignInIsRefused(t *testing.T) {
	p := newProvider(t)
	a := newAppWithAdmin(t, selfHosted, withSSO(p))
	for name, change := range map[string]func(jwt.MapClaims){
		"another client's": func(c jwt.MapClaims) { c["aud"] = "other-app" },
		"another issuer's": func(c jwt.MapClaims) { c["iss"] = "https://evil.example.com" },
		"expired":          func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() },
		"another nonce":    func(c jwt.MapClaims) { c["nonce"] = "other" },
		"no nonce":         func(c jwt.MapClaims) { delete(c, "nonce") },
		"no subject":       func(c jwt.MapClaims) { c["sub"] = "" },
	} {
		t.Run(name, func(t *testing.T) {
			p.change = change
			requireSSOError(t, a.ssoAs(t, p, person("u1", adminEmail), ""), http.StatusBadRequest, auth.SSORefused)
		})
	}
	p.change = nil
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	p.signWith = other
	requireSSOError(t, a.ssoAs(t, p, person("u1", adminEmail), ""), http.StatusBadRequest, auth.SSORefused)
}

func TestSSO_AProviderThatIsDownKeepsNothingElseFromWorking(t *testing.T) {
	p := newProvider(t)
	p.Close()

	a := newAppWithAdmin(t, selfHosted, withSSO(p))

	requireSSOError(t, a.request(t, http.MethodPost, ssoStartPath, nil), http.StatusBadGateway, auth.SSOUnavailable)
	assert.Equal(t, http.StatusOK, a.login(t, map[string]any{"email": adminEmail, "password": adminPassword}).Code)
}

func TestSSO_PasswordsCanBeTurnedOff(t *testing.T) {
	p := newProvider(t)
	first := newAppWithAdmin(t, selfHosted, withSSO(p))
	a := newReplica(t, first, selfHosted, withSSO(p), withoutPasswordLogin)

	assert.False(t, a.ssoConfig(t).PasswordLogin)
	assert.False(t, a.ssoConfig(t).SignupOpen)
	assert.Equal(t, http.StatusForbidden, a.login(t, map[string]any{"email": adminEmail, "password": adminPassword}).Code)
	assert.Equal(t, http.StatusForbidden, a.signUp(t, "new@example.com").Code)
	assert.Equal(t, http.StatusOK, a.request(t, http.MethodGet, "/api/v1/monitors", nil, a.withAPIKey).Code, "API keys work as before")
	a.ssoSignedIn(t, p, person("u1", adminEmail), "")
}

func TestSSO_TwoFirstSignInsOfOnePersonAtOnceMakeOneAccount(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend func(*config.Config)) {
		p := newProvider(t)
		a := newAppWithAdmin(t, backend, selfHosted, withSSO(p), withAutoCreate)
		signIn := func() int { return a.ssoAs(t, p, person("u1", "new@example.com"), "").Code }

		one, two := raceTwice(signIn, signIn)

		assert.Equal(t, []int{http.StatusOK, http.StatusOK}, []int{one, two})
		assert.Equal(t, 2, a.count(t, "users"))
		assert.Equal(t, 1, a.count(t, "user_identities"))
	})
}

func TestSSO_TheLinkGoesWithTheAccount(t *testing.T) {
	forEachBackend(t, func(t *testing.T, backend func(*config.Config)) {
		p := newProvider(t)
		a := newAppWithAdmin(t, backend, selfHosted, withSSO(p))
		id := a.createUser(t, "bob@example.com")
		a.addMember(t, a.firstWorkspace(t), id, workspace.RoleMember)
		a.ssoSignedIn(t, p, person("u1", "bob@example.com"), "")
		require.Equal(t, 1, a.count(t, "user_identities"))

		require.NoError(t, a.container.Invoke(func(remover *auth.AccountRemover) error { return remover.Remove(context.Background(), id) }))

		assert.Equal(t, 0, a.count(t, "user_identities"))
	})
}
