package version

import "strings"

// Version is the semantic version of this ReMemos build.
// Release builds inject it automatically via:
//   -ldflags "-X rememos/internal/version.Version=0.3.4"
var Version = "0.3.4"

// Repo is the GitHub repository slug ("owner/repo") injected automatically by GitHub Actions
// via -ldflags "-X rememos/internal/version.Repo=${{ github.repository }}".
var Repo = ""

// Branch is the default branch hosting version.json (overridable via -ldflags).
var Branch = "main"

// DefaultUpdateURL derives the raw version.json URL from Repo + Branch when set.
func DefaultUpdateURL() string {
	slug := strings.Trim(strings.TrimSpace(Repo), "/")
	if slug == "" {
		return ""
	}
	br := strings.TrimSpace(Branch)
	if br == "" {
		br = "main"
	}
	return "https://raw.githubusercontent.com/" + slug + "/" + br + "/version.json"
}

// ReleasesURL returns the GitHub Releases page URL derived from Repo when set.
func ReleasesURL() string {
	slug := strings.Trim(strings.TrimSpace(Repo), "/")
	if slug == "" {
		return ""
	}
	return "https://github.com/" + slug + "/releases/latest"
}
