package cli

import (
	"fmt"
	"os"
	"testing"
)

// TestMain points HOME at an empty temp dir for the whole package, so a test that
// forgets t.Setenv("HOME", ...) still never reads or writes the real agent dirs or
// ~/.config/sapato (CLAUDE.md).
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "sapato-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Setenv("HOME", home)
	os.Unsetenv("XDG_CONFIG_HOME")
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
