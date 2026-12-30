package acceptance

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"allstack/internal/worktree"
)

const maxTextBytes = 1 << 20

func validProjectPath(path string) bool {
	return path != "." && fs.ValidPath(path) && !strings.ContainsAny(path, "\\:")
}

func checkFile(current rule, projectDir string, files *worktree.Manifest) Result {
	if projectDir == "" {
		return result(current.ID, EnvironmentNotReady, "请先选择本关使用的项目目录")
	}
	root, err := os.OpenRoot(projectDir)
	if err != nil {
		return result(current.ID, EnvironmentNotReady, "无法打开所选项目目录")
	}
	defer root.Close()
	if !validProjectPath(current.Path) {
		return result(current.ID, RunnerError, "规则必须使用项目内的相对路径")
	}
	// Match Git's case-sensitive paths even on case-insensitive macOS/Windows volumes.
	if files != nil {
		_, file := files.File(current.Path)
		if !file && !files.HasDirectory(current.Path) {
			if current.Kind == "directory" {
				return result(current.ID, AssertionFailed, "没找到 "+current.Path+" 文件夹里的练习文件。请核对文件夹名称和位置，再往里面放一份练习资料")
			}
			return result(current.ID, AssertionFailed, "没找到 "+current.Path+"，请检查文件名、大小写和所在目录")
		}
	}
	path := filepath.FromSlash(current.Path)
	info, err := root.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return mismatch(current.ID, "未找到要求的文件或目录", current.Path, nil)
	}
	if err != nil {
		return result(current.ID, AssertionFailed, "目标路径不可读或超出所选项目目录")
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return result(current.ID, AssertionFailed, "目标应为普通文件或目录")
	}
	checked := checkFileStructure(current, info.IsDir(), info.Size())
	if checked.Status != Passed {
		return checked
	}
	if current.NonEmpty && info.IsDir() && !hasProjectFile(root, current.Path) {
		return result(current.ID, AssertionFailed, current.Path+" 文件夹里还没有练习文件，请放入一份练习资料后再试")
	}
	if !needsFileContent(current) {
		return checked
	}
	file, err := openProjectFile(root, path)
	if err != nil {
		return result(current.ID, AssertionFailed, "无法读取项目内文件")
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return result(current.ID, AssertionFailed, "目标不再是普通文件")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxTextBytes+1))
	if err != nil || len(data) > maxTextBytes {
		return result(current.ID, AssertionFailed, "无法读取内容，或文件超出 1 MB")
	}
	return checkFileContent(current, data)
}

// Ignore the same editor files as the submitted tree. A Finder thumbnail
// or nested empty directory will not keep an empty directory in a commit.
func hasProjectFile(root *os.Root, name string) bool {
	found := false
	_ = fs.WalkDir(root.FS(), name, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if worktree.Ignored(entry.Name(), entry.IsDir()) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// Local and GitHub checks must use identical assertions. The caller obtains
// metadata first, so rules about paths or extensions need no file download.
func checkFileStructure(current rule, directory bool, size int64) Result {
	switch current.Kind {
	case "", "file", "linuxReport", "loanReport":
		if directory {
			return mismatch(current.ID, "目标应为普通文件", "文件", "目录")
		}
	case "directory":
		if !directory {
			return mismatch(current.ID, "目标应为目录", "目录", "文件")
		}
	default:
		return result(current.ID, RunnerError, "无法识别要求的文件类型")
	}
	if current.Extension != "" && filepath.Ext(current.Path) != current.Extension {
		return mismatch(current.ID, "文件扩展名不符", current.Extension, filepath.Ext(current.Path))
	}
	if current.NonEmpty && !directory && size == 0 {
		return result(current.ID, AssertionFailed, current.Path+" 是空文件")
	}
	if needsFileContent(current) && (directory || size > maxTextBytes) {
		return result(current.ID, AssertionFailed, "待检查内容应为不超过 1 MB 的普通文件")
	}
	return result(current.ID, Passed, "文件结构检查通过")
}

func needsFileContent(current rule) bool {
	return current.Kind == "loanReport" || current.Kind == "linuxReport" || current.Contains != "" || current.Match != "" || current.FirstLine != "" || len(current.HTML) > 0
}

func checkFileContent(current rule, data []byte) Result {
	if current.FirstLine != "" || len(current.HTML) > 0 {
		if !utf8.Valid(data) {
			return result(current.ID, AssertionFailed, current.Path+" 请使用 UTF-8 编码保存")
		}
		data = bytes.TrimPrefix(data, []byte("\ufeff"))
	}
	if current.FirstLine != "" {
		first, _, _ := bytes.Cut(data, []byte("\n"))
		if !bytes.Equal(bytes.TrimSuffix(first, []byte("\r")), []byte(current.FirstLine)) {
			return mismatch(current.ID, current.Path+" 首行文字不符", safeValue(current.FirstLine), "请核对首行及首尾空格")
		}
	}
	if len(current.HTML) > 0 {
		if outcome := checkHTML(current, data); outcome.Status != Passed {
			return outcome
		}
	}
	if current.Contains != "" && !bytes.Contains(data, []byte(current.Contains)) {
		return mismatch(current.ID, current.Path+" 中缺少 "+current.Contains, safeValue(current.Contains), "未找到匹配文本")
	}
	if current.Match != "" {
		pattern, err := regexp.Compile(current.Match)
		if err != nil {
			return result(current.ID, RunnerError, "验收规则的文本表达式无效")
		}
		if !pattern.Match(data) {
			return mismatch(current.ID, current.Path+" 的内容没有匹配要求，请核对本关的文件示例", safeValue(current.Match), "未找到匹配文本")
		}
	}
	if current.Kind == "linuxReport" || current.Kind == "loanReport" {
		return checkPracticeReport(current, data)
	}
	return result(current.ID, Passed, "文件内容检查通过")
}
