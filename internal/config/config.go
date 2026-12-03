// Package config loads sapato's config file and resolves built-in agent defaults.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// Agent is a coding agent whose user-level skills directory sapato manages.
type Agent struct {
	ID   string
	Path string
	// ReadDirs are the extra dirs the agent reads besides Path (spec §2), with ~
	// expanded.
	ReadDirs []string
	// Install is the agent's install mode (spec §8.1): its own install key, else
	// the top-level one, else InstallCopy. An empty value counts as InstallCopy.
	Install string
}

// Install modes (spec §8.1).
const (
	InstallCopy    = "copy"
	InstallSymlink = "symlink"
)

// installModes lists the valid install modes.
var installModes = []string{InstallCopy, InstallSymlink}

// Mode returns the agent's install mode, InstallCopy when unset.
func (a Agent) Mode() string {
	if a.Install == "" {
		return InstallCopy
	}
	return a.Install
}

// validateInstall returns an error listing the valid modes when mode is not one.
func validateInstall(mode string) error {
	if slices.Contains(installModes, mode) {
		return nil
	}
	return fmt.Errorf("unknown install mode %q (valid: %s)", mode, strings.Join(installModes, ", "))
}

// Config is the resolved configuration with ~ expanded.
type Config struct {
	// Path is the config file, whether or not it exists.
	Path string
	// FileExists reports whether Path exists. Without a file the defaults apply.
	FileExists bool
	// DefaultAgents reports that the built-in agents are in use because the file
	// has no [agents] table.
	DefaultAgents bool
	Vault         string
	// Install is the top-level install mode, InstallCopy by default.
	Install string
	Agents  []Agent
	UI      UI
}

// UI is the [ui] section: the color theme and icon set of the TUI.
type UI struct {
	Theme string
	Icons string
}

type uiSettings struct {
	Theme *string `toml:"theme"`
	Icons *string `toml:"icons"`
}

// file is the TOML document. Each [agents] value is a path string or an inline
// table, decoded as any and checked by agentFromValue.
type file struct {
	Vault   *string        `toml:"vault"`
	Install *string        `toml:"install"`
	Agents  map[string]any `toml:"agents"`
	UI      uiSettings     `toml:"ui"`
}

const (
	defaultVault = "~/sapato-vault"
	defaultTheme = "catppuccin-mocha"
	defaultIcons = "nerd"
)

// agentNamePattern is the form of an agent name in [agents] (spec §2).
var agentNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// ValidAgentName reports whether name has the form of an agent name (spec §2).
func ValidAgentName(name string) bool { return agentNamePattern.MatchString(name) }

// themeOption is a theme name and whether it is a light theme.
type themeOption struct {
	name  string
	light bool
}

// themeOptions lists the themes of spec §9.5 in UI order. internal/tui/theme holds the same names.
var themeOptions = []themeOption{
	{"catppuccin-latte", true}, {"catppuccin-frappe", false}, {"catppuccin-macchiato", false}, {"catppuccin-mocha", false},
	{"dracula", false}, {"dracula-alucard", true}, {"nord", false}, {"nord-light", true},
}

// iconOption is an icon set name and the description the default config gives it.
type iconOption struct {
	name, desc string
}

// iconOptions lists the icon sets of spec §9.5 in UI order. internal/tui/icons holds the same names.
var iconOptions = []iconOption{
	{"nerd", "Nerd Font glyphs (needs a Nerd Font in your terminal)"},
	{"unicode", "plain Unicode symbols"},
	{"ascii", "letters only"},
}

// ThemeNames returns the valid theme names in UI order.
func ThemeNames() []string {
	names := make([]string, 0, len(themeOptions))
	for _, t := range themeOptions {
		names = append(names, t.name)
	}
	return names
}

// IconNames returns the valid icon set names in UI order.
func IconNames() []string {
	names := make([]string, 0, len(iconOptions))
	for _, o := range iconOptions {
		names = append(names, o.name)
	}
	return names
}

// ValidateTheme returns an error listing the valid names when name is not a theme.
func ValidateTheme(name string) error {
	names := ThemeNames()
	if slices.Contains(names, name) {
		return nil
	}
	return fmt.Errorf("unknown theme %q (valid: %s)", name, strings.Join(names, ", "))
}

// ValidateIcons returns an error listing the valid names when name is not an icon set.
func ValidateIcons(name string) error {
	names := IconNames()
	if slices.Contains(names, name) {
		return nil
	}
	return fmt.Errorf("unknown icon set %q (valid: %s)", name, strings.Join(names, ", "))
}

