package zipcheck

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"strings"
	"unicode/utf8"
)

const (
	MaxArchive  = 1 << 20
	maxExpanded = 64 << 10
)

// Read compares exact member names, including case and separators. No archive
// path is ever passed to the filesystem. Finder's sidecars count against both
// size limits, must have valid checksums, and cannot satisfy the exercise.
func Read(data []byte, spec Fields) ([]byte, error) {
	if len(data) > MaxArchive {
		return nil, errors.New("压缩包超过 1 MiB")
	}
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(r.File) == 0 {
		return nil, errors.New("无法打开有效的 ZIP 压缩包。请用压缩功能重新生成，不要只改扩展名")
	}
	// Only the exercise, .DS_Store, __MACOSX/ and one AppleDouble sidecar.
	if len(r.File) > 4 {
		return nil, fmt.Errorf("包含了多余文件。请单独选中 %s 压缩", spec.Entry)
	}
	seen := map[string]bool{}
	remaining := uint64(maxExpanded)
	var content []byte
	for _, f := range r.File {
		if seen[f.Name] {
			return nil, errors.New("压缩包里有重名文件，请重新压缩")
		}
		seen[f.Name] = true
		if f.Flags&0x41 != 0 {
			return nil, errors.New("请使用不带密码的 ZIP 压缩包")
		}
		if f.Method != zip.Store && f.Method != zip.Deflate {
			return nil, errors.New("请使用普通 ZIP 压缩方式（Store 或 Deflate）")
		}
		if f.UncompressedSize64 > remaining || f.CompressedSize64 > uint64(len(data)) {
			return nil, errors.New("压缩包损坏或解压后超过 64 KiB，请只压缩练习文本")
		}
		switch f.Name {
		case "__MACOSX/":
			if f.Mode().Type() != fs.ModeDir || f.UncompressedSize64 != 0 {
				return nil, errors.New("压缩包中的系统目录无效")
			}
		case spec.Entry, ".DS_Store", "__MACOSX/._" + spec.Entry:
			if !f.Mode().IsRegular() {
				return nil, errors.New("压缩包内只允许普通文件，不能使用符号链接或特殊文件")
			}
		default:
			if strings.ContainsAny(f.Name, "/\\:") {
				return nil, fmt.Errorf("目录结构不对。请直接压缩 %s，打开 ZIP 就要能看到它，不要多套一层文件夹", spec.Entry)
			}
			return nil, fmt.Errorf("文件名不对或有多余文件。请只压缩 %s，注意大小写和扩展名", spec.Entry)
		}
		body, err := readMember(f, remaining)
		if err != nil {
			return nil, errors.New("解压失败或文件校验出错，请从原文件重新压缩")
		}
		remaining -= uint64(len(body))
		if f.Name == spec.Entry {
			content = body
		}
	}
	if !seen[spec.Entry] {
		return nil, fmt.Errorf("压缩包里缺少 %s", spec.Entry)
	}
	if !utf8.Valid(content) {
		return nil, fmt.Errorf("包里的 %s 要用 UTF-8 编码，请修改原文件并重新压缩", spec.Entry)
	}
	// Compare the whole text, allowing just a BOM and one editor-created
	// final newline. Return the original bytes for strict restoration checks.
	line := bytes.TrimPrefix(content, []byte("\ufeff"))
	if bytes.HasSuffix(line, []byte("\r\n")) {
		line = line[:len(line)-2]
	} else {
		line = bytes.TrimSuffix(line, []byte("\n"))
	}
	if string(line) != spec.Text {
		return nil, fmt.Errorf("包里的 %s 正文不符合要求，请核对整行文字、首尾空格和多余的行，再重新压缩", spec.Entry)
	}
	return content, nil
}

func readMember(f *zip.File, remaining uint64) ([]byte, error) {
	reader, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	b, err := io.ReadAll(io.LimitReader(reader, int64(remaining)+1))
	if err != nil {
		return nil, err
	}
	if uint64(len(b)) != f.UncompressedSize64 || crc32.ChecksumIEEE(b) != f.CRC32 {
		return nil, zip.ErrChecksum
	}
	return b, nil
}
