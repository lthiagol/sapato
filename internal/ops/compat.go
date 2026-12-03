package ops

import (
	"fmt"
	"slices"

	"github.com/lthiagol/sapato/internal/vault"
)

// Compat returns the agents the vault skill skill is compatible with, or nil when
// it is compatible with every agent (spec §7).
func Compat(v *vault.Vault, skill string) ([]string, error) {
	if err := checkInVault(v, skill); err != nil {
		return nil, fmt.Errorf("compat %s: %w", skill, err)
	}
	return v.CompatAgents(skill), nil
}

// SetCompat sets the compatible list of the vault skill skill to agents (spec §3,
// §7). A nil agents list means every agent and removes the skill's table. An empty
// list is an error. Duplicate names are kept once, in the order given. Agents need
// not be configured here. When a check fails nothing is changed.
func SetCompat(v *vault.Vault, skill string, agents []string, opts Options) error {
	if err := checkInVault(v, skill); err != nil {
		return fmt.Errorf("compat %s: %w", skill, err)
	}
	var list []string
	if agents != nil {
		var err error
		if list, err = compatList(agents); err != nil {
			return fmt.Errorf("compat %s: %w", skill, err)
		}
	}
	if opts.DryRun {
		return nil
	}
	if err := v.EditCompat(map[string][]string{skill: list}); err != nil {
		return fmt.Errorf("compat %s: %w", skill, err)
	}
	return nil
}

// ToggleCompat flips the compatibility of the vault skill skill with each agent in
// agents: an agent it works with stops working with it, and the reverse. configured
// are the agents set up here. A skill with no list starts from all of them. When the
// result covers exactly the configured agents, the table is removed. It returns the
// new list, nil for every agent. A refused change is an error, as in SetCompat.
func ToggleCompat(v *vault.Vault, skill string, agents, configured []string) ([]string, error) {
	current, err := Compat(v, skill)
	if err != nil {
		return nil, err
	}
	list := slices.Clone(current)
	if list == nil {
		list = slices.Clone(configured)
	}
	for _, a := range agents {
		if i := slices.Index(list, a); i >= 0 {
			list = slices.Delete(list, i, i+1)
		} else {
			list = append(list, a)
		}
	}
	if sameAgents(list, configured) {
		list = nil
	}
	if err := SetCompat(v, skill, list, Options{}); err != nil {
		return nil, err
	}
	return list, nil
}

// NormalizeCompat returns the compatible list to store for agents, given the agents
// configured here: nil when agents names every configured agent, since then the skill
// has no table (spec §3), else agents as given.
func NormalizeCompat(agents, configured []string) []string {
	if agents != nil && sameAgents(agents, configured) {
		return nil
	}
	return agents
}

// compatList returns agents without duplicates, in the order given, as a compatible
// list. It is an error when the list is empty or a name is not an agent name.
func compatList(agents []string) ([]string, error) {
	var list []string
	for _, a := range agents {
		if !slices.Contains(list, a) {
			list = append(list, a)
		}
	}
	if err := vault.ValidateCompat(list); err != nil {
		return nil, err
	}
	return list, nil
}

// sameAgents reports whether a and b name the same agents.
func sameAgents(a, b []string) bool {
	for _, x := range a {
		if !slices.Contains(b, x) {
			return false
		}
	}
	for _, x := range b {
		if !slices.Contains(a, x) {
			return false
		}
	}
	return true
}

// checkInVault reports an error unless skill is a skill folder in the vault.
func checkInVault(v *vault.Vault, skill string) error {
	skills, err := v.Skills()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(skills, func(s vault.Skill) bool { return s.Name == skill }) {
		return fmt.Errorf("no skill in vault")
	}
	return nil
}
