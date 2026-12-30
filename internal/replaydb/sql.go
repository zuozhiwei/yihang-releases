package replaydb

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Tiny exercise SQL dialect. Parse delimiters only between tokens and execute
// the reconstructed statement. In particular, never hand an original script,
// executable comments, CLI commands or a multiple-statement DSN to a driver.
const identifier = "[A-Z_][A-Z_0-9]*"

var (
	sqlToken = regexp.MustCompile("^(?:" +
		"[ \\r\\n\\t]+|--[^\\r\\n]*|" +
		"'(?:[^'\\\\]|'')*'|`[a-zA-Z_][a-zA-Z0-9_]*`|" +
		"[a-zA-Z_][a-zA-Z0-9_]*|[0-9]+(?:\\.[0-9]+)?|" +
		"<=|>=|!=|<>|[-+*%=<>(),.;])")
	createStart  = regexp.MustCompile("^CREATE TABLE (?:IF NOT EXISTS )?" + identifier + " \\(")
	tableOptions = regexp.MustCompile("^(?: ENGINE (?:= )?INNODB)?(?: (?:DEFAULT )?(?:CHARSET|CHARACTER SET) (?:= )?UTF8MB4)?$")
)

type statement struct {
	source string
	tokens []string
}

// MySQL's default SQL mode distinguishes COUNT(expr) from COUNT (expr).
// Preserve function syntax and qualified names without joining identifiers.
func render(tokens []string) string {
	var b strings.Builder
	for i, t := range tokens {
		if i > 0 && t != "(" && t != ")" && t != "," && t != "." && tokens[i-1] != "(" && tokens[i-1] != "." {
			b.WriteByte(' ')
		}
		b.WriteString(t)
	}
	return b.String()
}

func tokenize(data []byte) ([]statement, error) {
	if !utf8.Valid(data) || strings.IndexByte(string(data), 0) >= 0 {
		return nil, errors.New("请使用 UTF-8 纯文本")
	}
	s := strings.TrimPrefix(string(data), "\ufeff")
	var out []statement
	var text, keys []string
	flush := func() {
		if len(keys) > 0 {
			out = append(out, statement{render(text), keys})
			text = nil
			keys = nil
		}
	}
	for s != "" {
		part := sqlToken.FindString(s)
		if part == "" {
			return nil, errors.New("仅支持基础练习 SQL，请使用单引号字符串和 -- 行注释")
		}
		s = s[len(part):]
		if strings.HasPrefix(part, "--") || strings.TrimSpace(part) == "" {
			continue
		}
		if part == ";" {
			flush()
			continue
		}
		if len(out) >= 128 || len(keys) >= 16384 || len(part) > 8192 {
			return nil, errors.New("练习 SQL 超出语句或长度限制")
		}
		key := strings.ToUpper(part)
		switch {
		case part[0] == '\'':
			key = "?"
		case part[0] >= '0' && part[0] <= '9':
			key = "0"
		case part[0] == '`':
			key = key[1 : len(key)-1]
		}
		text = append(text, part)
		keys = append(keys, key)
	}
	flush()
	return out, nil
}

func (st statement) isCreate(driver string) bool {
	if !createStart.MatchString(strings.Join(st.tokens, " ")) {
		return false
	}
	depth := 0
	for i, t := range st.tokens {
		switch t {
		case "SELECT", "AS", "WITH", "ATTACH", "DETACH", "PRAGMA", "INTO", "VIRTUAL", "TRIGGER", "TABLESPACE", "DIRECTORY", "CONNECTION", ".":
			return false
		case "(":
			depth++
			if depth > 16 {
				return false
			}
			if depth == 1 {
				continue
			}
			// Only basic type lengths, column lists and CHECK expressions.
			switch st.tokens[i-1] {
			case "KEY", "UNIQUE", "CHECK", "VARCHAR", "CHAR", "INT", "INTEGER", "BIGINT", "DECIMAL", "NUMERIC", "(", "AND", "OR":
			default:
				if st.tokens[i-2] != "REFERENCES" {
					return false
				}
			}
		case ")":
			depth--
			if depth == 0 {
				if i == len(st.tokens)-1 {
					return true
				}
				return driver == "mysql" && tableOptions.MatchString(" "+strings.Join(st.tokens[i+1:], " "))
			}
		}
	}
	return false
}

const literal = "(?:[-+] )?0|NULL|TRUE|FALSE|[?]"
const tuple = "\\( (?:" + literal + ")(?: , (?:" + literal + "))* \\)"

var insert = regexp.MustCompile("^INSERT INTO " + identifier + " (?:\\( " + identifier + "(?: , " + identifier + ")* \\) )?VALUES " + tuple + "(?: , " + tuple + ")*$")

func importSQL(script []byte, driver string, seed bool) ([]string, error) {
	stmts, err := tokenize(script)
	if err != nil {
		return nil, err
	}
	var commands []string
	created := false
	for i, stmt := range stmts {
		if !seed && stmt.isCreate(driver) {
			created = true
		} else if !insert.MatchString(strings.Join(stmt.tokens, " ")) {
			return nil, fmt.Errorf("第 %d 条语句不符合练习要求。schema.sql 只允许 CREATE TABLE 和 INSERT INTO … VALUES，seed.sql 只允许后者", i+1)
		}
		commands = append(commands, stmt.source)
	}
	if !seed && !created {
		return nil, errors.New("请在 schema.sql 中创建练习表")
	}
	return commands, nil
}

// The two built-in data lessons require a student SELECT in addition to the
// instructor's reference queries. Never replace the reference checks.
func exerciseQuery(data []byte) (string, error) {
	stmts, err := tokenize(data)
	if err != nil {
		return "", err
	}
	bad := errors.New("请在 queries.sql 中只写一条练习 SELECT，将对照查询放入说明文件")
	if len(stmts) != 1 || len(stmts[0].source) > 4096 || stmts[0].tokens[0] != "SELECT" {
		return "", bad
	}
	words := stmts[0].tokens
	from := false
	for i := 1; i < len(words); i++ {
		switch words[i] {
		case "SELECT", "WITH", "INTO", "UNION", "INTERSECT", "EXCEPT", "FOR", "LOCK", "PROCEDURE", "INFORMATION_SCHEMA", "MYSQL", "SYS", "PERFORMANCE_SCHEMA", "SQLITE_SCHEMA", "SQLITE_MASTER":
			return "", bad
		case "FROM":
			from = true
		case "(":
			switch words[i-1] {
			case "COUNT", "SUM", "MIN", "MAX", "AVG", "COALESCE", "IFNULL", "WHERE", "IN", "ON", "AND", "OR", "(", "BY":
			default:
				return "", bad
			}
		}
	}
	if !from {
		return "", bad
	}
	return stmts[0].source, nil
}
