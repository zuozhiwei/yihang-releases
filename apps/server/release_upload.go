package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxPackageSize = 1 << 30
	maxUploadBody  = maxPackageSize + 64<<10
)

var (
	packageVersion  = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*)?(?:\+[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*)?$`)
	packageName     = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}（）() ._+-]*$`)
	packageTooLarge = failure{413, "PAYLOAD_TOO_LARGE", "每个安装包不能超过 1 GiB。"}
)

func (a *app) uploadRelease(w http.ResponseWriter, r *http.Request, actor user) error {
	if r.ContentLength > maxUploadBody {
		return packageTooLarge
	}
	id, err := identifier()
	if err != nil {
		return err
	}
	item := desktopRelease{ID: id, LocalCopy: true}
	if err := os.MkdirAll(a.releaseDir, 0700); err != nil {
		return err
	}
	// Only an authenticated admin gets the longer timeout. Stream to a
	// private file first, without holding the DB connection during transfer.
	controller := http.NewResponseController(w)
	deadline := time.Now().Add(2 * time.Hour)
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline.Add(time.Minute))
	path := a.releasePath(item)
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	stored := false
	defer func() {
		if !stored {
			file.Close()
			os.Remove(path)
		}
	}()
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBody)
	if err := item.readUpload(r, file); err != nil {
		var max *http.MaxBytesError
		if errors.As(err, &max) {
			return packageTooLarge
		}
		return err
	}
	if item.Signature == "" || !item.signatureValid(a.releaseKey) {
		return bad("请同时上传有效的更新签名，确认平台、版本号、安装包与 .sig 文件完全匹配。")
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	ctx := r.Context()
	err = mutation(ctx, a.db, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `INSERT INTO desktop_releases(id,platform,version,filename,size,sha256,notes,signature)
			VALUES (?,?,?,?,?,?,?,?) RETURNING created_at`, item.ID, item.Platform, item.Version, item.Filename, item.Size, item.SHA256, item.Notes, item.Signature).Scan(&item.CreatedAt)
		if unique(err) {
			return conflict("该平台已存在相同版本，请更换版本号或删除未发布的旧包。")
		}
		if err != nil {
			return err
		}
		return audited(ctx, tx, actor, "release.upload", item.ID, item.auditDetail())
	})
	if err != nil {
		return err
	}
	stored = true
	return respond(w, http.StatusCreated, item)
}

func (item *desktopRelease) readUpload(r *http.Request, file *os.File) error {
	reader, err := r.MultipartReader()
	if err != nil {
		return bad("请使用 multipart/form-data 上传安装包。")
	}
	fields := map[string]*string{"platform": &item.Platform, "version": &item.Version, "notes": &item.Notes, "signature": &item.Signature}
	seen := make(map[string]bool)
	for {
		part, err := reader.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			var max *http.MaxBytesError
			if errors.As(err, &max) {
				return packageTooLarge
			}
			return bad("上传数据不完整，请重新选择安装包。")
		}
		name := part.FormName()
		if seen[name] {
			return bad("上传字段不能重复。")
		}
		seen[name] = true
		if name == "file" {
			// FileName() strips directories. Inspect the original header to reject paths.
			_, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
			item.Filename = params["filename"]
			if err != nil || len(item.Filename) > 240 || !packageName.MatchString(item.Filename) || strings.Contains(item.Filename, "..") {
				return bad("安装包文件名无效，请去掉路径和特殊符号。")
			}
			digest := sha256.New()
			item.Size, err = io.Copy(io.MultiWriter(file, digest), io.LimitReader(part, maxPackageSize+1))
			if err != nil {
				if errors.Is(err, io.ErrUnexpectedEOF) {
					return bad("安装包上传中断，请重试。")
				}
				return err
			}
			if item.Size > maxPackageSize {
				return packageTooLarge
			}
			item.SHA256 = hex.EncodeToString(digest.Sum(nil))
			continue
		}
		field := fields[name]
		if field == nil || part.FileName() != "" {
			return bad("上传字段不正确。")
		}
		value, err := io.ReadAll(io.LimitReader(part, 8193))
		if err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return bad("上传字段不完整。")
			}
			return err
		}
		if len(value) > 8192 || !utf8.Valid(value) || bytes.ContainsRune(value, 0) {
			return bad("上传字段过长或格式有误。")
		}
		*field = strings.TrimSpace(string(value))
	}
	if !seen["file"] || item.Size == 0 {
		return bad("请选择非空的安装包。")
	}
	item.Version = strings.TrimPrefix(item.Version, "v")
	if len(item.Version) > 64 || !packageVersion.MatchString(item.Version) {
		return bad("请输入版本号，例如 0.2.0 或 0.2.0-beta.1。")
	}
	if utf8.RuneCountInString(item.Notes) > 2000 {
		return bad("更新说明不能超过 2000 字。")
	}
	return item.checkPackage(file)
}

