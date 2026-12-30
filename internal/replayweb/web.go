// Package replayweb checks an immutable web root inside the isolated checker.
// Framework source is compiled in a different, offline build container. Neither
// project scripts nor student servers run in the checker.
package replayweb

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"allstack/internal/acceptance"
)

// Validate uses the submitted index.html, or the builder's clean output for
// the Vue exercise. The caller cannot supply a URL, local development server,
// or arbitrary browser flags. The same published browser steps run locally.
func Validate(ctx context.Context, taskID, sourceDir string, rules json.RawMessage, cfg acceptance.Config) ([]acceptance.Result, error) {
	var spec struct {
		Cases []struct{ Type string } `json:"cases"`
	}
	if json.Unmarshal(rules, &spec) != nil || len(spec.Cases) == 0 {
		return nil, errors.New("缺少网页交互验收规则")
	}
	for _, c := range spec.Cases {
		if c.Type != "browser" {
			return nil, errors.New("网页复验仅支持浏览器用例")
		}
	}
	info, err := os.Lstat(filepath.Join(sourceDir, "index.html"))
	if !filepath.IsAbs(sourceDir) || err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, errors.New("请在作品目录提供可运行的 index.html，Vue 项目需能从源码构建页面")
	}
	cfg.ReplayBooks = taskID == "vue-catalog"
	return acceptance.Validate(ctx, rules, acceptance.Input{ProjectDir: sourceDir}, cfg), nil
}
