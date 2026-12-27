//go:build integration

package domain_expiry

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Asks IANA and real registries, so it needs the internet, and no CI job runs it:
//
//	go test -tags integration -run TestRDAP_Integration -v ./internal/modules/domain_expiry
func TestRDAP_Integration(t *testing.T) {
	client := NewRDAP("https://data.iana.org/rdap/dns.json")
	for _, host := range []string{"www.google.com", "en.wikipedia.org", "www.bbc.co.uk"} {
		t.Run(host, func(t *testing.T) {
			domain := registeredDomain(host)
			expiresAt, err := client.ExpiresAt(context.Background(), domain)
			require.NoError(t, err)
			t.Logf("%s expires on %s", domain, expiresAt.Format(time.DateOnly))
			assert.True(t, expiresAt.After(time.Now()), "a domain in use expires in the future")
		})
	}
}
