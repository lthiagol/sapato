package ops

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lthiagol/sapato/internal/config"
	"github.com/lthiagol/sapato/internal/hashdir"
	"github.com/lthiagol/sapato/internal/target"
	"github.com/lthiagol/sapato/internal/testfixtures"
	"github.com/lthiagol/sapato/internal/vault"
)

const linkSkill = "mocked-skill-00001"

// modeAgent returns an agent with an empty skills dir in a temp dir, in mode.
func modeAgent(t *testing.T, id, mode string) config.Agent {
	t.Helper()
	return config.Agent{ID: id, Path: t.TempDir(), Install: mode}
}

// dirHash returns the content hash of dir.
func dirHash(t *testing.T, dir string) string {
	t.Helper()
	h, err := hashdir.Hash(dir)
	if err != nil {
		t.Fatalf("hash %s: %v", dir, err)
	}
	return h
}

// rowOf returns the status row of skill in agent.
func rowOf(t *testing.T, v *vault.Vault, agent config.Agent, skill string) Row {
	t.Helper()
	rows, err := Status(v, []config.Agent{agent}, Filter{Skills: []string{skill}})
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows for %s, want 1", len(rows), skill)
	}
	return rows[0]
}

// mustSymlink makes link point at value.
func mustSymlink(t *testing.T, value, link string) {
	t.Helper()
	if err := os.Symlink(value, link); err != nil {
		t.Fatal(err)
	}
}

// entryKind is "link", "dir" or "none" for the entry at path, not followed.
func entryKind(t *testing.T, path string) string {
	t.Helper()
	info, err := os.Lstat(path)
	switch {
	case os.IsNotExist(err):
		return "none"
	case err != nil:
		t.Fatal(err)
	case info.Mode()&os.ModeSymlink != 0:
		return "link"
	case info.IsDir():
		return "dir"
	}
	return "other"
}

// lockEntry returns the lock entry of skill in agent and whether it exists.
func lockEntry(t *testing.T, agent config.Agent, skill string) (target.LockEntry, bool) {
	t.Helper()
	l, err := target.ReadLock(agent.Path)
	if err != nil {
		t.Fatal(err)
	}
	e, ok := l.Skills[skill]
	return e, ok
}

func TestInstallSymlink(t *testing.T) {
	v := fixtureVault(t)
	agent := modeAgent(t, "claude", config.InstallSymlink)
	before := dirHash(t, v.SkillDir(linkSkill))

	acts, err := Install(v, []config.Agent{agent}, []string{linkSkill}, Options{})
	if err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	if got := summarize(acts); !slices.Equal(got, []string{"install " + linkSkill}) {
		t.Errorf("actions = %v", got)
	}
	dest := filepath.Join(agent.Path, linkSkill)
	value, err := os.Readlink(dest)
	if err != nil {
		t.Fatalf("installed entry is not a link: %v", err)
	}
	want, _ := filepath.Abs(v.SkillDir(linkSkill))
	if value != want {
		t.Errorf("link value = %s, want %s", value, want)
	}
	if !filepath.IsAbs(value) {
		t.Errorf("link value %s is not absolute", value)
	}
	if _, err := os.Lstat(filepath.Join(agent.Path, "."+linkSkill+".sapato-tmp")); !os.IsNotExist(err) {
		t.Errorf("staging link left behind (err %v)", err)
	}
	e, ok := lockEntry(t, agent, linkSkill)
	if !ok || e.Mode != target.ModeSymlink || e.Hash != before {
		t.Errorf("lock entry = %+v (present %v), want mode symlink and hash %s", e, ok, before)
	}
	if r := rowOf(t, v, agent, linkSkill); r.Status != Synced || r.Mode != ModeSymlink {
		t.Errorf("row = %+v, want synced symlink", r)
	}
	if got := dirHash(t, v.SkillDir(linkSkill)); got != before {
		t.Errorf("vault hash changed: %s, want %s", got, before)
	}
}

