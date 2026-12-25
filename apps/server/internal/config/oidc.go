package config

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
)

const (
	// DefaultOIDCProviderName names the provider on the sign-in button when OIDC_PROVIDER_NAME is unset
	DefaultOIDCProviderName = "SSO"
	// DefaultOIDCScopes are the scopes a sign-in asks for when OIDC_SCOPES is unset
	DefaultOIDCScopes = "openid email profile"
)

// OIDC are the settings of SSO sign-in (PP-38): an OpenID Connect provider that people sign in with,
// beside the password or instead of it
type OIDC struct {
	IssuerURL, ClientID, ClientSecret string
	// ProviderName is how the sign-in button names the provider
	ProviderName string
	Scopes       []string
	// AutoCreateUsers makes an account for anyone the provider signs in
	AutoCreateUsers bool
	// TrustEmail takes the provider's email addresses as verified though it does not say so
	TrustEmail bool
}

// Enabled is whether SSO sign-in is set up
func (o OIDC) Enabled() bool { return o.IssuerURL != "" }

// OIDC are the install's SSO settings, with the defaults filled in
func (c *Config) OIDC() OIDC {
	settings := OIDC{
		IssuerURL: strings.TrimSpace(c.OIDCIssuerURL), ClientID: strings.TrimSpace(c.OIDCClientID), ClientSecret: c.OIDCClientSecret,
		ProviderName: strings.TrimSpace(c.OIDCProviderName), Scopes: strings.Fields(c.OIDCScopes),
		AutoCreateUsers: c.OIDCAutoCreateUsers, TrustEmail: c.OIDCTrustEmail,
	}
	if settings.ProviderName == "" {
		settings.ProviderName = DefaultOIDCProviderName
	}
	if len(settings.Scopes) == 0 {
		settings.Scopes = strings.Fields(DefaultOIDCScopes)
	}
	return settings
}

// ValidateOIDC checks the SSO settings together, for the binaries that read them, so that half a
// setup stops startup and not the first sign-in. It does not contact the provider: one that is down
// must not keep Peekaping from monitoring.
func ValidateOIDC(issuerURL, clientID, clientSecret, scopes string, disablePasswordLogin bool) error {
	issuerURL, clientID = strings.TrimSpace(issuerURL), strings.TrimSpace(clientID)
	client := []string{issuerURL, clientID, clientSecret}
	unset := len(slices.DeleteFunc(slices.Clone(client), func(value string) bool { return value != "" }))
	if unset != 0 && unset != len(client) {
		return fmt.Errorf("OIDC_ISSUER_URL, OIDC_CLIENT_ID and OIDC_CLIENT_SECRET must be set together, or all left unset")
	}
	if unset != 0 {
		if disablePasswordLogin {
			return fmt.Errorf("DISABLE_PASSWORD_LOGIN=true needs SSO, or nobody could sign in: set OIDC_ISSUER_URL, OIDC_CLIENT_ID and OIDC_CLIENT_SECRET")
		}
		return nil
	}
	if !isIssuerURL(issuerURL) {
		return fmt.Errorf("OIDC_ISSUER_URL must be the provider's issuer, an http:// or https:// address such as https://auth.example.com/realms/home")
	}
	if fields := strings.Fields(scopes); len(fields) > 0 && !slices.Contains(fields, "openid") {
		return fmt.Errorf("OIDC_SCOPES must include openid, got %q", scopes)
	}
	return nil
}

// isIssuerURL is whether the address can be an issuer: http or https, with no query or fragment
// (OpenID Connect Discovery, 3)
func isIssuerURL(address string) bool {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	return parsed.Scheme == "https" || parsed.Scheme == "http"
}
