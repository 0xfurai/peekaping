package config

import (
	"fmt"
	"slices"
	"strings"
)

// ValidateDisableAuth checks DISABLE_AUTH against the settings it contradicts, for the binaries that
// read them, so that a setup that opens the install wider than its operator thinks stops startup.
func ValidateDisableAuth(disableAuth bool, signupMode, oidcIssuerURL, corsOrigins string) error {
	if !disableAuth {
		return nil
	}
	if strings.EqualFold(strings.TrimSpace(signupMode), SignupModeOpen) {
		return fmt.Errorf("DISABLE_AUTH=true can't be combined with SIGNUP_MODE=open: with login off nobody signs up")
	}
	if strings.TrimSpace(oidcIssuerURL) != "" {
		return fmt.Errorf("DISABLE_AUTH=true can't be combined with SSO: with login off nobody signs in, so unset the OIDC_* variables or DISABLE_AUTH")
	}
	// Any website open in a visitor's browser could read the session, and with it control Peekaping
	if slices.ContainsFunc(strings.Split(corsOrigins, ","), func(entry string) bool { return strings.TrimSpace(entry) == "*" }) {
		return fmt.Errorf("DISABLE_AUTH=true can't be combined with CORS_ORIGINS=*: any website could control Peekaping through a visitor's browser. List the origins you use instead")
	}
	return nil
}
