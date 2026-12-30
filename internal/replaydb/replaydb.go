// Package replaydb rebuilds SQLite exercises inside a disposable checker.
// MySQL submissions are inspected as text. Only the desktop learning app
// submits read-only queries to an existing student practice database.
package replaydb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"allstack/internal/acceptance"
)

type check struct {
	ID      string          `json:"caseId"`
	Type    string          `json:"type"`
	Driver  string          `json:"driver"`
	Query   string          `json:"query"`
	Assert  json.RawMessage `json:"assert"`
	Timeout int             `json:"timeoutMs,omitempty"`
}

func failure(id string, status acceptance.Status, message string) []acceptance.Result {
	return []acceptance.Result{{CaseID: id, Status: status, Message: message}}
}

// Validate only accepts SQLite cases and must run in the isolated checker.
func Validate(ctx context.Context, rawRules json.RawMessage, directory string) []acceptance.Result {
	var rules struct {
		Cases []check `json:"cases"`
	}
	if len(rawRules) > 256<<10 || json.Unmarshal(rawRules, &rules) != nil || len(rules.Cases) == 0 || len(rules.Cases) > 40 {
		return failure("rules", acceptance.RunnerError, "无效的数据库复验规则")
	}
	id := rules.Cases[0].ID
	for _, c := range rules.Cases {
		if c.Type != "database" || (c.Driver != "" && c.Driver != "sqlite") {
			return failure(c.ID, acceptance.RunnerError, "隔离数据库复验仅支持 SQLite。")
		}
	}
	work, err := os.OpenRoot(directory)
	if err != nil {
		return failure(id, acceptance.EnvironmentNotReady, "复验环境无法打开作品目录")
	}
	defer work.Close()
	var scripts []string
	for _, name := range []string{"schema.sql", "seed.sql"} {
		data, err := readFile(work, name, 1<<20)
		if name == "seed.sql" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return failure(id, acceptance.AssertionFailed, "请在作业目录提供可读取的 "+name+"，每个文件最多 1 MiB。")
		}
		commands, err := importSQL(data, "sqlite", name == "seed.sql")
		if err != nil {
			return failure(id, acceptance.AssertionFailed, name+" 导入失败。"+err.Error())
		}
		scripts = append(scripts, commands...)
	}

	temp, err := os.MkdirTemp("", "db-replay-")
	if err != nil {
		return failure(id, acceptance.EnvironmentNotReady, "无法创建临时数据库工作区")
	}
	defer os.RemoveAll(temp)
	input := acceptance.Input{DatabasePath: filepath.Join(temp, "rebuilt.db")}
	if status, msg := initialize(ctx, input.DatabasePath, scripts); status != acceptance.Passed {
		return failure(id, status, msg)
	}

	results := acceptance.Validate(ctx, rawRules, input, acceptance.Config{})
	if failed(results) {
		return results
	}
	// Never let a prefilled database mask invalid or missing SQL. Replay
	// against both sources if the student also delivered the practice DB.
	db, err := readFile(work, "books.db", 20<<20)
	if !errors.Is(err, os.ErrNotExist) {
		if err != nil || !strings.HasPrefix(string(db[:min(len(db), 16)]), "SQLite format 3\x00") {
			return failure(id, acceptance.AssertionFailed, "books.db 必须是完整的 SQLite 练习库。")
		}
		for _, ext := range []string{"-wal", "-shm", "-journal"} {
			if _, err := work.Lstat("books.db" + ext); !errors.Is(err, os.ErrNotExist) {
				return failure(id, acceptance.AssertionFailed, "请关闭练习库，确认写入完成后再提交，避免携带未合并的临时文件。")
			}
		}
		path := filepath.Join(temp, "practice.db")
		if os.WriteFile(path, db, 0600) != nil {
			return failure(id, acceptance.EnvironmentNotReady, "无法准备练习库副本")
		}
		binary := acceptance.Validate(ctx, rawRules, acceptance.Input{DatabasePath: path}, acceptance.Config{})
		for _, b := range binary {
			if b.Status != acceptance.Passed {
				return failure(b.CaseID, acceptance.AssertionFailed, "books.db 未通过与重建库相同的检查，请按提交的 SQL 重新生成练习库。")
			}
		}
	}

	for _, c := range rules.Cases {
		if c.ID != "borrowable" {
			continue
		}
		data, err := readFile(work, "queries.sql", 16<<10)
		if err != nil {
			return failure(c.ID, acceptance.AssertionFailed, "请在作业目录提交 queries.sql（最多 16 KiB）。")
		}
		c.Query, err = exerciseQuery(data)
		if err != nil {
			return failure(c.ID, acceptance.AssertionFailed, err.Error())
		}
		probe, err := json.Marshal(map[string]any{"cases": []check{c}})
		if err != nil {
			return failure(c.ID, acceptance.RunnerError, "无法读取课程查询断言")
		}
		observed := acceptance.Validate(ctx, probe, input, acceptance.Config{})
		if failed(observed) {
			return failure(c.ID, acceptance.AssertionFailed, "queries.sql 查询未达到课程要求，请核对筛选条件、列名、排序和返回结果。")
		}
	}
	return results
}

func failed(results []acceptance.Result) bool {
	for _, r := range results {
		if r.Status != acceptance.Passed {
			return true
		}
	}
	return len(results) == 0
}

func readFile(root *os.Root, name string, limit int64) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("invalid file")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(data)) != info.Size() {
		return nil, errors.New("incomplete file")
	}
	return data, nil
}

func initialize(ctx context.Context, path string, scripts []string) (acceptance.Status, string) {
	db, err := sql.Open("sqlite", path)
	const offline = "无法连接隔离练习库，请稍后重新核验。"
	if err != nil {
		return acceptance.EnvironmentNotReady, offline
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys=ON"); err != nil {
		return acceptance.EnvironmentNotReady, offline
	}
	for i, cmd := range scripts {
		if _, err := db.ExecContext(ctx, cmd); err != nil {
			if ctx.Err() != nil {
				return acceptance.Timeout, "数据库初始化超时。"
			}
			return acceptance.AssertionFailed, fmt.Sprintf("无法从空库重建。请核对 schema.sql、seed.sql 中的第 %d 条语句及依赖顺序。", i+1)
		}
	}
	return acceptance.Passed, ""
}
