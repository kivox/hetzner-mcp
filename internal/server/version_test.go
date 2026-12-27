package server

import (
	"runtime/debug"
	"testing"
)

func TestBuildVersion(t *testing.T) {
	for _, tc := range []struct {
		release, module, want string
		ok                    bool
	}{
		{"1.2.3", "v9.0.0", "1.2.3", true},
		{"dev", "v1.2.3", "1.2.3", true},
		{"dev", "(devel)", "dev", true},
		{"dev", "", "dev", true},
		{"dev", "", "dev", false},
	} {
		var info *debug.BuildInfo
		if tc.ok {
			info = &debug.BuildInfo{Main: debug.Module{Version: tc.module}}
		}
		if got := buildVersion(tc.release, info, tc.ok); got != tc.want {
			t.Errorf("%+v: got %q", tc, got)
		}
	}
}
