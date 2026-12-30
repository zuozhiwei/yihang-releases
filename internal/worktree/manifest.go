// Package worktree binds a check to the relative paths and exact bytes of the
// checked project, using Git's blob IDs so the server need not download code.
package worktree

import (
	"bytes"
	"crypto/sha1" // Git object format, not the manifest digest.
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode"
)

const (
	maxFileSize  = 20 << 20
	maxTotalSize = 100 << 20
	maxFiles     = 5000
	maxDepth     = 32
	MaxEntries   = 15000
)

// A blob represents a regular file, independent of executable permissions
// (which are not portable across the student's operating systems).
type Blob struct {
	SHA  string
	Size int64
}

// BuildOutputs contains only paths recreated from source by a specific
// course runtime. Nginx, in particular, needs its submitted static dist files.
func BuildOutputs(taskID string) []string {
	switch taskID {
	case "spring-catalog", "library-practice", "library-rating":
		return []string{"target", "backend/target"}
	case "java-cost":
		return []string{"Main.class"}
	case "library-integration":
		return []string{"backend/target", "frontend/dist"}
	case "vue-catalog":
		return []string{"dist"}
	}
	return nil
}

type Manifest struct {
	ExcludedDirs []string
	files        map[string]Blob
	directories  map[string]bool
	total        int64
}

func (m *Manifest) File(name string) (Blob, bool) {
	b, ok := m.files[name]
	return b, ok
}

func (m *Manifest) HasDirectory(name string) bool { return m.directories[name] }

// Paths lists the checked, non-ignored files in canonical digest order.
func (m *Manifest) Paths() []string { return slices.Sorted(maps.Keys(m.files)) }

// Directories are inferred from ordinary files. Empty directories, editor
// metadata and OS thumbnails cannot satisfy a non-empty-directory rule.
func Ignored(name string, dir bool) bool {
	if name == ".git" {
		return true
	}
	if dir {
		switch name {
		case "node_modules", ".idea", ".vscode", "__pycache__":
			return true
		}
	} else {
		switch name {
		case ".DS_Store", "Thumbs.db", "desktop.ini":
			return true
		}
	}
	return false
}

func SafePath(name string) bool {
	return len(name) <= 1024 && name != "." && fs.ValidPath(name) &&
		strings.Count(name, "/") < maxDepth && !strings.ContainsAny(name, "\\:") &&
		strings.IndexFunc(name, unicode.IsControl) < 0
}

func (m *Manifest) checkSize(size int64) error {
	switch {
	case size < 0 || size > maxFileSize:
		return errors.New("单个文件不能超过 20 MiB，请移出大文件后重新验收")
	case m.total+size > maxTotalSize || len(m.files) >= maxFiles:
		return errors.New("作品超过 100 MiB 或 5000 个文件，请只选择本关的作品目录")
	}
	return nil
}

// Add ingests a regular file from a checked project or Git tree. Both
// sources apply the same exclusions, including descendants of ignored dirs.
func (m *Manifest) Add(name string, b Blob) error {
	if !SafePath(name) {
		return errors.New("作品路径无效或层级过深，请检查文件名及目录层级")
	}
	if Ignored(path.Base(name), false) || slices.Contains(m.ExcludedDirs, name) {
		return nil
	}
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if Ignored(path.Base(dir), true) || slices.Contains(m.ExcludedDirs, dir) {
			return nil
		}
	}
	if len(b.SHA) != 40 {
		return errors.New("缺少 Git 文件版本，请重新检查提交")
	}
	if _, err := hex.DecodeString(b.SHA); err != nil {
		return errors.New("Git 文件版本无效，请重新检查提交")
	}
	if err := m.checkSize(b.Size); err != nil {
		return err
	}
	if m.files == nil {
		m.files = make(map[string]Blob)
		m.directories = make(map[string]bool)
	}
	if _, exists := m.files[name]; exists || m.directories[name] {
		return errors.New("作品含同名的文件或目录，请检查提交")
	}
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if _, exists := m.files[dir]; exists {
			return errors.New("作品路径冲突，请检查提交")
		}
		m.directories[dir] = true
	}
	b.SHA = strings.ToLower(b.SHA)
	m.files[name] = b
	m.total += b.Size
	return nil
}

func (m *Manifest) Digest() (string, error) {
	if len(m.files) == 0 {
		return "", errors.New("作品目录没有可核对的文件，请选择实际作品所在的目录")
	}
	h := sha256.New()
	io.WriteString(h, "allstack-worktree-v1\x00")
	for _, name := range m.Paths() {
		b := m.files[name]
		fmt.Fprintf(h, "%s\x00%d\x00%s\x00", name, b.Size, b.SHA)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func ValidDigest(s string) bool {
	if len(s) != sha256.Size*2 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func blobID(r io.Reader, size int64) (string, error) {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", size)
	n, err := io.Copy(h, io.LimitReader(r, size+1))
	if err != nil || n != size {
		return "", errors.New("读取作品时文件发生变化或无法读取，请保存后重新验收")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func BlobID(data []byte) string {
	id, _ := blobID(bytes.NewReader(data), int64(len(data)))
	return id
}

// DigestFiles computes the same fingerprint for an in-memory project.
func DigestFiles(files map[string][]byte) (string, error) {
	var m Manifest
	for name, data := range files {
		if err := m.Add(name, Blob{BlobID(data), int64(len(data))}); err != nil {
			return "", err
		}
	}
	return m.Digest()
}
