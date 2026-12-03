package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lthiagol/sapato/internal/testfixtures"
)

func TestSymlinkInstallStatusAndDiff(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	vaultDir := testfixtures.CopyTree(t, filepath.Join(testfixtures.Root(), "skill-db"))
	linkDir, copyDir := t.TempDir(), t.TempDir()
	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	content := "vault = \"" + vaultDir + "\"\ninstall = \"symlink\"\n\n[agents]\nlinks = \"" + linkDir + "\"\ncopies = { path = \"" + copyDir + "\", install = \"copy\" }\n"
	if err := os.WriteFile(cfgPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	const skill = "mocked-skill-00001"
	if code, _, stderr := runCLI("--config", cfgPath, "install", skill, "--all"); code != 0 {
		t.Fatalf("install exit = %d, stderr %q", code, stderr)
	}
	if _, err := os.Readlink(filepath.Join(linkDir, skill)); err != nil {
		t.Errorf("links agent has no link: %v", err)
	}

	code, out, stderr := runCLI("--config", cfgPath, "status", skill, "--json")
	if code != 0 {
		t.Fatalf("status exit = %d, stderr %q", code, stderr)
	}
	var rows []struct {
		Agent  string `json:"agent"`
		Status string `json:"status"`
		Mode   string `json:"mode"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	got := map[string]string{}
	for _, r := range rows {
		got[r.Agent] = r.Status + " " + r.Mode
	}
	if got["links"] != "synced symlink" || got["copies"] != "synced copy" {
		t.Errorf("rows = %v, want links synced symlink, copies synced copy", got)
	}

	tests := []struct {
		agent string
		want  string
	}{
		{"links", skill + " in links: symlink to the vault, no differences\n"},
		{"copies", "no differences\n"},
	}
	for _, tt := range tests {
		code, out, stderr := runCLI("--config", cfgPath, "diff", skill, "-a", tt.agent)
		if code != 0 {
			t.Fatalf("diff exit = %d, stderr %q", code, stderr)
		}
		if out != tt.want {
			t.Errorf("diff -a %s = %q, want %q", tt.agent, out, tt.want)
		}
	}

	code, out, _ = runCLI("--config", cfgPath, "status", "mocked-skill-00004", "--json")
	if code != 0 || strings.Contains(out, `"mode"`) {
		t.Errorf("unmanaged pairs must have no mode (exit %d):\n%s", code, out)
	}
}