// builtinAgents lists the built-in agents in spec order. Paths use ~.
var builtinAgents = []Agent{
	{ID: "claude", Path: "~/.claude/skills"},
	{ID: "cursor", Path: "~/.cursor/skills", ReadDirs: []string{"~/.claude/skills"}},
	{ID: "pi", Path: "~/.pi/agent/skills", ReadDirs: []string{"~/.agents/skills"}},
	{ID: "opencode", Path: "~/.config/opencode/skills", ReadDirs: []string{"~/.claude/skills", "~/.agents/skills"}},
	{ID: "agents", Path: "~/.agents/skills"},
}

// Load reads the config at path. An empty path means <home>/.config/sapato/config.toml.
// A missing file yields the defaults.
func Load(path string, home string) (Config, error) {
	path = Path(path, home)
	cfg := Config{Path: path, Vault: defaultVault, Install: InstallCopy, UI: UI{Theme: defaultTheme, Icons: defaultIcons}}

	var f file
	var names []string
	var hasAgents bool
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	default:
		cfg.FileExists = true
		if err := toml.Unmarshal(data, &f); err != nil {
			return Config{}, fmt.Errorf("parse config %s: %w", path, err)
		}
		names, hasAgents, err = agentNames(data)
		if err != nil {
			return Config{}, fmt.Errorf("config %s: %w", path, err)
		}
	}

	if f.Vault != nil {
		if *f.Vault == "" {
			return Config{}, fmt.Errorf("config %s: vault must not be empty", path)
		}
		cfg.Vault = *f.Vault
	}
	cfg.Vault = expandHome(cfg.Vault, home)

	if f.Install != nil {
		cfg.Install = *f.Install
	}
	if err := validateInstall(cfg.Install); err != nil {
		return Config{}, fmt.Errorf("config %s: install: %w", path, err)
	}

	if f.UI.Theme != nil {
		cfg.UI.Theme = *f.UI.Theme
	}
	if err := ValidateTheme(cfg.UI.Theme); err != nil {
		return Config{}, fmt.Errorf("config %s: ui.theme: %w", path, err)
	}
	if f.UI.Icons != nil {
		cfg.UI.Icons = *f.UI.Icons
	}
	if err := ValidateIcons(cfg.UI.Icons); err != nil {
		return Config{}, fmt.Errorf("config %s: ui.icons: %w", path, err)
	}

	if hasAgents {
		cfg.Agents, err = parseAgents(names, f.Agents, home)
		if err != nil {
			return Config{}, fmt.Errorf("config %s: %w", path, err)
		}
	} else {
		cfg.DefaultAgents = true
		cfg.Agents = defaultAgents(home)
	}
	for i := range cfg.Agents {
		if cfg.Agents[i].Install == "" {
			cfg.Agents[i].Install = cfg.Install
		}
	}

	owner := make(map[string]string, len(cfg.Agents))
	for _, a := range cfg.Agents {
		clean := filepath.Clean(a.Path)
		if other, ok := owner[clean]; ok {
			return Config{}, fmt.Errorf("config %s: %s and %s both use %s", path, other, a.ID, clean)
		}
		owner[clean] = a.ID
	}

	return cfg, nil
}

// defaultAgents returns the built-in agents with ~ expanded.
func defaultAgents(home string) []Agent {
	agents := make([]Agent, 0, len(builtinAgents))
	for _, def := range builtinAgents {
		agents = append(agents, Agent{ID: def.ID, Path: expandHome(def.Path, home), ReadDirs: expandHomeAll(def.ReadDirs, home)})
	}
	return agents
}

// parseAgents returns the agents of an [agents] table, in the order of names,
// which is the file order.
func parseAgents(names []string, entries map[string]any, home string) ([]Agent, error) {
	for _, key := range slices.Sorted(maps.Keys(entries)) {
		if !slices.Contains(names, key) {
			return nil, fmt.Errorf("agents.%s: use %s = \"path\" directly under [agents] (see docs/spec.md §2)", key, key)
		}
	}

	agents := make([]Agent, 0, len(names))
	for _, name := range names {
		if !agentNamePattern.MatchString(name) {
			return nil, fmt.Errorf("agent name %q must match %s", name, agentNamePattern)
		}
		a, err := agentFromValue(name, entries[name], home)
		if err != nil {
			return nil, err
		}
		agents = append(agents, a)
	}
	return agents, nil
}