func (item desktopRelease) checkPackage(file *os.File) error {
	name := strings.ToLower(item.Filename)
	switch item.Platform {
	case "windows-x64", "windows-x64-portable":
		portable := item.Platform == "windows-x64-portable"
		if !strings.HasSuffix(name, ".exe") || (!portable && strings.Contains(name, "portable")) || !windowsPackage(file, item.Size, portable) {
			return bad("请核对 Windows x64 程序和所选的安装版或便携版。")
		}
	case "macos-arm64", "macos-x64":
		intel := strings.Contains(name, "x64") || strings.Contains(name, "x86_64") || strings.Contains(name, "amd64") || strings.Contains(name, "intel")
		arm := strings.Contains(name, "arm64") || strings.Contains(name, "aarch64")
		if (item.Platform == "macos-arm64" && intel) || (item.Platform == "macos-x64" && arm) {
			return bad("安装包文件名与所选 Mac 芯片类型不符。")
		}
		// Check the UDIF trailer and data fork bounds. The CPU architecture
		// of the enclosed .app is checked by the packaging process.
		var trailer [512]byte
		if _, err := file.ReadAt(trailer[:], item.Size-512); err != nil || !strings.HasSuffix(name, ".dmg") ||
			string(trailer[:4]) != "koly" || binary.BigEndian.Uint32(trailer[8:]) != 512 ||
			binary.BigEndian.Uint64(trailer[32:]) == 0 || binary.BigEndian.Uint64(trailer[32:]) > uint64(item.Size-512) {
			return bad("请上传有效的 macOS DMG 镜像。")
		}
	default:
		return bad("请选择支持的桌面平台。")
	}
	return nil
}

// Read a bounded set of headers, never execute an uploaded program. The NSIS
// installer for our x64 client uses a 32-bit bootstrapper, unlike the portable EXE.
func windowsPackage(file *os.File, size int64, portable bool) bool {
	le := binary.LittleEndian
	var dos [64]byte
	if _, err := file.ReadAt(dos[:], 0); err != nil || string(dos[:2]) != "MZ" {
		return false
	}
	offset := int64(le.Uint32(dos[60:]))
	var pe [96]byte
	if _, err := file.ReadAt(pe[:], offset); err != nil || string(pe[:4]) != "PE\x00\x00" ||
		le.Uint16(pe[24+68:]) != 2 || le.Uint16(pe[22:])&0x2000 != 0 {
		return false
	}
	machine, magic := le.Uint16(pe[4:]), le.Uint16(pe[24:])
	sections, optional := int(le.Uint16(pe[6:])), int(le.Uint16(pe[20:]))
	if sections == 0 || sections > 96 || optional < 72 {
		return false
	}
	offset += 24 + int64(optional)
	table := make([]byte, sections*40)
	if _, err := file.ReadAt(table, offset); err != nil {
		return false
	}
	var end int64
	for i := 0; i < len(table); i += 40 {
		end = max(end, int64(le.Uint32(table[i+16:]))+int64(le.Uint32(table[i+20:])))
	}
	if end > size || end <= offset+int64(len(table)) {
		return false
	}
	if machine == 0x8664 && magic == 0x20b {
		return true
	}
	if portable || machine != 0x14c || magic != 0x10b || end > 4<<20 {
		return false
	}
	var nsis [28]byte
	if _, err := file.ReadAt(nsis[:], end); err != nil || le.Uint32(nsis[4:]) != 0xdeadbeef ||
		string(nsis[8:20]) != "NullsoftInst" || int64(le.Uint32(nsis[24:])) > size-end {
		return false
	}
	stub := make([]byte, end)
	_, err := file.ReadAt(stub, 0)
	return err == nil && bytes.Contains(stub, []byte("x\x006\x004\x00"))
}
