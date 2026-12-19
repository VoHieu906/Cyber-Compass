// Package buildinfo is what the build stamped into the binary with -ldflags -X: the release
// version from the repository's VERSION file, the git commit and the build time (backend/Dockerfile
// for images, backend/docker/ldflags.sh for development builds). Unstamped builds (go run, go test)
// keep the defaults.
package buildinfo

var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime = "unknown"
)
