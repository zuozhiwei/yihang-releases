package acceptance

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"allstack/internal/worktree"
	"golang.org/x/net/html"
)

const (
	maxNginxAssets     = 32
	maxNginxAssetBytes = 8 << 20
)

func singleHeader(resp *http.Response, key, want string) bool {
	values := resp.Header.Values(key)
	return len(values) == 1 && values[0] == want
}

// Compare served bytes to the submitted build. A 200 from try_files falling
// back to index.html must not hide a missing script or stylesheet.
func nginxHome(ctx context.Context, id, dir string, client *http.Client, resp *http.Response) Result {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return result(id, EnvironmentNotReady, "请选择包含 nginx.conf 和 dist 文件夹的作品目录")
	}
	defer root.Close()
	page, err := siteFile(root, "dist/index.html", maxHTTPBytes)
	if err != nil {
		return result(id, AssertionFailed, "请提交完整的 dist 文件夹，确保 dist/index.html 非空且不超过 1 MiB")
	}
	if !sameSiteFile(resp, page, "text/html") {
		return result(id, AssertionFailed, "首页应直接返回 HTML，内容须与 dist/index.html 完全一致。请核对 root 和练习机上的文件版本")
	}
	assets, err := entryAssets(page, resp.Request.URL)
	if err != nil {
		return result(id, AssertionFailed, err.Error())
	}
	for _, asset := range assets {
		if err := asset.check(ctx, root, client); err != nil {
			return result(id, AssertionFailed, err.Error())
		}
	}
	return result(id, Passed, "首页和引用的本站脚本、样式与 dist 中的文件一致")
}

func siteFile(root *os.Root, name string, limit int64) ([]byte, error) {
	f, err := openProjectFile(root, filepath.FromSlash(name))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil || !stat.Mode().IsRegular() || stat.Size() < 1 || stat.Size() > limit {
		return nil, errors.New("文件无效或超出大小限制")
	}
	data, err := io.ReadAll(io.LimitReader(f, stat.Size()+1))
	if err != nil || int64(len(data)) != stat.Size() {
		return nil, errors.New("文件已发生变化")
	}
	return data, nil
}

func sameSiteFile(resp *http.Response, file []byte, want string) bool {
	typ, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || resp.StatusCode != http.StatusOK || (typ != want && !(want == "text/javascript" && typ == "application/javascript")) {
		return false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, int64(len(file))+1))
	return err == nil && bytes.Equal(data, file)
}

type siteAsset struct {
	target    *url.URL
	mediaType string
}

func (asset siteAsset) check(ctx context.Context, root *os.Root, client *http.Client) error {
	name := "dist" + asset.target.Path
	data, err := siteFile(root, name, maxNginxAssetBytes)
	if err != nil {
		return errors.New("缺少 " + name + "，或文件为空、超过 8 MiB。请复制完整构建结果")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.target.String(), nil)
	if err != nil {
		return errors.New("无法读取首页引用的资源地址，请检查路径")
	}
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("无法从站点加载 " + name)
	}
	defer resp.Body.Close()
	if !sameSiteFile(resp, data, asset.mediaType) {
		return errors.New("站点上的资源与 " + name + " 不一致，请核对文件版本、Content-Type 和静态资源路径")
	}
	return nil
}

// Inspect only direct, same-origin script and stylesheet references. No
// JavaScript is run, external links are not requested, and a linked URL
// cannot initiate a request until the corresponding local file is verified.
func entryAssets(page []byte, base *url.URL) ([]siteAsset, error) {
	doc, err := html.Parse(bytes.NewReader(page))
	if err != nil {
		return nil, errors.New("首页不是有效的 HTML")
	}
	var assets []siteAsset
	content := false
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		var attr, mediaType string
		switch n.Data {
		case "script":
			attr, mediaType = "src", "text/javascript"
		case "link":
			rel, _ := htmlAttr(n, "rel")
			if !strings.EqualFold(strings.TrimSpace(rel), "stylesheet") {
				continue
			}
			attr, mediaType = "href", "text/css"
		case "h1", "h2", "p", "main", "div", "section", "article", "strong", "span":
			for t := n.FirstChild; t != nil; t = t.NextSibling {
				if t.Type == html.TextNode && strings.TrimSpace(t.Data) != "" {
					content = true
				}
			}
			continue
		default:
			continue
		}
		raw, ok := htmlAttr(n, attr)
		if !ok {
			continue
		}
		target, err := base.Parse(strings.TrimSpace(raw))
		if err != nil {
			return nil, errors.New("请检查首页中脚本或样式的地址")
		}
		if !sameOrigin(base, target) {
			continue
		}
		name := strings.TrimPrefix(target.Path, "/")
		if target.User != nil || !worktree.SafePath(name) || (mediaType == "text/css" && !strings.HasSuffix(name, ".css")) ||
			(mediaType == "text/javascript" && !strings.HasSuffix(name, ".js") && !strings.HasSuffix(name, ".mjs")) {
			return nil, errors.New("请使用 dist 内的 .js、.mjs 或 .css 文件，检查首页中的资源路径")
		}
		if len(assets) >= maxNginxAssets {
			return nil, errors.New("首页直接引用的本站脚本和样式合计不能超过 32 个")
		}
		assets = append(assets, siteAsset{target, mediaType})
		if mediaType == "text/javascript" {
			content = true
		}
	}
	if !content {
		return nil, errors.New("首页缺少网页正文或本站的脚本入口。请用构建好的网页替换空白页")
	}
	return assets, nil
}
