package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// exampleEnvFiles are the .env*.example files in the repository root, found by glob so a new
// example file is covered
func exampleEnvFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "..", "..", ".env*.example"))
	require.NoError(t, err)
	require.NotEmpty(t, files, "no .env*.example file found in the repository root")
	return files
}

// clearConfigEnvironment keeps the machine's own settings from reaching the loader, which lets
// the environment win over a file
func clearConfigEnvironment(t *testing.T) {
	t.Helper()
	configType := reflect.TypeOf(Config{})
	for i := 0; i < configType.NumField(); i++ {
		if key := configType.Field(i).Tag.Get("env"); key != "" {
			t.Setenv(key, "")
		}
	}
}

// trailingComments are the lines of an env file that put a comment after a value. The loader keeps
// the comment as part of the value: it can't tell it from a password that holds " #".
func trailingComments(content string) []string {
	var found []string
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		if _, value, ok := strings.Cut(line, "="); ok && strings.Contains(value, " #") {
			found = append(found, line)
		}
	}
	return found
}

func TestExampleEnvFiles_LoadWithoutStoppingOnAComment(t *testing.T) {
	for _, example := range exampleEnvFiles(t) {
		t.Run(filepath.Base(example), func(t *testing.T) {
			clearConfigEnvironment(t)
			content, err := os.ReadFile(example)
			require.NoError(t, err)
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, ".env"), content, 0o600))

			_, err = LoadConfig[Config](dir)

			require.Empty(t, trailingComments(string(content)),
				"a comment after a value is read as part of it; put it on its own line (loader error: %v)", err)
			require.NoError(t, err)
		})
	}
}
