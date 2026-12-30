package acceptance

import (
	"bytes"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// Parse the source only. Never load linked resources or execute page scripts.
// These checks describe document structure, not layout or keyboard behavior.
func checkHTML(current rule, data []byte) Result {
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return result(current.ID, AssertionFailed, "无法解析 HTML，请检查标签及嵌套深度")
	}
	found := map[string]bool{}
	headings := 0
	var visit func(*html.Node) bool
	visit = func(n *html.Node) bool {
		switch n.Type {
		case html.DoctypeNode:
			found["doctype"] = strings.EqualFold(n.Data, "html")
		case html.TextNode:
			return strings.TrimSpace(n.Data) != ""
		case html.ElementNode:
			switch n.Data {
			case "script", "style", "template", "noscript":
				return false
			}
			if _, hidden := htmlAttr(n, "hidden"); hidden || n.Namespace != "" {
				return false
			}
		}
		hasText := false
		items := 0
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if visit(child) {
				hasText = true
				if child.Type == html.ElementNode && child.Data == "li" {
					items++
				}
			}
		}
		if n.Type != html.ElementNode {
			return hasText
		}
		attr := func(key string) string { v, _ := htmlAttr(n, key); return strings.TrimSpace(v) }
		switch n.Data {
		case "title":
			if n.Parent != nil && n.Parent.Data == "head" && hasText {
				found["title"] = true
			}
		case "h1":
			headings++
			found["heading"] = headings == 1 && hasText
		case "meta":
			if n.Parent != nil && n.Parent.Data == "head" && strings.EqualFold(attr("charset"), "utf-8") {
				found["charset"] = true
			}
		case "p":
			if hasText {
				found["paragraph"] = true
			}
		case "ol", "ul":
			if items >= 2 {
				found["list"] = true
			}
		case "a":
			u, err := url.Parse(attr("href"))
			if hasText && err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil {
				found["httpsLink"] = true
			}
		case "link":
			u, err := url.Parse(attr("href"))
			if err == nil && !u.IsAbs() && u.Host == "" && (u.Path == "style.css" || u.Path == "./style.css") {
				for _, token := range strings.Fields(attr("rel")) {
					if strings.EqualFold(token, "stylesheet") {
						found["stylesheet"] = true
					}
				}
			}
		}
		return hasText
	}
	visit(doc)
	for _, requirement := range current.HTML {
		title, ok := htmlChecks[requirement]
		if !ok {
			return result(current.ID, RunnerError, "未知 HTML 结构要求")
		}
		if !found[requirement] {
			return mismatch(current.ID, current.Path+" 需要"+title, title, "未满足")
		}
	}
	return result(current.ID, Passed, "HTML 结构检查通过")
}

var htmlChecks = map[string]string{
	"doctype":    "声明 <!doctype html>",
	"charset":    "在 head 中声明 <meta charset=\"utf-8\">",
	"title":      "在 head 中写明非空 title",
	"heading":    "恰好一个有文字的 h1",
	"paragraph":  "有文字的 p 段落",
	"list":       "至少有两条非空 li 的 ul 或 ol 列表",
	"httpsLink":  "带说明文字和有效 HTTPS 地址的 a 链接",
	"stylesheet": "使用 link 引入同目录下的 style.css",
}

func htmlAttr(n *html.Node, key string) (string, bool) {
	for _, item := range n.Attr {
		if item.Key == key {
			return item.Val, true
		}
	}
	return "", false
}
