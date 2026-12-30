// Package desktopupdate defines the signed metadata shared by the release
// builder, the server and the native clients. The signing key stays off-server.
package desktopupdate

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/mod/semver"
)

const MaxSize = 1 << 30

// PublicKey is pinned in the client. Never select it from the update feed.
const PublicKey = "cdVgfTMMwsIj7SF9fHnAKArifiWbHHS97Cp8DXQXvUY="

type Artifact struct {
	Platform string `json:"platform"`
	Version  string `json:"version"`
	Size     int64  `json:"size"`
	SHA256   string `json:"sha256"`
}

func (a Artifact) Message() []byte {
	return []byte(fmt.Sprintf("cn.allstack.apprentice/update/v1\n%s\n%s\n%d\n%s\n", a.Platform, a.Version, a.Size, a.SHA256))
}

func (a Artifact) Verify(key, signature string) bool {
	if a.Size < 1 || a.Size > MaxSize || len(a.Version) > 64 || !ValidVersion(a.Version) ||
		(a.Platform != "macos-arm64" && a.Platform != "macos-x64" && a.Platform != "windows-x64" && a.Platform != "windows-x64-portable") ||
		len(a.SHA256) != 64 || strings.Trim(a.SHA256, "0123456789abcdef") != "" {
		return false
	}
	pub, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return false
	}
	sig, err := base64.StdEncoding.Strict().DecodeString(signature)
	return err == nil && len(signature) == 88 && ed25519.Verify(pub, a.Message(), sig)
}
func ValidVersion(version string) bool {
	v := "v" + version
	return semver.IsValid(v) && semver.Canonical(v)+semver.Build(v) == v
}

// ReadArtifact hashes the file on disk, independently of any server metadata.
func ReadArtifact(path, platform, version string) (Artifact, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return Artifact{}, err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > MaxSize {
		return Artifact{}, fmt.Errorf("安装包类型或大小异常")
	}
	f, err := os.Open(path)
	if err != nil {
		return Artifact{}, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, MaxSize+1))
	if err != nil {
		return Artifact{}, err
	}
	if n != info.Size() {
		return Artifact{}, fmt.Errorf("读取时安装包大小发生变化")
	}
	return Artifact{Platform: platform, Version: version, Size: n, SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}
