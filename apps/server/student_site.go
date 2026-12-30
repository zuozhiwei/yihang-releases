package main

import (
	"net/http"
	"os"
	"path/filepath"
)

// The two web apps are separate static builds. Serving the admin UI on the
// same host is opt-in. Admin API calls always require an administrator token.
func studentSite(m *http.ServeMux) {
	webBuild(m, "/learn/", env("APP_STUDENT_DIR", "apps/desktop/frontend/student-dist"))
	if admin := os.Getenv("APP_ADMIN_DIR"); admin != "" {
		webBuild(m, "/admin/", admin)
	}
}

func webBuild(m *http.ServeMux, prefix, root string) {
	if info, err := os.Stat(filepath.Join(root, "index.html")); err != nil || !info.Mode().IsRegular() {
		return
	}
	static := http.StripPrefix(prefix, http.FileServer(http.Dir(root)))
	m.HandleFunc("GET "+prefix, func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path != prefix && (filepath.ToSlash(filepath.Dir(path)) != prefix+"assets" || filepath.Ext(path) == "") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; frame-src https://player.bilibili.com https://www.youtube-nocookie.com https://player.vimeo.com; base-uri 'none'; form-action 'none'; object-src 'none'; frame-ancestors 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-cache")
		static.ServeHTTP(w, r)
	})
}
