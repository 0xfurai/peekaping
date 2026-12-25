package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateOIDC(t *testing.T) {
	const issuer = "https://auth.example.com/realms/home"
	for _, tt := range []struct {
		name                       string
		issuer, id, secret, scopes string
		noPasswords                bool
		want                       string
	}{
		{name: "nothing set"},
		{name: "all set", issuer: issuer, id: "peekaping", secret: "s"},
		{name: "an http issuer on a home network", issuer: "http://auth.lan:9000/", id: "peekaping", secret: "s"},
		{name: "no secret", issuer: issuer, id: "peekaping", want: "must be set together"},
		{name: "no issuer", id: "peekaping", secret: "s", want: "must be set together"},
		{name: "an issuer without a scheme", issuer: "auth.example.com", id: "peekaping", secret: "s", want: "OIDC_ISSUER_URL"},
		{name: "scopes without openid", issuer: issuer, id: "peekaping", secret: "s", scopes: "email", want: "must include openid"},
		{name: "no passwords with SSO", issuer: issuer, id: "peekaping", secret: "s", noPasswords: true},
		{name: "no passwords and no SSO", noPasswords: true, want: "DISABLE_PASSWORD_LOGIN"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateOIDC(tt.issuer, tt.id, tt.secret, tt.scopes, tt.noPasswords)
			if tt.want == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tt.want)
		})
	}
}

func TestOIDC_Defaults(t *testing.T) {
	assert.False(t, (&Config{}).OIDC().Enabled())

	settings := (&Config{OIDCIssuerURL: "https://auth.example.com"}).OIDC()

	assert.True(t, settings.Enabled())
	assert.Equal(t, "SSO", settings.ProviderName)
	assert.Equal(t, []string{"openid", "email", "profile"}, settings.Scopes)
	assert.False(t, settings.AutoCreateUsers)
	assert.False(t, settings.TrustEmail)
}
