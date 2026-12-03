package ops

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/lthiagol/sapato/internal/config"
	"github.com/lthiagol/sapato/internal/hashdir"
	"github.com/lthiagol/sapato/internal/target"
	"github.com/lthiagol/sapato/internal/vault"
)

// State is the status of one skill in one agent (spec §6).
type State string

const (
	NotInstalled State = "not-installed"
	Invalid      State = "invalid"
	Synced       State = "synced"
	Outdated     State = "outdated"
	Modified     State = "modified"
	Orphaned     State = "orphaned"
	Unmanaged    State = "unmanaged"
	Missing      State = "missing"
	Incompatible State = "incompatible"
)

// Row is the status of one skill in one agent.
type Row struct {
	Skill      string `json:"skill"`
	Agent      string `json:"agent"`
	Status     State  `json:"status"`
	Compatible bool   `json:"compatible"`
	// Mode is the install mode the lock records for a managed pair (ModeCopy or
	// ModeSymlink), and empty when the pair is not in the lock.
	Mode string `json:"mode,omitempty"`
}

// Install modes of a managed pair, as Row.Mode reports them (spec §6, §8.1).
const (
	ModeCopy    = config.InstallCopy
	ModeSymlink = config.InstallSymlink
)

// Filter narrows Status. Skills are path.Match globs; a skill matches when any
// glob matches it. An empty Skills matches every skill.
type Filter struct {
	Skills []string
}

// presence is what Status knows about one skill in one agent. Hashes are only
// meaningful when the matching in* flag is set.
type presence struct {
	inVault    bool
	valid      bool
	vaultHash  string
	inLock     bool
	lockHash   string
	inTarget   bool
	targetHash string
	// incompatible is set when the skill is not compatible with the agent (spec §3).
	incompatible bool
	// lockLink is set when the lock records a symlinked install (spec §8.1).
	lockLink bool
	// targetLink is set when the target entry is a symlink, and linkToVault when
	// that link resolves to the vault skill folder.
	targetLink  bool
	linkToVault bool
}

// classify applies the precedence of spec §6. A target that differs from its
// lock entry is reported as modified before any vault comparison.
func classify(p presence) State {
	switch {
	case !p.inLock && p.inTarget:
		return Unmanaged
	case !p.inLock && p.inVault && p.incompatible:
		return Incompatible
	case !p.inLock && p.inVault && !p.valid:
		return Invalid
	case !p.inLock:
		return NotInstalled
	case !p.inTarget:
		return Missing
	case p.lockLink:
		return classifyLink(p)
	case p.targetLink:
		// A copy entry that finds a symlink in its place.
		return Modified
	case p.targetHash != p.lockHash:
		return Modified
	case !p.inVault:
		return Orphaned
	case p.vaultHash != p.lockHash:
		return Outdated
	default:
		return Synced
	}
}

// classifyLink applies spec §8.1 to a symlinked install that is in its target.
// The content is the vault's, so it is never outdated.
func classifyLink(p presence) State {
	switch {
	case !p.inVault:
		return Orphaned
	case p.targetLink && p.linkToVault:
		return Synced
	default:
		return Modified
	}
}

