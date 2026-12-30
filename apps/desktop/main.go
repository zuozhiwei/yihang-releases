package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

var refreshInstalledBrand func()

var offlinePreview, previewErr = assets.ReadFile("frontend/dist/preview.json")

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func openDesktop(ctx context.Context) (*Desktop, error) {
	if portable != nil {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		return portable.open(ctx, filepath.Dir(exe))
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	runnerDir := "packages/test-runner"
	apiEndpoint := defaultServer
	suffix := ""
	trial := false
	catalogPath := os.Getenv("ALLSTACK_OFFLINE_CATALOG")
	if appPath, err := os.Executable(); err == nil {
		resources := filepath.Join(filepath.Dir(appPath), "..", "Resources")
		if !officialBuild {
			if _, err := os.Stat(filepath.Join(resources, "trial")); err == nil {
				trial = true
				suffix = "-试用版"
			}
			if configured, err := os.ReadFile(filepath.Join(resources, "api-endpoint")); err == nil {
				if location := strings.TrimSpace(string(configured)); location != "" {
					apiEndpoint = location
				}
			}
		}
		if file := filepath.Join(resources, "catalog.db"); catalogPath == "" {
			if _, err := os.Stat(file); err == nil || trial {
				catalogPath = file
			}
		}
		bundled := filepath.Join(resources, "test-runner")
		if info, err := os.Stat(filepath.Join(bundled, "dist", "runner.js")); err == nil && info.Mode().IsRegular() {
			runnerDir = bundled
		}
	}
	d, err := configuredDesktop(ctx, env("ALLSTACK_LOCAL_DIR", learningDir(configDir, suffix)),
		apiEndpoint, os.Getenv("ALLSTACK_API"), env("ALLSTACK_RUNNER", runnerDir))
	if err != nil {
		return nil, err
	}
	if err := d.loadResources(ctx, catalogPath, trial); err != nil {
		d.close()
		return nil, fmt.Errorf("读取离线课程库失败：%w", err)
	}
	return d, nil
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == monitorArg {
		captureCrash(monitorRoot(), os.Stdin)
		return
	}
	if err := run(); err != nil {
		if startupAlert != nil {
			startupAlert(err.Error())
		}
		log.Fatal(err)
	}
}

func run() error {
	if platformUpdateHelper != nil {
		if handled, err := platformUpdateHelper(); handled {
			return err
		}
	}
	web := flag.String("web", "", "本机调试 HTTP 监听地址，例如 127.0.0.1:5173")
	flag.Parse()
	finish := func(error) {}
	if officialBuild && *web == "" {
		finish = startCrashMonitor()
	}
	// Deliberately not deferred. During panic unwinding the runtime still
	// needs its crash pipe after runApp's other defers have completed.
	err := runApp(*web)
	finish(err)
	return err
}

func runApp(web string) error {
	embedded, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		return err
	}
	if _, err := embedded.Open("index.html"); err != nil || previewErr != nil {
		return errors.New("请先运行 npm --prefix apps/desktop/frontend run build")
	}
	d, err := openDesktop(context.Background())
	if err != nil {
		return err
	}
	defer d.close()
	if web != "" {
		host, _, err := net.SplitHostPort(web)
		if err != nil || !loopback(host) {
			return errors.New("开发预览仅可监听本机地址")
		}
		server := http.Server{Addr: web, Handler: localBridge(d, http.FileServer(http.FS(embedded)), true), ReadHeaderTimeout: 5 * time.Second}
		log.Printf("桌面界面调试 http://%s", web)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
	if refreshInstalledBrand != nil {
		refreshInstalledBrand()
	}
	options := application.Options{
		Name: productName, Description: "从第一行代码开始",
		Assets: application.AssetOptions{Handler: application.BundledAssetFileServer(embedded), DisableLogging: true,
			Middleware: func(next http.Handler) http.Handler { return localBridge(d, next, false) }},
		OnShutdown: d.stopAndWait,
	}
	if portable != nil && runtime.GOOS == "windows" {
		options.Windows.WebviewUserDataPath = filepath.Join(d.portableCache, "WebView2")
	}
	app := application.New(options)
	if portable != nil && runtime.GOOS == "windows" {
		if version, _ := app.Env.Info().PlatformInfo["WebView2"].(string); version == "" {
			return errors.New("这台电脑缺少 Microsoft Edge WebView2 运行时。请使用「一行」安装版补齐组件，或安装 WebView2 后重新打开便携版。")
		}
	}
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{Title: productName, Width: 1320, Height: 850, MinWidth: 800, MinHeight: 640, URL: "/"})
	d.choose = func(mode string) (string, error) {
		if mode != "directory" && mode != "file" {
			return "", errors.New("未知文件选择类型")
		}
		return app.Dialog.OpenFile().AttachToWindow(window).SetTitle("选择验收工程或文件").
			CanChooseDirectories(mode == "directory").CanChooseFiles(mode == "file").PromptForSingleSelection()
	}
	d.openURL = app.Browser.OpenURL
	d.updater = newUpdater(app.Quit)
	return app.Run()
}

func localBridge(d *Desktop, next http.Handler, web bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; frame-src https://player.bilibili.com https://www.youtube-nocookie.com https://player.vimeo.com; connect-src 'self'; base-uri 'none'; form-action 'none'; object-src 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path != "/_apprentice" {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method != "POST" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "请求未授权", http.StatusForbidden)
			return
		}
		if web {
			host, _, err := net.SplitHostPort(r.Host)
			if err != nil || !loopback(host) {
				http.Error(w, "仅支持本机访问", http.StatusForbidden)
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || u.Host != r.Host {
					http.Error(w, "请求来源不匹配", http.StatusForbidden)
					return
				}
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		var op operation
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&op); err != nil || decoder.Decode(new(any)) != io.EOF {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"message": "桌面请求格式有误"})
			return
		}
		result, err := d.Request(r.Context(), op)
		if err != nil {
			w.WriteHeader(http.StatusUnprocessableEntity)
			var remote remoteError
			if errors.As(err, &remote) {
				_ = json.NewEncoder(w).Encode(remote)
			} else {
				_ = json.NewEncoder(w).Encode(map[string]string{"message": err.Error()})
			}
			return
		}
		_ = json.NewEncoder(w).Encode(result)
	})
}
