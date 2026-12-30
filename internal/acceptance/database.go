package acceptance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

const (
	maxRows     = 500
	maxRowBytes = 512 << 10
	maxColumns  = 100
)

var (
	selectQuery = regexp.MustCompile(`(?i)^SELECT\s+`)
	unsafeSQL   = regexp.MustCompile(`(?i)[;#]|/\*|--|\b(INTO|LOAD_EXTENSION|LOAD_FILE|SLEEP|BENCHMARK|GET_LOCK|RELEASE_LOCK)\b`)
)

func checkDatabase(ctx context.Context, current rule, input Input) Result {
	var statement string
	if json.Unmarshal(current.Query, &statement) != nil {
		return result(current.ID, RunnerError, "数据库验收规则需要提供 SQL 查询")
	}
	statement = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(statement), ";"))
	if len(statement) > 4096 || !selectQuery.MatchString(statement) || unsafeSQL.MatchString(statement) {
		return result(current.ID, RunnerError, "数据库验收只接受单条只读 SELECT 查询")
	}
	driver, dsn, err := databaseConnection(current.Driver, input)
	if err != nil {
		return result(current.ID, EnvironmentNotReady, err.Error())
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return result(current.ID, EnvironmentNotReady, "无法打开练习数据库")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		return result(current.ID, EnvironmentNotReady, "无法连接练习数据库，请检查文件、服务和登录信息")
	}
	options := &sql.TxOptions{ReadOnly: true}
	tx, err := db.BeginTx(ctx, options)
	if err != nil {
		return result(current.ID, EnvironmentNotReady, "无法开启练习库的只读事务")
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, statement)
	if err != nil {
		return result(current.ID, AssertionFailed, "只读查询执行失败，请核对练习库中的表和字段")
	}
	defer rows.Close()
	values, err := readRows(rows)
	if err != nil {
		return result(current.ID, AssertionFailed, "无法读取查询结果，或结果超出行数、列数或大小限制")
	}
	return assertJSON(current.ID, current.Assert, values, nil)
}

func databaseConnection(driver string, input Input) (string, string, error) {
	switch driver {
	case "", "sqlite":
		if input.DatabasePath == "" {
			return "", "", errors.New("请先选择练习 SQLite 数据库文件")
		}
		path, err := filepath.Abs(input.DatabasePath)
		if err != nil {
			return "", "", errors.New("无法解析练习数据库路径")
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return "", "", errors.New("未找到练习 SQLite 数据库文件")
		}
		uriPath := filepath.ToSlash(path)
		// url.URL expects the path portion of a file URL to start with a slash.
		if !strings.HasPrefix(uriPath, "/") {
			uriPath = "/" + uriPath
		}
		dsn := (&url.URL{Scheme: "file", Path: uriPath, RawQuery: "mode=ro"}).String()
		return "sqlite", dsn, nil
	case "mysql":
		if input.DatabaseDSN == "" || len(input.DatabaseDSN) > 4096 {
			return "", "", errors.New("请填写专用 MySQL 练习库的连接信息")
		}
		config, err := mysql.ParseDSN(input.DatabaseDSN)
		if err != nil || config.DBName == "" || config.User == "" || config.Net != "tcp" {
			return "", "", errors.New("MySQL 连接应明确指定学生账号和本机练习库")
		}
		host, _, err := net.SplitHostPort(config.Addr)
		if err != nil || (!strings.EqualFold(host, "localhost") && !net.ParseIP(host).IsLoopback()) {
			return "", "", errors.New("MySQL 验收只连接本机专用练习库")
		}
		// Rebuild configuration so DSN session expressions or client file
		// transfer options cannot expand the capabilities of the evaluator.
		safe := mysql.NewConfig()
		safe.User, safe.Passwd = config.User, config.Passwd
		safe.Net, safe.Addr, safe.DBName = config.Net, config.Addr, config.DBName
		safe.Timeout = 3 * time.Second
		safe.ReadTimeout = 5 * time.Second
		safe.WriteTimeout = 5 * time.Second
		return "mysql", safe.FormatDSN(), nil
	default:
		return "", "", errors.New("数据库验收只支持 SQLite 与 MySQL")
	}
}

func readRows(rows *sql.Rows) ([]any, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if len(columns) > maxColumns {
		return nil, errors.New("查询返回的列数过多")
	}
	values := make([]any, 0)
	cells := make([]any, len(columns))
	destinations := make([]any, len(columns))
	for index := range destinations {
		destinations[index] = &cells[index]
	}
	totalBytes := 0
	for rows.Next() {
		if len(values) >= maxRows {
			return nil, errors.New("查询结果行数过多")
		}
		if err := rows.Scan(destinations...); err != nil {
			return nil, err
		}
		object := make(map[string]any, len(columns))
		for index, name := range columns {
			switch value := cells[index].(type) {
			case []byte:
				totalBytes += len(value)
				object[name] = string(value)
			case string:
				totalBytes += len(value)
				object[name] = value
			case int64:
				object[name] = json.Number(strconv.FormatInt(value, 10))
			case uint64:
				object[name] = json.Number(strconv.FormatUint(value, 10))
			case float64:
				object[name] = json.Number(strconv.FormatFloat(value, 'f', -1, 64))
			default:
				object[name] = value
			}
		}
		if totalBytes > maxRowBytes {
			return nil, errors.New("查询结果过大")
		}
		values = append(values, object)
	}
	return values, rows.Err()
}
