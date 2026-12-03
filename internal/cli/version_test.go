package cli

import "testing"

func TestResolveVersion(t *testing.T) {
	tests := []struct {
		name          string
		ldflags       string
		moduleVersion string
		want          string
	}{
		{name: "ldflags wins over build info", ldflags: "v1.2.3", moduleVersion: "v9.9.9", want: "v1.2.3"},
		{name: "ldflags alone", ldflags: "abc1234-dirty", want: "abc1234-dirty"},
		{name: "build info when no ldflags", moduleVersion: "v1.4.0", want: "v1.4.0"},
		{name: "devel build info is dev", moduleVersion: "(devel)", want: "dev"},
		{name: "empty build info is dev", want: "dev"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := resolveVersion(tt.ldflags, tt.moduleVersion); got != tt.want {
				t.Errorf("resolveVersion(%q, %q) = %q, want %q", tt.ldflags, tt.moduleVersion, got, tt.want)
			}
		})
	}
}

func TestVersionFlag(t *testing.T) {
	saved := version
	t.Cleanup(func() { version = saved })
	tests := []struct {
		name    string
		version string
		want    string
	}{
		{name: "ldflags value", version: "v1.2.3", want: "sapato v1.2.3\n"},
		{name: "unset is dev in tests", version: "", want: "sapato dev\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			version = tt.version
			code, stdout, stderr := runCLI("--version")
			if code != 0 || stdout != tt.want || stderr != "" {
				t.Errorf("--version = (%d, %q, %q), want (0, %q, \"\")", code, stdout, stderr, tt.want)
			}
		})
	}
}
