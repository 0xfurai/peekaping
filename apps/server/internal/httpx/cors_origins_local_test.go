package httpx

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAllowsLocalOrListed(t *testing.T) {
	origins, err := ParseCORSOrigins("", "https://peek.example.com/app")
	require.NoError(t, err)
	for origin, want := range map[string]bool{
		"https://peek.example.com":      true, // CLIENT_URL
		"http://192.168.1.5:8383":       true,
		"http://[fd00::1]:8383":         true,
		"http://localhost:8383":         true,
		"http://nas:8383":               true,
		"http://nas.local":              true,
		"http://peek.home.arpa":         true,
		"http://NAS.LAN:8383":           true,
		"http://peek.example.com":       false, // another scheme is another origin
		"https://evil.example":          false,
		"https://evil.example:8383":     false,
		"http://192.168.1.5.evil.com":   false,
		"http://local.evil.com":         false,
		"http://notlocal.evil.nip.io":   false,
		"null":                          false, // a sandboxed frame
		"file:///home/user/page.html":   false,
		"http://nas.local.evil.com:838": false,
	} {
		assert.Equal(t, want, origins.AllowsLocalOrListed(origin), origin)
	}
}

// CLIENT_URL is the install's own address, also when CORS_ORIGINS lists only others
func TestAllowsLocalOrListed_ClientURLBesideAList(t *testing.T) {
	origins, err := ParseCORSOrigins("https://dashboard.example.com", "https://peek.example.com")
	require.NoError(t, err)
	assert.True(t, origins.AllowsLocalOrListed("https://peek.example.com"))
	assert.True(t, origins.AllowsLocalOrListed("https://dashboard.example.com"))
	assert.False(t, origins.AllowsLocalOrListed("https://evil.example"))
	assert.Empty(t, origins.AllowOrigin("https://peek.example.com"), "CORS stays with the list")
}