// Status reports the status of each skill for each agent, over the vault and
// the agents' target dirs. Rows are sorted by skill name, then in the order of
// agents. A pair with the skill absent from the vault, the target and the lock
// has no row.
func Status(v *vault.Vault, agents []config.Agent, f Filter) ([]Row, error) {
	for _, p := range f.Skills {
		if _, err := path.Match(p, ""); err != nil {
			return nil, fmt.Errorf("status: bad skill pattern %q: %w", p, err)
		}
	}

	skills, err := v.Skills()
	if err != nil {
		return nil, fmt.Errorf("status: %w", err)
	}
	vaultHash := make(map[string]string, len(skills))
	valid := make(map[string]bool, len(skills))
	names := make(map[string]bool, len(skills))
	for _, s := range skills {
		vaultHash[s.Name] = s.Hash
		valid[s.Name] = s.Valid
		names[s.Name] = true
	}

	type view struct {
		agent   config.Agent
		lock    target.Lock
		folders map[string]bool
	}
	views := make([]view, 0, len(agents))
	for _, a := range agents {
		lock, err := target.ReadLock(a.Path)
		if err != nil {
			return nil, fmt.Errorf("status: %w", err)
		}
		folders, err := target.Scan(a.Path)
		if err != nil {
			return nil, fmt.Errorf("status: %w", err)
		}
		vw := view{agent: a, lock: lock, folders: make(map[string]bool, len(folders))}
		for _, name := range folders {
			vw.folders[name] = true
			names[name] = true
		}
		for name := range lock.Skills {
			names[name] = true
			if vw.folders[name] || !managedName(name) {
				continue
			}
			// A broken symlink counts only when the lock names it (spec §6).
			link, err := isSymlink(filepath.Join(a.Path, name))
			if err != nil {
				return nil, fmt.Errorf("status: %w", err)
			}
			vw.folders[name] = link
		}
		views = append(views, vw)
	}

	rows := []Row{}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if !matchesAny(f.Skills, name) {
			continue
		}
		for _, vw := range views {
			var p presence
			p.vaultHash, p.inVault = vaultHash[name]
			p.valid = valid[name]
			var entry target.LockEntry
			entry, p.inLock = vw.lock.Skills[name]
			p.lockHash = entry.Hash
			p.inTarget = vw.folders[name]
			if !p.inVault && !p.inLock && !p.inTarget {
				continue
			}
			p.lockLink = entry.Symlinked()
			compatible := v.Compatible(name, vw.agent.ID)
			p.incompatible = !compatible
			dir := filepath.Join(vw.agent.Path, name)
			if p.inTarget {
				if p.targetLink, err = isSymlink(dir); err != nil {
					return nil, fmt.Errorf("status: %w", err)
				}
			}
			switch {
			case p.inTarget && p.targetLink && p.inLock && p.inVault:
				p.linkToVault = samePath(dir, v.SkillDir(name))
			case p.inTarget && !p.targetLink && p.inLock && !p.lockLink:
				p.targetHash, err = hashdir.Hash(dir)
				if err != nil {
					return nil, fmt.Errorf("status: %w", err)
				}
			}
			row := Row{Skill: name, Agent: vw.agent.ID, Status: classify(p), Compatible: compatible}
			if p.inLock {
				row.Mode = ModeCopy
				if p.lockLink {
					row.Mode = ModeSymlink
				}
			}
			rows = append(rows, row)
		}
	}
	return rows, nil
}

// isSymlink reports whether path is a symlink, without following it. A missing
// path is not one.
func isSymlink(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.Mode()&fs.ModeSymlink != 0, nil
}

// samePath reports whether a and b resolve to the same path. A path that does not
// resolve (a broken link, a missing folder) matches nothing.
func samePath(a, b string) bool {
	ra, err := filepath.EvalSymlinks(a)
	if err != nil {
		return false
	}
	rb, err := filepath.EvalSymlinks(b)
	if err != nil {
		return false
	}
	return ra == rb
}

// matchesAny reports whether name matches one of the globs, or whether there
// are no globs. The globs were checked by Status.
func matchesAny(globs []string, name string) bool {
	if len(globs) == 0 {
		return true
	}
	for _, g := range globs {
		if ok, _ := path.Match(g, name); ok {
			return true
		}
	}
	return false
}

// checkVaultGuard refuses every action that would remove or replace a target
// entry whose resolved path is the vault folder or lies inside it (spec §8.1).
// --force does not override it.
func checkVaultGuard(v *vault.Vault, actions []Action) error {
	root, err := absResolved(v.Path)
	if err != nil {
		return fmt.Errorf("resolve vault: %w", err)
	}
	var refused []string
	for _, a := range actions {
		if a.Op == OpSkip || a.Path == "" {
			continue
		}
		if entryInVault(root, a.Path) {
			refused = append(refused, fmt.Sprintf("%s in %s: target is inside the vault", a.Skill, a.Agent))
		}
	}
	if len(refused) > 0 {
		return errors.New(strings.Join(refused, "; "))
	}
	return nil
}

// absResolved resolves the symlinks in path and makes it absolute, so
// a vault opened through a relative path compares with absolute agent paths.
func absResolved(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(resolved)
}

// entryInVault reports whether the target entry at path is the vault root
// (already resolved and absolute) or lies inside it. It resolves the parent
// dirs of path, not path itself, so a link entry resolves to where the link
// lives. It fails closed: an existing entry whose parent cannot be resolved
// counts as inside. A missing entry with a missing parent is never removed.
func entryInVault(root, path string) bool {
	dir, err := absResolved(filepath.Dir(path))
	if err != nil {
		_, statErr := os.Lstat(path)
		return statErr == nil
	}
	return insideDir(root, filepath.Join(dir, filepath.Base(path)))
}

// insideDir reports whether path is root or lies inside it. Both must be
// absolute; a path Rel cannot relate counts as inside (fail closed).
func insideDir(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err != nil || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
