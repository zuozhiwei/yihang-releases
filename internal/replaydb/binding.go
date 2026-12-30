package replaydb

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
)

const StudentMySQL = "student_mysql"

// Match on the effective driver in the rule. A databaseDriver left behind
// when editing a different kind of task cannot select the MySQL path.
func StudentMode(raw json.RawMessage) string {
	var rules struct {
		Cases []struct{ Type, Driver string }
	}
	if json.Unmarshal(raw, &rules) == nil {
		for _, c := range rules.Cases {
			if c.Type == "database" && c.Driver == "mysql" {
				return StudentMySQL
			}
		}
	}
	return ""
}

// Version the evidence to avoid accepting an old local pass that only ran
// the reference query. This is a compatibility marker, not an attestation.
func StudentDigest(digest string) string {
	sum := sha256.Sum256([]byte("student-mysql-readonly-v1\x00" + digest))
	return hex.EncodeToString(sum[:])
}

func StudentScripts(raw json.RawMessage) map[string]int64 {
	if i, err := loanCase(raw); err == nil && i >= 0 {
		return map[string]int64{"schema.sql": 1 << 20, "seed.sql": 1 << 20, "queries.sql": 16 << 10}
	}
	return nil
}

// StudentProbe returns just the additional, student-written SELECT. All
// published cases are executed separately, including the foreign-key check.
func StudentProbe(raw json.RawMessage, dir string) (json.RawMessage, error) {
	names := StudentScripts(raw)
	if len(names) == 0 {
		return nil, nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("无法读取练习目录。")
	}
	defer root.Close()
	files := map[string][]byte{}
	for name, limit := range names {
		data, err := readFile(root, name, limit)
		if name == "seed.sql" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, errors.New("请核对 " + name + " 是否已保存为可读取的普通文件，并检查大小限制。")
		}
		files[name] = data
	}
	if err := CheckStudentFiles(raw, files); err != nil {
		return nil, err
	}
	rules, err := StudentRules(raw, files["queries.sql"])
	if err != nil {
		return nil, err
	}
	var items struct{ Cases []json.RawMessage }
	if i, err := loanCase(rules); err == nil && i >= 0 && json.Unmarshal(rules, &items) == nil && i < len(items.Cases) {
		return json.Marshal(map[string]any{"cases": []json.RawMessage{items.Cases[i]}})
	}
	return nil, errors.New("未找到借阅汇总查询用例。")
}
