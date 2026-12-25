package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestValidateDisableAuth(t *testing.T) {
	for name, tc := range map[string]struct {
		disable                     bool
		signupMode, issuer, origins string
		want                        string
	}{
		"off, whatever the rest says": {false, "open", "https://id.example", "*", ""},
		"on alone":                    {true, "invite", "", "", ""},
		"with listed origins":         {true, "", "", "https://peek.example, http://nas:8383", ""},
		"with open signup":            {true, " Open ", "", "", "SIGNUP_MODE=open"},
		"with SSO":                    {true, "invite", "https://id.example", "", "SSO"},
		"with any origin":             {true, "invite", "", " * ", "CORS_ORIGINS=*"},
		"with any origin, in tabs":    {true, "invite", "", "\t*\t", "CORS_ORIGINS=*"},
	} {
		t.Run(name, func(t *testing.T) {
			err := ValidateDisableAuth(tc.disable, tc.signupMode, tc.issuer, tc.origins)
			if tc.want == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.want)
		})
	}
}
