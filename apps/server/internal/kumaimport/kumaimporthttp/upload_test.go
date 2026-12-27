package kumaimporthttp

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An upload that a killed process left behind holds secrets, so it doesn't stay. One that another
// process may still be reading does, and so does any other file.
func TestRemoveStale(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	now := time.Now()
	file := func(name string, age time.Duration) string {
		path := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(path, nil, 0o600))
		require.NoError(t, os.Chtimes(path, now.Add(-age), now.Add(-age)))
		return path
	}
	left, running, other := file("peekaping-kuma-1.db", 2*time.Hour), file("peekaping-kuma-2.db", 40*time.Minute), file("notes.db", 48*time.Hour)

	require.NoError(t, removeStale(now))

	assert.NoFileExists(t, left)
	assert.FileExists(t, running)
	assert.FileExists(t, other)
}