func TestInstallSymlinkRelativeVault(t *testing.T) {
	v := fixtureVault(t)
	agent := modeAgent(t, "claude", config.InstallSymlink)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(wd, v.Path)
	if err != nil {
		t.Fatal(err)
	}
	relVault, err := vault.Open(rel + "/./")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Install(relVault, []config.Agent{agent}, []string{linkSkill}, Options{}); err != nil {
		t.Fatalf("Install() error = %v", err)
	}
	value, err := os.Readlink(filepath.Join(agent.Path, linkSkill))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(v.Path, "skills", linkSkill); value != want {
		t.Errorf("link value = %s, want the absolute, cleaned %s", value, want)
	}
}

func TestStatusSymlink(t *testing.T) {
	tests := []struct {
		name     string
		mode     string // the agent's mode at install time
		prep     func(t *testing.T, v *vault.Vault, dest string)
		want     State
		wantMode string
	}{
		{
			name:     "link to the vault is synced",
			mode:     config.InstallSymlink,
			want:     Synced,
			wantMode: ModeSymlink,
		},
		{
			name: "a changed vault skill keeps the link synced, never outdated",
			mode: config.InstallSymlink,
			prep: func(t *testing.T, v *vault.Vault, _ string) {
				writeTestFile(t, filepath.Join(v.SkillDir(linkSkill), "extra.md"), "more\n")
			},
			want:     Synced,
			wantMode: ModeSymlink,
		},
		{
			name: "link gone is missing",
			mode: config.InstallSymlink,
			prep: func(t *testing.T, _ *vault.Vault, dest string) {
				if err := os.Remove(dest); err != nil {
					t.Fatal(err)
				}
			},
			want:     Missing,
			wantMode: ModeSymlink,
		},
		{
			name: "dangling link after the vault skill is removed is orphaned",
			mode: config.InstallSymlink,
			prep: func(t *testing.T, v *vault.Vault, _ string) {
				if err := os.RemoveAll(v.SkillDir(linkSkill)); err != nil {
					t.Fatal(err)
				}
			},
			want:     Orphaned,
			wantMode: ModeSymlink,
		},
		{
			name: "link pointing elsewhere is modified",
			mode: config.InstallSymlink,
			prep: func(t *testing.T, v *vault.Vault, dest string) {
				other := testfixtures.CopyTree(t, v.SkillDir(linkSkill))
				if err := os.Remove(dest); err != nil {
					t.Fatal(err)
				}
				mustSymlink(t, other, dest)
			},
			want:     Modified,
			wantMode: ModeSymlink,
		},
		{
			name: "link replaced by a real folder is modified",
			mode: config.InstallSymlink,
			prep: func(t *testing.T, v *vault.Vault, dest string) {
				if err := os.Remove(dest); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(testfixtures.CopyTree(t, v.SkillDir(linkSkill)), dest); err != nil {
					t.Fatal(err)
				}
			},
			want:     Modified,
			wantMode: ModeSymlink,
		},
		{
			name: "a relative link to the vault is synced",
			mode: config.InstallSymlink,
			prep: func(t *testing.T, v *vault.Vault, dest string) {
				rel, err := filepath.Rel(filepath.Dir(dest), v.SkillDir(linkSkill))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(dest); err != nil {
					t.Fatal(err)
				}
				mustSymlink(t, rel, dest)
			},
			want:     Synced,
			wantMode: ModeSymlink,
		},
		{
			name: "a copy entry that finds a link to the vault is modified",
			mode: config.InstallCopy,
			prep: func(t *testing.T, v *vault.Vault, dest string) {
				if err := os.RemoveAll(dest); err != nil {
					t.Fatal(err)
				}
				mustSymlink(t, v.SkillDir(linkSkill), dest)
			},
			want:     Modified,
			wantMode: ModeCopy,
		},
		{
			name: "a copy entry that finds a broken link is modified",
			mode: config.InstallCopy,
			prep: func(t *testing.T, _ *vault.Vault, dest string) {
				if err := os.RemoveAll(dest); err != nil {
					t.Fatal(err)
				}
				mustSymlink(t, filepath.Join(t.TempDir(), "gone"), dest)
			},
			want:     Modified,
			wantMode: ModeCopy,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := fixtureVault(t)
			agent := modeAgent(t, "claude", tt.mode)
			installFor(t, v, agent, linkSkill)
			if tt.prep != nil {
				tt.prep(t, v, filepath.Join(agent.Path, linkSkill))
			}
			r := rowOf(t, v, agent, linkSkill)
			if r.Status != tt.want || r.Mode != tt.wantMode {
				t.Errorf("row = %+v, want %s %s", r, tt.want, tt.wantMode)
			}
		})
	}
}

