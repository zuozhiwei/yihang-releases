package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type serverSettings struct {
	Current string `json:"current"`
	Next    string `json:"next"`
	Default string `json:"default"`
	Locked  bool   `json:"locked"`
	Offline bool   `json:"offline"`
}

func serverURL(address string) (*url.URL, error) {
	address = strings.TrimSpace(address)
	u, err := url.Parse(address)
	if err != nil || len(address) > 2048 || u.Hostname() == "" || u.User != nil ||
		strings.ContainsAny(address, "?#%\\ \t\r\n") || strings.HasSuffix(u.Host, ":") ||
		(u.Scheme != "https" && !(u.Scheme == "http" && loopback(strings.ToLower(u.Hostname())))) {
		return nil, errors.New("请填写 HTTPS 服务器地址。仅本机调试支持 HTTP，不含用户名、参数或片段")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, errors.New("服务器端口必须在 1 到 65535 之间")
		}
	}
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	if strings.Contains(u.String(), "%") || strings.Contains(u.Path, "//") {
		return nil, errors.New("请填写不含转义字符的服务器地址，中文域名请使用 ASCII 格式")
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." {
			return nil, errors.New("服务器路径不正确")
		}
	}
	return u, nil
}

// The original server keeps the existing database and keyring key. Subsequent
// servers receive independent databases, even when their course versions match.
func serverDirectory(root, address string) (string, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	marker := filepath.Join(root, "primary-server")
	f, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err == nil {
		_, writeErr := f.WriteString(address)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			_ = os.Remove(marker)
			return "", err
		}
		return root, nil
	}
	if !errors.Is(err, os.ErrExist) {
		return "", err
	}
	primary, err := os.ReadFile(marker)
	if err != nil {
		return "", err
	}
	if string(primary) == address {
		return root, nil
	}
	dir := filepath.Join(root, "servers", fmt.Sprintf("%x", sha256.Sum256([]byte(address))))
	return dir, os.MkdirAll(dir, 0700)
}

func configuredDesktop(ctx context.Context, root, fallback, override, runnerDir string) (*Desktop, error) {
	// Lock the origin before selecting a database or recovering a session.
	// Both installed and portable builds come through this entry point.
	if officialBuild {
		fallback, override = defaultServer, defaultServer
	}
	address := override
	if address == "" {
		path := filepath.Join(root, "selected-server")
		data, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		address = fallback
		if err == nil {
			address = string(data)
		}
	}
	d, err := newDesktop(ctx, root, address, runnerDir)
	if err != nil {
		return nil, err
	}
	d.servers.Default = fallback
	d.servers.Locked = override != ""
	return d, nil
}

// Switching is intentionally deferred until restart. No active account, local
// check, submission, or in-flight request can switch destination mid-session.
func (d *Desktop) configureServer(address string, change bool) (serverSettings, error) {
	d.serverMu.Lock()
	defer d.serverMu.Unlock()
	d.servers.Offline = d.offlineMode.Load()
	if !change {
		return d.servers, nil
	}
	if d.servers.Locked {
		return serverSettings{}, errors.New("当前学习器使用固定的课程服务器")
	}
	target := filepath.Join(d.root, "selected-server")
	if address == "" {
		if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return serverSettings{}, err
		}
		d.servers.Next = d.servers.Default
		return d.servers, nil
	}
	u, err := serverURL(address)
	if err != nil {
		return serverSettings{}, err
	}
	f, err := os.CreateTemp(d.root, ".selected-server-*")
	if err != nil {
		return serverSettings{}, err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.WriteString(u.String())
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return serverSettings{}, err
	}
	if err := os.Rename(f.Name(), target); err != nil {
		return serverSettings{}, err
	}
	d.servers.Next = u.String()
	return d.servers, nil
}
