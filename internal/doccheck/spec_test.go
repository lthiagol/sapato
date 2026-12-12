// Package doccheck checks that the exact texts docs/spec.md shows are the ones the
// code produces, so the spec cannot drift from the code.
package doccheck

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/lthiagol/sapato/internal/config"
	"github.com/lthiagol/sapato/internal/ops"
	"github.com/lthiagol/sapato/internal/tui/icons"
	"github.com/lthiagol/sapato/internal/vault"
)

// specSection returns the text of the spec section whose heading line starts with
// heading, up to the next heading of the same or a higher level.
func specSection(t *testing.T, heading string) string {
	t.Helper()
	data, err := os.ReadFile("../../docs/spec.md")
	if err != nil {
		t.Fatal(err)
	}
	level := strings.Index(heading, " ")
	var out []string
	in, fence := false, false
	for line := range strings.SplitAfterSeq(string(data), "\n") {
		if strings.HasPrefix(line, "```") {
			fence = !fence
		}
		if !fence && strings.HasPrefix(line, "#") {
			l := strings.Index(line, " ")
			if in && l > 0 && l <= level {
				break
			}
			if strings.HasPrefix(line, heading) {
				in = true
			}
		}
		if in {
			out = append(out, line)
		}
	}
	if !in {
		t.Fatalf("spec has no section %q", heading)
	}
	return strings.Join(out, "")
}

// firstFence returns the body of the first fenced code block in s.
func firstFence(t *testing.T, s string) string {
	t.Helper()
	_, rest, ok := strings.Cut(s, "```")
	if ok {
		_, rest, ok = strings.Cut(rest, "\n")
	}
	body, _, closed := strings.Cut(rest, "\n```")
	if !ok || !closed {
		t.Fatal("no fenced block")
	}
	return body + "\n"
}

func TestSpecDefaultConfigText(t *testing.T) {
	want := firstFence(t, specSection(t, "### 2.1 "))
	if got := config.DefaultText(); got != want {
		t.Errorf("config.DefaultText() differs from spec §2.1:\n--- got\n%s--- spec\n%s", got, want)
	}
}

func TestSpecNewVaultManifest(t *testing.T) {
	want := firstFence(t, specSection(t, "### 3.1 "))
	dir := t.TempDir()
	if err := vault.Init(dir); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "sapato.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("vault.Init manifest differs from spec §3.1:\n--- got\n%s--- spec\n%s", got, want)
	}
}

func TestSpecNewSkillTemplate(t *testing.T) {
	const name, desc = "demo-skill", "A demo skill."
	tmpl := firstFence(t, specSection(t, "### 7.2 "))
	want := strings.NewReplacer("<name>", name, "<description>", desc).Replace(tmpl)
	dir := t.TempDir()
	if err := vault.Init(dir); err != nil {
		t.Fatal(err)
	}
	v, err := vault.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ops.Scaffold(v, name, desc, nil, ops.Options{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(v.SkillDir(name), "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("ops.Scaffold differs from spec §7.2:\n--- got\n%s--- spec\n%s", got, want)
	}
}

// glyph decodes a spec table cell: the backquoted text, with \uXXXX escapes.
func glyph(t *testing.T, cell string) string {
	t.Helper()
	cell = strings.Trim(strings.TrimSpace(cell), "`")
	s, err := strconv.Unquote(`"` + cell + `"`)
	if err != nil {
		t.Fatalf("cell %q: %v", cell, err)
	}
	return s
}

func TestSpecStatusIcons(t *testing.T) {
	sec := specSection(t, "### 9.5 ")
	names := icons.Names()
	rows := 0
	for line := range strings.Lines(sec) {
		cells := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
		if !strings.HasPrefix(line, "| ") || len(cells) != 1+len(names) || strings.TrimSpace(cells[0]) == "status" {
			continue
		}
		state := ops.State(strings.TrimSpace(cells[0]))
		rows++
		for i, n := range names {
			set, _ := icons.ByName(n)
			if want := glyph(t, cells[i+1]); set.Status[state] != want {
				t.Errorf("%s %s: code %q, spec §9.5 %q", n, state, set.Status[state], want)
			}
		}
	}
	if rows != 9 {
		t.Errorf("spec §9.5 icon table has %d status rows, want 9", rows)
	}
}