// agentFromValue reads one [agents] entry: a path string, or an inline table with
// path and an optional reads list. A plain path under a built-in name inherits
// the built-in's read dirs; an inline table's reads replace them.
func agentFromValue(name string, value any, home string) (Agent, error) {
	switch v := value.(type) {
	case string:
		if v == "" {
			return Agent{}, fmt.Errorf("agents.%s: path must not be empty", name)
		}
		return Agent{ID: name, Path: expandHome(v, home), ReadDirs: builtinReads(name, home)}, nil
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(v)) {
			if key != "path" && key != "reads" && key != "install" {
				return Agent{}, fmt.Errorf("agents.%s: unknown key %q (valid: path, reads, install)", name, key)
			}
		}
		p, ok := v["path"].(string)
		if !ok || p == "" {
			return Agent{}, fmt.Errorf("agents.%s: path must be a non-empty string", name)
		}
		var reads []string
		if raw, ok := v["reads"]; ok {
			list, ok := raw.([]any)
			if !ok {
				return Agent{}, fmt.Errorf("agents.%s: reads must be a list of paths", name)
			}
			for _, item := range list {
				s, ok := item.(string)
				if !ok {
					return Agent{}, fmt.Errorf("agents.%s: reads must be a list of paths", name)
				}
				reads = append(reads, expandHome(s, home))
			}
		}
		var mode string
		if raw, ok := v["install"]; ok {
			s, ok := raw.(string)
			if !ok {
				return Agent{}, fmt.Errorf("agents.%s: install must be a string (valid: %s)", name, strings.Join(installModes, ", "))
			}
			if err := validateInstall(s); err != nil {
				return Agent{}, fmt.Errorf("agents.%s: install: %w", name, err)
			}
			mode = s
		}
		return Agent{ID: name, Path: expandHome(p, home), ReadDirs: reads, Install: mode}, nil
	default:
		return Agent{}, fmt.Errorf("agents.%s: must be a path string or an inline table with path, reads and install", name)
	}
}

// builtinReads returns the read dirs of the built-in agent called name, with ~
// expanded, or nil when name is not a built-in.
func builtinReads(name, home string) []string {
	i := slices.IndexFunc(builtinAgents, func(a Agent) bool { return a.ID == name })
	if i < 0 {
		return nil
	}
	return expandHomeAll(builtinAgents[i].ReadDirs, home)
}

// agentNames returns the keys of the [agents] table in file order, and whether the
// document has an [agents] table at all. The entries may be written as name = ...
// lines under [agents], as dotted keys at the top level, or as an inline table. A
// [agents.<name>] table is the old form and is an error.
func agentNames(data []byte) (names []string, present bool, err error) {
	var p unstable.Parser
	p.Reset(data)
	root := true // no table header seen yet, so the current table is the root
	inAgents := false
	for p.NextExpression() {
		e := p.Expression()
		switch e.Kind {
		case unstable.Table, unstable.ArrayTable:
			root = false
			keys := keyParts(e)
			inAgents = len(keys) == 1 && keys[0] == "agents"
			present = present || inAgents
			if len(keys) >= 2 && keys[0] == "agents" {
				return nil, false, fmt.Errorf("agents.%s: the [agents.%s] table form is replaced by %s = \"path\" under [agents] (see docs/spec.md §2)", keys[1], keys[1], keys[1])
			}
		case unstable.KeyValue:
			keys := keyParts(e)
			switch {
			case inAgents && len(keys) == 1:
				names = append(names, keys[0])
			case root && len(keys) >= 2 && keys[0] == "agents":
				present = true
				if len(keys) > 2 {
					return nil, false, fmt.Errorf("agents.%s: use %s = \"path\" directly under [agents] (see docs/spec.md §2)", keys[1], keys[1])
				}
				names = append(names, keys[1])
			case root && len(keys) == 1 && keys[0] == "agents" && e.Value().Kind == unstable.InlineTable:
				present = true
				for it := e.Value().Children(); it.Next(); {
					names = append(names, keyParts(it.Node())[0])
				}
			}
		}
	}
	if err := p.Error(); err != nil {
		return nil, false, err
	}
	return names, present, nil
}

// keyParts returns the parts of the key of a table header or key-value.
func keyParts(n *unstable.Node) []string {
	var parts []string
	for it := n.Key(); it.Next(); {
		parts = append(parts, string(it.Node().Data))
	}
	return parts
}

// Path resolves the config file path: path with ~ expanded, or
// <home>/.config/sapato/config.toml when path is empty.
func Path(path, home string) string {
	if path == "" {
		return filepath.Join(home, ".config", "sapato", "config.toml")
	}
	return expandHome(path, home)
}

