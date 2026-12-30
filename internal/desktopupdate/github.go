package desktopupdate

import (
	"net/http"
	"regexp"
)

// GitHub packages always come from the public distribution repository. Do not
// accept repository names, asset names or mirror URLs from the update feed.
const GitHubRepo = "zuozhiwei/yihang-releases"

var releaseVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-beta\.[1-9][0-9]*)?$`)

func GitHubFilename(platform, version string) string {
	if len(version) > 64 || !releaseVersion.MatchString(version) || !ValidVersion(version) {
		return ""
	}
	prefix := "YiHang-v" + version + "-"
	switch platform {
	case "windows-x64":
		return prefix + "Windows-x64.exe"
	case "windows-x64-portable":
		return prefix + "Windows-x64-Portable.exe"
	case "macos-x64":
		return prefix + "macOS-x64.dmg"
	case "macos-arm64":
		return prefix + "macOS-arm64.dmg"
	}
	return ""
}

func GitHubURL(platform, version string) string {
	name := GitHubFilename(platform, version)
	if name == "" {
		return ""
	}
	return "https://github.com/" + GitHubRepo + "/releases/download/v" + version + "/" + name
}

// Only used for a validated public release asset, never for the version feed,
// OAuth or authenticated GitHub API calls. A storage redirect carries a signed query.
func AssetRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) > 3 || u.Scheme != "https" || u.User != nil || u.Fragment != "" ||
		(u.Host != "release-assets.githubusercontent.com" && u.Host != "objects.githubusercontent.com") {
		return http.ErrUseLastResponse
	}
	req.Header.Del("Referer")
	req.Header.Del("Authorization")
	req.Header.Del("Cookie")
	return nil
}
