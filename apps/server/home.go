package main

import (
	"bytes"
	"database/sql"
	"embed"
	"fmt"
	"html/template"
	"net/http"
	"strings"

	"golang.org/x/mod/semver"
)

//go:embed home/index.html home/*.css home/*.js home/*.svg home/*.webp
var homeFiles embed.FS

var homeTemplate = template.Must(template.ParseFS(homeFiles, "home/index.html"))

type homeChannel struct {
	Platform, Name, Format, Requirements, Guide string
	Release                                     desktopRelease
	Size                                        string
}

type homeStage struct {
	Number        int
	Name, Summary string
}

type homeView struct {
	Beta               bool
	Channels           []homeChannel
	Stages             []homeStage
	Courses, Questions int
}

// Render actual download links without client-side API calls. Only explicit
// public assets are served, never templates, uploads or the project directory.
const heroImage = "island.c3c712986baa.webp"

func (a *app) homeRoutes(m *http.ServeMux) {
	static := http.FileServerFS(homeFiles)
	for _, name := range []string{"brand.svg", heroImage, "home.css", "home.js"} {
		m.HandleFunc("GET /home/"+name, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "public, max-age=900")
			if name == heroImage {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				w.Header().Set("Content-Type", "image/webp")
			}
			static.ServeHTTP(w, r)
		})
	}
	m.Handle("GET /home/island.png", http.RedirectHandler("/home/"+heroImage, http.StatusFound))
	route(m, "GET /{$}", a.home)
	// Keep links shared with early testers and the install URL in Beta 1 working.
	m.Handle("GET /beta/{$}", http.RedirectHandler("/#download", http.StatusFound))
}

func (a *app) home(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	data := homeView{Channels: []homeChannel{
		{Platform: "windows-x64", Name: "Windows", Format: "安装版", Requirements: "Windows 10 / 11 · x64", Guide: "双击 EXE，按提示安装。含 WebView2 离线安装程序。"},
		{Platform: "windows-x64-portable", Name: "Windows", Format: "便携版", Requirements: "Windows 10 / 11 · x64", Guide: "放进可写文件夹，双击 EXE 直接使用。需要 WebView2。"},
		{Platform: "macos-arm64", Name: "macOS", Format: "Apple 芯片", Requirements: "macOS 13 及以上 · ARM64", Guide: "打开 DMG，将「一行」拖到「应用程序」，再双击打开。"},
		{Platform: "macos-x64", Name: "macOS", Format: "Intel 芯片", Requirements: "macOS 13 及以上 · x86_64", Guide: "打开 DMG，将「一行」拖到「应用程序」，再双击打开。"},
	}}
	items, err := a.releaseList(ctx, true, "")
	if err != nil {
		return err
	}
	for i, channel := range data.Channels {
		for _, item := range items {
			if item.Platform == channel.Platform {
				data.Channels[i].Release = item
				if strings.HasPrefix(semver.Prerelease("v"+item.Version), "-beta.") {
					data.Beta = true
				}
				data.Channels[i].Size = fmt.Sprintf("%.1f MB", float64(item.Size)/1e6)
			}
		}
	}
	// Expose only the published outline, never drafts or quiz answers.
	data.Stages, err = readRows(ctx, a.db, `SELECT json_extract(payload,'$.title'),COALESCE(json_extract(payload,'$.summary'),'')
		FROM content_records WHERE kind='stages' AND deleted=0 ORDER BY json_extract(payload,'$.order'), id`,
		func(rows *sql.Rows) (homeStage, error) {
			var stage homeStage
			err := rows.Scan(&stage.Name, &stage.Summary)
			return stage, err
		})
	if err != nil {
		return err
	}
	for i := range data.Stages {
		data.Stages[i].Number = i + 1
	}
	err = a.db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE kind='courses'),
		COALESCE(sum(json_array_length(payload,'$.quiz')) FILTER (WHERE kind='tasks'),0)
		FROM content_records WHERE deleted=0 AND kind IN ('courses','tasks')`).Scan(&data.Courses, &data.Questions)
	if err != nil {
		return err
	}
	var page bytes.Buffer
	if err := homeTemplate.Execute(&page, data); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'none'")
	_, err = page.WriteTo(w)
	return err
}
