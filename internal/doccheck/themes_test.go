package doccheck

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lthiagol/sapato/internal/tui/theme"
)

// TestThemesMatchDoc checks every hex of docs/themes.md against internal/tui/theme,
// and that both list the same themes.
func TestThemesMatchDoc(t *testing.T) {
	data, err := os.ReadFile("../../docs/themes.md")
	if err != nil {
		t.Fatal(err)
	}
	role := regexp.MustCompile("([A-Z][a-z]+) `(#[0-9a-f]{6})`")
	doc := map[string]map[string]string{}
	var name string
	for line := range strings.Lines(string(data)) {
		if h, ok := strings.CutPrefix(line, "## "); ok {
			name = strings.TrimSpace(h)
			continue
		}
		if m := role.FindAllStringSubmatch(line, -1); len(m) > 0 {
			doc[name] = map[string]string{}
			for _, kv := range m {
				doc[name][kv[1]] = kv[2]
			}
		}
	}
	var docNames []string
	for n := range doc {
		docNames = append(docNames, n)
	}
	slices.Sort(docNames)
	codeNames := slices.Sorted(slices.Values(theme.Names()))
	if !slices.Equal(docNames, codeNames) {
		t.Fatalf("themes.md lists %v, code has %v", docNames, codeNames)
	}
	for _, th := range theme.All() {
		code := map[string]string{
			"Base": string(th.Base), "Mantle": string(th.Mantle), "Surface": string(th.Surface),
			"Overlay": string(th.Overlay), "Text": string(th.Text), "Subtext": string(th.Subtext),
			"Accent": string(th.Accent), "Green": string(th.Green), "Yellow": string(th.Yellow),
			"Orange": string(th.Orange), "Red": string(th.Red), "Purple": string(th.Purple),
			"Cyan": string(th.Cyan), "Pink": string(th.Pink),
		}
		want := doc[th.Name]
		if len(want) != len(code) {
			t.Errorf("%s: themes.md has %d roles, code %d", th.Name, len(want), len(code))
		}
		for r, hex := range code {
			if want[r] != hex {
				t.Errorf("%s %s: code %s, themes.md %q", th.Name, r, hex, want[r])
			}
		}
	}
}