// DefaultText returns the commented default config of spec §2.1, which config
// default, config init and the TUI's first-launch prompt write. The [agents] lines,
// the icon list and the theme list come from this package's data, so the text
// loads to the defaults.
func DefaultText() string {
	var b strings.Builder
	b.WriteString("# Sapato config. Generated by `sapato config default`.\n\n")

	b.WriteString("# Folder holding your skill vault (sapato.toml + skills/). `~` is expanded.\n")
	fmt.Fprintf(&b, "# Default: %s\n", defaultVault)
	fmt.Fprintf(&b, "vault = %q\n\n", defaultVault)

	b.WriteString("# How skills are installed into the agents' folders:\n")
	b.WriteString("#   - copy     a copy of the vault folder (edits in an agent show as `modified`)\n")
	b.WriteString("#   - symlink  a link to the vault folder (always in sync; edits change the vault)\n")
	b.WriteString("# An agent can override it: name = { path = \"path\", install = \"symlink\" }.\n")
	b.WriteString("# `sapato sync` converts existing installs to the mode set here.\n")
	fmt.Fprintf(&b, "# Default: %s\n", InstallCopy)
	fmt.Fprintf(&b, "install = %q\n\n", InstallCopy)

	b.WriteString(`# The skill folders, per harness, that sapato manages.
# Order here = order in the UI. Comment a line out to stop managing it.
# No [agents] table = the built-in defaults below; an empty table = no agents.
# Names: lowercase letters, digits and -, starting with a letter.
# Example:
#   name = "path"
#   name = { path = "path", reads = ["other dir this harness also reads"] }
#   name = { path = "path", install = "symlink" }
`)
	b.WriteString("# `reads` is only used by `sapato doctor` to spot skills visible twice.\n")
	b.WriteString("[agents]\n")
	b.WriteString(builtinAgentLines())
	b.WriteString(`# codex  = "~/.codex/skills"
# work   = { path = "~/work/.claude/skills", reads = ["~/.agents/skills"] }

[ui]
# Icon set:
`)
	width := 0
	for _, o := range iconOptions {
		width = max(width, len(o.name))
	}
	for _, o := range iconOptions {
		fmt.Fprintf(&b, "#   - %-*s  %s\n", width, o.name, o.desc)
	}
	fmt.Fprintf(&b, "# Default: %s\n", defaultIcons)
	fmt.Fprintf(&b, "icons = %q\n\n", defaultIcons)

	b.WriteString("# Color theme:\n")
	for _, t := range themeOptions {
		fmt.Fprintf(&b, "#   - %s", t.name)
		if t.light {
			b.WriteString(" (light)")
		}
		if t.name == defaultTheme {
			b.WriteString(" (default)")
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "theme = %q\n\n", defaultTheme)

	b.WriteString("# Skill assignments and per-skill compatibility live in the vault's sapato.toml.\n")
	return b.String()
}

// builtinAgentLines returns the built-in agents as [agents] lines. Names are padded
// to the longest one. An agent with read dirs gets them as an end-of-line comment,
// and those comments start three spaces after the longest such line.
func builtinAgentLines() string {
	width, col := 0, 0
	for _, a := range builtinAgents {
		width = max(width, len(a.ID))
	}
	lines := make([]string, len(builtinAgents))
	for i, a := range builtinAgents {
		lines[i] = fmt.Sprintf("%-*s = %q", width, a.ID, a.Path)
	}
	for i, a := range builtinAgents {
		if len(a.ReadDirs) > 0 {
			col = max(col, len(lines[i]))
		}
	}
	var b strings.Builder
	for i, a := range builtinAgents {
		b.WriteString(lines[i])
		if len(a.ReadDirs) > 0 {
			fmt.Fprintf(&b, "%*s   # also reads %s", col-len(lines[i]), "", strings.Join(a.ReadDirs, ", "))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// WriteDefault writes DefaultText to path, creating parent dirs (0755) and the file
// (0644). An existing file is an error unless force is set.
func WriteDefault(path string, force bool) error {
	content := DefaultText()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config dir for %s: %w", path, err)
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if force {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("config %s already exists (use --force to overwrite)", path)
	}
	if err != nil {
		return fmt.Errorf("write config %s: %w", path, err)
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return fmt.Errorf("write config %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("write config %s: %w", path, err)
	}
	return nil
}

// expandHome replaces a leading "~" with home.
func expandHome(p, home string) string {
	if p == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return filepath.Join(home, rest)
	}
	return p
}

// expandHomeAll applies expandHome to each path. A nil list stays nil.
func expandHomeAll(paths []string, home string) []string {
	if paths == nil {
		return nil
	}
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = expandHome(p, home)
	}
	return out
}
