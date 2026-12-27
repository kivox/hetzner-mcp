package server

import (
	"runtime/debug"
	"strings"
)

// Version is set by the release workflow with -X. Otherwise use the module
// version, which go build in a checkout may derive from VCS metadata.
var Version = "dev"

func init() {
	info, ok := debug.ReadBuildInfo()
	Version = buildVersion(Version, info, ok)
}

func buildVersion(release string, info *debug.BuildInfo, ok bool) string {
	if release != "dev" || !ok || info == nil || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return release
	}
	return strings.TrimPrefix(info.Main.Version, "v")
}
