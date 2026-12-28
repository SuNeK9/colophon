package main

import (
	"runtime/debug"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	cases := []struct {
		name string
		v    string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"ldflags version wins", "0.1.0", &debug.BuildInfo{Main: debug.Module{Version: "v9.9.9"}}, true, "0.1.0"},
		{"go install module version", "dev", &debug.BuildInfo{Main: debug.Module{Version: "v0.1.1"}}, true, "0.1.1"},
		{"devel build keeps dev", "dev", &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, true, "dev"},
		{"dirty module version keeps dev", "dev", &debug.BuildInfo{Main: debug.Module{Version: "v0.1.0+dirty"}}, true, "dev"},
		{"pseudo version keeps dev", "dev", &debug.BuildInfo{Main: debug.Module{Version: "v0.1.1-0.20261228143000-abcdef123456"}}, true, "dev"},
		{"missing build info keeps dev", "dev", nil, false, "dev"},
		{"empty module version keeps dev", "dev", &debug.BuildInfo{}, true, "dev"},
	}
	for _, tc := range cases {
		if got := resolveVersion(tc.v, tc.info, tc.ok); got != tc.want {
			t.Errorf("%s: resolveVersion = %q, want %q", tc.name, got, tc.want)
		}
	}
}