func TestStatusUnmanagedLinks(t *testing.T) {
	v := fixtureVault(t)
	agent := modeAgent(t, "claude", config.InstallCopy)
	mustSymlink(t, v.SkillDir(linkSkill), filepath.Join(agent.Path, linkSkill))
	mustSymlink(t, filepath.Join(t.TempDir(), "gone"), filepath.Join(agent.Path, "ghost"))

	rows, err := Status(v, []config.Agent{agent}, Filter{Skills: []string{linkSkill, "ghost"}})
	if err != nil {
		t.Fatal(err)
	}
	want := []Row{{Skill: linkSkill, Agent: "claude", Status: Unmanaged, Compatible: true}}
	if !slices.Equal(rows, want) {
		t.Errorf("rows = %+v, want %+v (a broken unmanaged link has no row)", rows, want)
	}
}

// TestRemoveTargetEntryKeepsVault covers every path that removes a symlinked
// target entry: the vault skill it points to must keep its hash.
func TestRemoveTargetEntryKeepsVault(t *testing.T) {
	tests := []struct {
		name     string
		mode     string // agent mode at install time
		prep     func(t *testing.T, v *vault.Vault, agent *config.Agent)
		run      func(v *vault.Vault, agent config.Agent) error
		wantKind string // entry kind left at the path
		wantLock bool   // the lock still has the skill
	}{
		{
			name: "uninstall a synced link",
			mode: config.InstallSymlink,
			run: func(v *vault.Vault, a config.Agent) error {
				_, err := Uninstall(v, []config.Agent{a}, []string{linkSkill}, Options{})
				return err
			},
			wantKind: "none",
		},
		{
			name: "uninstall a copy entry that finds a link, with force",
			mode: config.InstallCopy,
			prep: func(t *testing.T, v *vault.Vault, a *config.Agent) {
				dest := filepath.Join(a.Path, linkSkill)
				if err := os.RemoveAll(dest); err != nil {
					t.Fatal(err)
				}
				mustSymlink(t, v.SkillDir(linkSkill), dest)
			},
			run: func(v *vault.Vault, a config.Agent) error {
				_, err := Uninstall(v, []config.Agent{a}, []string{linkSkill}, Options{Force: true})
				return err
			},
			wantKind: "none",
		},
		{
			name: "install a copy over a copy entry that finds a link, with force",
			mode: config.InstallCopy,
			prep: func(t *testing.T, v *vault.Vault, a *config.Agent) {
				dest := filepath.Join(a.Path, linkSkill)
				if err := os.RemoveAll(dest); err != nil {
					t.Fatal(err)
				}
				mustSymlink(t, v.SkillDir(linkSkill), dest)
			},
			run: func(v *vault.Vault, a config.Agent) error {
				_, err := Install(v, []config.Agent{a}, []string{linkSkill}, Options{Force: true})
				return err
			},
			wantKind: "dir",
			wantLock: true,
		},
		{
			name: "install a copy over an unmanaged link to the vault, with force",
			mode: config.InstallCopy,
			prep: func(t *testing.T, v *vault.Vault, a *config.Agent) {
				dest := filepath.Join(a.Path, linkSkill)
				if err := os.RemoveAll(dest); err != nil {
					t.Fatal(err)
				}
				if err := target.WriteLock(a.Path, target.Lock{}); err != nil {
					t.Fatal(err)
				}
				mustSymlink(t, v.SkillDir(linkSkill), dest)
			},
			run: func(v *vault.Vault, a config.Agent) error {
				_, err := Install(v, []config.Agent{a}, []string{linkSkill}, Options{Force: true})
				return err
			},
			wantKind: "dir",
			wantLock: true,
		},
		{
			name: "convert a link to a copy through install",
			mode: config.InstallSymlink,
			prep: func(_ *testing.T, _ *vault.Vault, a *config.Agent) { a.Install = config.InstallCopy },
			run: func(v *vault.Vault, a config.Agent) error {
				_, err := Install(v, []config.Agent{a}, []string{linkSkill}, Options{})
				return err
			},
			wantKind: "dir",
			wantLock: true,
		},
		{
			name: "re-install a synced link",
			mode: config.InstallSymlink,
			run: func(v *vault.Vault, a config.Agent) error {
				_, err := Install(v, []config.Agent{a}, []string{linkSkill}, Options{})
				return err
			},
			wantKind: "link",
			wantLock: true,
		},
		{
			name: "update with force over a link elsewhere",
			mode: config.InstallSymlink,
			prep: func(t *testing.T, v *vault.Vault, a *config.Agent) {
				dest := filepath.Join(a.Path, linkSkill)
				if err := os.Remove(dest); err != nil {
					t.Fatal(err)
				}
				mustSymlink(t, testfixtures.CopyTree(t, v.SkillDir(linkSkill)), dest)
			},
			run: func(v *vault.Vault, a config.Agent) error {
				_, err := Update(v, []config.Agent{a}, nil, Options{Force: true})
				return err
			},
			wantKind: "link",
			wantLock: true,
		},
		{
			name: "sync prune of a link",
			mode: config.InstallSymlink,
			run: func(v *vault.Vault, a config.Agent) error {
				v.Assignments = map[string][]string{a.ID: {}}
				_, err := Sync(v, []config.Agent{a}, SyncOptions{Prune: true})
				return err
			},
			wantKind: "none",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := fixtureVault(t)
			agent := modeAgent(t, "claude", tt.mode)
			installFor(t, v, agent, linkSkill)
			if tt.prep != nil {
				tt.prep(t, v, &agent)
			}
			skillDir := v.SkillDir(linkSkill)
			before := dirHash(t, skillDir)
			vaultSnap := snapshot(t, skillDir)

			if err := tt.run(v, agent); err != nil {
				t.Fatalf("run error = %v", err)
			}
			if got := dirHash(t, skillDir); got != before {
				t.Errorf("vault skill hash = %s, want unchanged %s", got, before)
			}
			if got := snapshot(t, skillDir); !mapsEqual(got, vaultSnap) {
				t.Errorf("vault skill folder changed:\n%v\nwant\n%v", got, vaultSnap)
			}
			dest := filepath.Join(agent.Path, linkSkill)
			if got := entryKind(t, dest); got != tt.wantKind {
				t.Errorf("entry = %s, want %s", got, tt.wantKind)
			}
			if _, ok := lockEntry(t, agent, linkSkill); ok != tt.wantLock {
				t.Errorf("lock has skill = %v, want %v", ok, tt.wantLock)
			}
			if tt.wantLock {
				if r := rowOf(t, v, agent, linkSkill); r.Status != Synced || r.Mode != agent.Mode() {
					t.Errorf("row = %+v, want synced in %s", r, agent.Mode())
				}
			}
		})
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

func TestUninstallModifiedLinkNeedsForce(t *testing.T) {
	v := fixtureVault(t)
	agent := modeAgent(t, "claude", config.InstallSymlink)
	installFor(t, v, agent, linkSkill)
	other := testfixtures.CopyTree(t, v.SkillDir(linkSkill))
	otherHash := dirHash(t, other)
	dest := filepath.Join(agent.Path, linkSkill)
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	mustSymlink(t, other, dest)

	_, err := Uninstall(v, []config.Agent{agent}, []string{linkSkill}, Options{})
	if err == nil || !strings.Contains(err.Error(), linkSkill+" in claude: modified") {
		t.Fatalf("Uninstall() error = %v, want a modified refusal", err)
	}
	if _, err := Uninstall(v, []config.Agent{agent}, []string{linkSkill}, Options{Force: true}); err != nil {
		t.Fatalf("Uninstall(force) error = %v", err)
	}
	if got := entryKind(t, dest); got != "none" {
		t.Errorf("entry = %s, want none", got)
	}
	if got := dirHash(t, other); got != otherHash {
		t.Errorf("the link's target changed: %s, want %s", got, otherHash)
	}
}

func TestUpdateSkipsLinks(t *testing.T) {
	v := fixtureVault(t)
	agent := modeAgent(t, "claude", config.InstallSymlink)
	installFor(t, v, agent, linkSkill)
	writeTestFile(t, filepath.Join(v.SkillDir(linkSkill), "extra.md"), "more\n")
	lockBefore, _ := lockEntry(t, agent, linkSkill)

	acts, err := Update(v, []config.Agent{agent}, nil, Options{})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	for _, a := range acts {
		if a.Skill == linkSkill {
			t.Errorf("Update acted on the link: %+v", a)
		}
	}
	if after, _ := lockEntry(t, agent, linkSkill); after != lockBefore {
		t.Errorf("lock entry = %+v, want unchanged %+v", after, lockBefore)
	}
}

func TestLinkNote(t *testing.T) {
	tests := []struct {
		name string
		mode string
		prep func(t *testing.T, v *vault.Vault, dest string)
		want string
	}{
		{
			name: "synced link",
			mode: config.InstallSymlink,
			want: linkSkill + " in claude: symlink to the vault, no differences",
		},
		{
			name: "copy has no note",
			mode: config.InstallCopy,
		},
		{
			name: "link elsewhere has no note",
			mode: config.InstallSymlink,
			prep: func(t *testing.T, v *vault.Vault, dest string) {
				if err := os.Remove(dest); err != nil {
					t.Fatal(err)
				}
				mustSymlink(t, testfixtures.CopyTree(t, v.SkillDir(linkSkill)), dest)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := fixtureVault(t)
			agent := modeAgent(t, "claude", tt.mode)
			installFor(t, v, agent, linkSkill)
			if tt.prep != nil {
				tt.prep(t, v, filepath.Join(agent.Path, linkSkill))
			}
			got, err := LinkNote(v, agent, linkSkill)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("LinkNote() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAdoptRefusesSymlink(t *testing.T) {
	tests := []struct {
		name     string
		skills   []string
		wantErr  string
		wantActs []string
	}{
		{
			name:    "literal name is refused",
			skills:  []string{"linked"},
			wantErr: "linked in claude: symlink, adopt copies real folders only",
		},
		{
			name:     "glob skips it",
			skills:   []string{"link*"},
			wantActs: []string{"skip linked: symlink"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := fixtureVault(t)
			agent := modeAgent(t, "claude", config.InstallCopy)
			mustSymlink(t, v.SkillDir(linkSkill), filepath.Join(agent.Path, "linked"))
			before := snapshot(t, v.Path)

			acts, err := Adopt(v, []config.Agent{agent}, agent, tt.skills, Options{})
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Adopt() error = %v, want %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("Adopt() error = %v", err)
			}
			if got := summarize(acts); !slices.Equal(got, tt.wantActs) {
				t.Errorf("actions = %v, want %v", got, tt.wantActs)
			}
			if !mapsEqual(snapshot(t, v.Path), before) {
				t.Error("vault changed")
			}
			if _, ok := lockEntry(t, agent, "linked"); ok {
				t.Error("link recorded in the lock")
			}
		})
	}
}

func TestUnmanagedCopiesLeavesOutLinks(t *testing.T) {
	v := fixtureVault(t)
	agent := modeAgent(t, "claude", config.InstallCopy)
	mustSymlink(t, v.SkillDir(linkSkill), filepath.Join(agent.Path, "linked"))
	writeSkillDir(t, filepath.Join(agent.Path, "real"), "real")

	copies, err := UnmanagedCopies(v, []config.Agent{agent})
	if err != nil {
		t.Fatal(err)
	}
	if len(copies) != 1 || copies[0].Skill != "real" {
		t.Errorf("copies = %+v, want only real", copies)
	}
}

func TestInstallConvertsMode(t *testing.T) {
	tests := []struct {
		name     string
		from, to string
		prep     func(t *testing.T, v *vault.Vault, dest string)
		force    bool
		wantErr  string
		wantKind string
	}{
		{name: "copy to symlink", from: config.InstallCopy, to: config.InstallSymlink, wantKind: "link"},
		{name: "symlink to copy", from: config.InstallSymlink, to: config.InstallCopy, wantKind: "dir"},
		{
			name: "outdated copy to symlink",
			from: config.InstallCopy, to: config.InstallSymlink,
			prep: func(t *testing.T, v *vault.Vault, _ string) {
				writeTestFile(t, filepath.Join(v.SkillDir(linkSkill), "extra.md"), "more\n")
			},
			wantKind: "link",
		},
		{
			name: "modified copy is refused without force",
			from: config.InstallCopy, to: config.InstallSymlink,
			prep: func(t *testing.T, _ *vault.Vault, dest string) {
				writeTestFile(t, filepath.Join(dest, "local.md"), "edit\n")
			},
			wantErr:  linkSkill + " in claude: modified",
			wantKind: "dir",
		},
		{
			name: "modified copy is converted with force",
			from: config.InstallCopy, to: config.InstallSymlink,
			prep: func(t *testing.T, _ *vault.Vault, dest string) {
				writeTestFile(t, filepath.Join(dest, "local.md"), "edit\n")
			},
			force:    true,
			wantKind: "link",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := fixtureVault(t)
			agent := modeAgent(t, "claude", tt.from)
			installFor(t, v, agent, linkSkill)
			dest := filepath.Join(agent.Path, linkSkill)
			if tt.prep != nil {
				tt.prep(t, v, dest)
			}
			before := dirHash(t, v.SkillDir(linkSkill))
			agent.Install = tt.to
			_, err := Install(v, []config.Agent{agent}, []string{linkSkill}, Options{Force: tt.force})
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Install() error = %v, want %q", err, tt.wantErr)
				}
			} else if err != nil {
				t.Fatalf("Install() error = %v", err)
			}
			if got := entryKind(t, dest); got != tt.wantKind {
				t.Errorf("entry = %s, want %s", got, tt.wantKind)
			}
			if got := dirHash(t, v.SkillDir(linkSkill)); got != before {
				t.Errorf("vault hash changed to %s, want %s", got, before)
			}
			if tt.wantErr == "" {
				if r := rowOf(t, v, agent, linkSkill); r.Status != Synced || r.Mode != tt.to {
					t.Errorf("row = %+v, want synced %s", r, tt.to)
				}
			}
		})
	}
}

func TestSyncConvertsMode(t *testing.T) {
	tests := []struct {
		name     string
		from, to string
		prep     func(t *testing.T, v *vault.Vault, dest string)
		force    bool
		wantPlan []string
		wantKind string
		wantMode string // row mode after the sync
	}{
		{
			name: "synced copy becomes a link",
			from: config.InstallCopy, to: config.InstallSymlink,
			wantPlan: []string{"install code-review in claude"},
			wantKind: "link", wantMode: ModeSymlink,
		},
		{
			name: "synced link becomes a copy",
			from: config.InstallSymlink, to: config.InstallCopy,
			wantPlan: []string{"install code-review in claude"},
			wantKind: "dir", wantMode: ModeCopy,
		},
		{
			name: "outdated copy becomes a link",
			from: config.InstallCopy, to: config.InstallSymlink,
			prep: func(t *testing.T, v *vault.Vault, _ string) {
				writeTestFile(t, filepath.Join(v.SkillDir("code-review"), "extra.md"), "more\n")
			},
			wantPlan: []string{"update code-review in claude"},
			wantKind: "link", wantMode: ModeSymlink,
		},
		{
			name: "modified copy is skipped and reported",
			from: config.InstallCopy, to: config.InstallSymlink,
			prep: func(t *testing.T, _ *vault.Vault, dest string) {
				writeTestFile(t, filepath.Join(dest, "local.md"), "edit\n")
			},
			wantPlan: []string{"skip code-review in claude: modified"},
			wantKind: "dir", wantMode: ModeCopy,
		},
		{
			name: "modified copy is converted with force",
			from: config.InstallCopy, to: config.InstallSymlink,
			prep: func(t *testing.T, _ *vault.Vault, dest string) {
				writeTestFile(t, filepath.Join(dest, "local.md"), "edit\n")
			},
			force:    true,
			wantPlan: []string{"update code-review in claude"},
			wantKind: "link", wantMode: ModeSymlink,
		},
		{
			name: "matching mode is a no-op",
			from: config.InstallSymlink, to: config.InstallSymlink,
			wantKind: "link", wantMode: ModeSymlink,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := syncVault(t, `claude = ["code-review"]`+"\n", []string{"code-review"}, nil)
			agent := agentNamed(t, syncAgents(t), "claude")
			agent.Install = tt.from
			installFor(t, v, agent, "code-review")
			dest := filepath.Join(agent.Path, "code-review")
			if tt.prep != nil {
				tt.prep(t, v, dest)
			}
			before := dirHash(t, v.SkillDir("code-review"))
			agent.Install = tt.to

			plan, err := Sync(v, []config.Agent{agent}, SyncOptions{Options: Options{Force: tt.force}})
			if err != nil {
				t.Fatalf("Sync() error = %v", err)
			}
			if got := planLines(plan); !slices.Equal(got, sortedCopy(tt.wantPlan)) {
				t.Errorf("plan = %v, want %v", got, tt.wantPlan)
			}
			if got := entryKind(t, dest); got != tt.wantKind {
				t.Errorf("entry = %s, want %s", got, tt.wantKind)
			}
			if r := rowOf(t, v, agent, "code-review"); r.Mode != tt.wantMode {
				t.Errorf("row = %+v, want mode %s", r, tt.wantMode)
			}
			if got := dirHash(t, v.SkillDir("code-review")); got != before {
				t.Errorf("vault hash changed to %s, want %s", got, before)
			}
		})
	}
}

