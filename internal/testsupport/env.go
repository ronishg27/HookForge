package testsupport

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/joho/godotenv"
)

var (
	loadEnvOnce sync.Once
	loadEnvErr  error
)

// DatabaseURL loads the repository .env file once and returns DATABASE_URL.
// It skips the test when DATABASE_URL is not configured.
func DatabaseURL(t *testing.T) string {
	t.Helper()

	loadEnvOnce.Do(func() {
		root, err := findRepoRoot()
		if err != nil {
			loadEnvErr = err
			return
		}

		if err := godotenv.Load(filepath.Join(root, ".env")); err != nil && !errors.Is(err, os.ErrNotExist) {
			loadEnvErr = err
		}
	})

	if loadEnvErr != nil {
		t.Fatalf("load repository .env: %v", loadEnvErr)
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not configured; skipping integration test")
	}

	return databaseURL
}

// findRepoRoot walks up from the current working directory until it finds the
// module's go.mod. Tests run with the package directory as their working
// directory, so the repository root is not simply the current directory.
func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("repository root (go.mod) not found")
		}

		dir = parent
	}
}
