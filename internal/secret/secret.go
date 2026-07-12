// Package secret stores the Jira API token in the OS keychain, falling back
// to a 0600 file in the config dir on headless systems (with a loud warning).
package secret

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/zalando/go-keyring"

	"github.com/karthi/jira-time-cli/internal/config"
)

const service = "jt-jira-time-cli"

func key(site, email string) string { return site + "|" + email }

func fallbackPath() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "token"), nil
}

// SetToken stores the API token, preferring the OS keychain.
func SetToken(site, email, token string) error {
	if err := keyring.Set(service, key(site, email), token); err == nil {
		return nil
	}
	p, err := fallbackPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(p, []byte(token), 0o600); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "warning: OS keychain unavailable; token stored in %s (0600). Protect this file.\n", p)
	return nil
}

// GetToken reads from keychain, then file fallback.
func GetToken(site, email string) (string, error) {
	if tok, err := keyring.Get(service, key(site, email)); err == nil {
		return tok, nil
	}
	p, err := fallbackPath()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return "", fmt.Errorf("no stored token — run `jt auth`")
	}
	return strings.TrimSpace(string(data)), nil
}