func TestDoctorModeMismatch(t *testing.T) {
	v := syncVault(t, "", []string{"code-review", "lint"}, nil)
	agents := syncAgents(t)
	claude := agentNamed(t, agents, "claude")
	installFor(t, v, claude, "code-review")
	claude.Install = config.InstallSymlink
	installFor(t, v, claude, "lint")
	for i := range agents {
		if agents[i].ID == "claude" {
			agents[i] = claude
		}
	}

	findings, err := Doctor(v, agents)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range findings {
		if f.Kind == FindingModeMismatch {
			got = append(got, string(f.Severity)+" "+f.Message)
		}
	}
	want := []string{"warn code-review in claude: installed as copy, agent uses symlink (run sapato sync or install)"}
	if !slices.Equal(got, want) {
		t.Errorf("mismatch findings = %v, want %v", got, want)
	}
}

func TestLinkValue(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "real", "SKILL.md"), "x")
	mustSymlink(t, "/some/where", filepath.Join(dir, "link"))
	tests := []struct {
		name string
		want string
	}{
		{"link", "/some/where"},
		{"real", ""},
		{"absent", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LinkValue(filepath.Join(dir, tt.name))
			if err != nil || got != tt.want {
				t.Errorf("LinkValue() = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

// TestVaultGuard covers an agent dir that is, or links to, the vault's skills
// dir: no operation removes or replaces a vault skill, even with force.
func TestVaultGuard(t *testing.T) {
	agentDirs := []struct {
		name string
		dir  func(t *testing.T, v *vault.Vault) string
	}{
		{"agent dir links to vault skills", func(t *testing.T, v *vault.Vault) string {
			link := filepath.Join(t.TempDir(), "skills")
			mustSymlink(t, filepath.Join(v.Path, "skills"), link)
			return link
		}},
		{"agent dir is vault skills", func(_ *testing.T, v *vault.Vault) string {
			return filepath.Join(v.Path, "skills")
		}},
	}
	ops := []struct {
		name  string
		mode  string
		stale bool // the lock hash differs from the vault's, so update acts
		run   func(v *vault.Vault, a config.Agent) error
	}{
		{"install copy with force", config.InstallCopy, false, func(v *vault.Vault, a config.Agent) error {
			_, err := Install(v, []config.Agent{a}, []string{linkSkill}, Options{Force: true})
			return err
		}},
		{"install symlink with force", config.InstallSymlink, false, func(v *vault.Vault, a config.Agent) error {
			_, err := Install(v, []config.Agent{a}, []string{linkSkill}, Options{Force: true})
			return err
		}},
		{"update with force", config.InstallSymlink, true, func(v *vault.Vault, a config.Agent) error {
			_, err := Update(v, []config.Agent{a}, []string{linkSkill}, Options{Force: true})
			return err
		}},
		{"uninstall with force", config.InstallCopy, false, func(v *vault.Vault, a config.Agent) error {
			_, err := Uninstall(v, []config.Agent{a}, []string{linkSkill}, Options{Force: true})
			return err
		}},
		{"sync prune with force", config.InstallCopy, false, func(v *vault.Vault, a config.Agent) error {
			v.Assignments = map[string][]string{a.ID: {}}
			_, err := Sync(v, []config.Agent{a}, SyncOptions{Prune: true, Force: true})
			return err
		}},
	}
	for _, relative := range []bool{false, true} {
		for _, d := range agentDirs {
			for _, op := range ops {
				name := d.name + "/" + op.name
				if relative {
					name = "relative vault/" + name
				}
				t.Run(name, func(t *testing.T) {
					testVaultGuardCase(t, relative, d.dir, op.mode, op.stale, op.run)
				})
			}
		}
	}
}

// testVaultGuardCase runs one TestVaultGuard case. With relative, the vault is
// opened through a path relative to the cwd while the agent path stays absolute.
func testVaultGuardCase(t *testing.T, relative bool, agentDir func(*testing.T, *vault.Vault) string, mode string, stale bool, run func(*vault.Vault, config.Agent) error) {
	v := fixtureVault(t)
	agent := config.Agent{ID: "claude", Path: agentDir(t, v), Install: mode}
	if relative {
		t.Chdir(filepath.Dir(v.Path))
		rv, err := vault.Open(filepath.Base(v.Path))
		if err != nil {
			t.Fatal(err)
		}
		v = rv
	}
	skills, err := v.Skills()
	if err != nil {
		t.Fatal(err)
	}
	var hash string
	for _, s := range skills {
		if s.Name == linkSkill {
			hash = s.Hash
		}
	}
	if stale {
		hash = "stale"
	}
	// A lock entry makes the skill managed, so uninstall and prune act on it.
	lock := target.Lock{Skills: map[string]target.LockEntry{linkSkill: {Hash: hash}}}
	if err := target.WriteLock(agent.Path, lock); err != nil {
		t.Fatal(err)
	}
	skillDir := v.SkillDir(linkSkill)
	before := dirHash(t, skillDir)
	snap := snapshot(t, skillDir)

	err = run(v, agent)
	want := linkSkill + " in claude: target is inside the vault"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want %q", err, want)
	}
	if got := entryKind(t, skillDir); got != "dir" {
		t.Errorf("vault skill entry = %s, want dir", got)
	}
	if got := dirHash(t, skillDir); got != before {
		t.Errorf("vault skill hash = %s, want unchanged %s", got, before)
	}
	if got := snapshot(t, skillDir); !mapsEqual(got, snap) {
		t.Errorf("vault skill folder changed:\n%v\nwant\n%v", got, snap)
	}
}
