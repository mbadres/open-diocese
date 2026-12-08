// Package appinfo describes the running application: name, version and environment.
// It is configured through APPLICATION_NAME, APPLICATION_VERSION and APPLICATION_ENVIRONMENT.
package appinfo

import (
	"fmt"
	"regexp"
	"runtime/debug"
)

// Environment is the deployment environment.
type Environment string

const (
	Development Environment = "development"
	Staging     Environment = "staging"
	Production  Environment = "production"
)

// DefaultName is used when APPLICATION_NAME is unset. Keep the product name here only.
const DefaultName = "open-diocese"

// Info identifies the running application.
type Info struct {
	Name        string
	Version     string
	Environment Environment
}

// String formats the info for logs, e.g. "open-diocese 1.2.0 (production)".
func (i Info) String() string {
	return fmt.Sprintf("%s %s (%s)", i.Name, i.Version, i.Environment)
}

// FromEnv reads the info via getenv (os.Getenv in production, a stub in tests).
//
//   - APPLICATION_NAME defaults to DefaultName.
//   - APPLICATION_VERSION defaults to the git tag the binary was built from, otherwise "dev"
//     (never a commit hash).
//   - APPLICATION_ENVIRONMENT must be "development", "staging" or "production"; it defaults to production, so a
//     missing variable never enables development behavior by accident.
func FromEnv(getenv func(string) string) (Info, error) {
	info := Info{
		Name:        getenv("APPLICATION_NAME"),
		Version:     getenv("APPLICATION_VERSION"),
		Environment: Environment(getenv("APPLICATION_ENVIRONMENT")),
	}
	if info.Name == "" {
		info.Name = DefaultName
	}
	if info.Version == "" {
		info.Version = buildVersion()
	}
	switch info.Environment {
	case "":
		info.Environment = Production
	case Development, Staging, Production:
	default:
		return Info{}, fmt.Errorf("APPLICATION_ENVIRONMENT: %q is invalid, want %q, %q or %q", info.Environment, Development, Staging, Production)
	}
	return info, nil
}

// pseudoVersion matches Go pseudo-versions, which Go records for untagged commits.
// They end in a timestamp and a commit hash, e.g. v0.0.0-20261207221500-c9a285641135.
var pseudoVersion = regexp.MustCompile(`\d{14}-[0-9a-f]{12}(\+dirty)?$`)

// buildVersion returns the release version recorded by `go build`: the git tag the
// binary was built from, e.g. v1.2.0. Untagged builds (pseudo-versions contain a
// commit hash), `go run` and `go test` yield "dev".
func buildVersion() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	return releaseVersion(bi.Main.Version)
}

// releaseVersion maps a recorded module version to a version without commit hash.
func releaseVersion(v string) string {
	if v == "" || v == "(devel)" || pseudoVersion.MatchString(v) {
		return "dev"
	}
	return v
}
