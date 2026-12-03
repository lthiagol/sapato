package cli

import "runtime/debug"

// version is the -X ldflags value, set by `make build`. Empty when unset.
var version string

// resolveVersion picks the version --version prints: the ldflags value, then
// the module version from the build info (set by `go install …@vX`), else dev.
func resolveVersion(ldflags, moduleVersion string) string {
	if ldflags != "" {
		return ldflags
	}
	if moduleVersion != "" && moduleVersion != "(devel)" {
		return moduleVersion
	}
	return "dev"
}

// buildVersion returns the module version recorded in the build info, or "".
func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.Main.Version
}
