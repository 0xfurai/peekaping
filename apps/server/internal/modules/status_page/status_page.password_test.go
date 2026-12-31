package status_page

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnlock_LastsThirtyDays(t *testing.T) {
	hash, err := hashPassword("open sesame")
	require.NoError(t, err)
	page := &Model{ID: "page-1", PasswordHash: hash, PasswordProtected: true}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

	got, err := unlock(page, "open sesame", now)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC), got.ExpiresAt)
	assert.True(t, unlocked(page, got.Token, got.ExpiresAt.Add(-time.Second)))
	assert.False(t, unlocked(page, got.Token, got.ExpiresAt))
}

func TestCheckPasswordHash_TakesOnlyAHashAPasswordCanMatch(t *testing.T) {
	hash, err := hashPassword("open sesame")
	require.NoError(t, err)
	assert.NoError(t, CheckPasswordHash(""))
	assert.NoError(t, CheckPasswordHash(hash))
	for name, broken := range map[string]string{
		"no hash":        "open sesame",
		"high cost":      strings.Replace(hash, "$10$", "$11$", 1),
		"broken salt":    hash[:7] + strings.Repeat("!", 22) + hash[29:],
		"broken digest":  hash[:59] + "!",
		"impossible end": hash[:59] + "D",
		"cut short":      hash[:59],
		"too long":       hash + "a",
	} {
		assert.Error(t, CheckPasswordHash(broken), name)
	}
}
