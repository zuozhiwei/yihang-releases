package replaydb

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Only the built-in loan exercise asks for these scripts. Do not impose its
// table names, files or query on a teacher's other database exercises.
func loanCase(raw json.RawMessage) (int, error) {
	var rules struct {
		Cases []struct {
			ID           string `json:"caseId"`
			Type, Driver string
		}
	}
	if err := json.Unmarshal(raw, &rules); err != nil {
		return -1, errors.New("无法读取数据库验收规则")
	}
	for i, c := range rules.Cases {
		if c.Type == "database" && c.Driver == "mysql" && c.ID == "loan-summary" {
			return i, nil
		}
	}
	return -1, nil
}

func studentQuery(data []byte) (string, error) {
	if len(data) == 0 || len(data) > 16<<10 {
		return "", errors.New("请在作业目录提供 queries.sql，文件最多 16 KiB")
	}
	return exerciseQuery(data)
}

// StudentRules produces additional read-only checks for the desktop. Keep the
// original assertions, unrelated cases and rule metadata intact. The caller
// must also run the unmodified teacher checks against the practice database.
func StudentRules(raw json.RawMessage, queries []byte) (json.RawMessage, error) {
	i, err := loanCase(raw)
	if err != nil {
		return nil, err
	}
	if i < 0 {
		return raw, nil
	}
	query, err := studentQuery(queries)
	if err != nil {
		return nil, err
	}

	var doc map[string]json.RawMessage
	var cases []map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil || json.Unmarshal(doc["cases"], &cases) != nil || i >= len(cases) || cases[i] == nil {
		return nil, errors.New("无法读取借阅汇总规则")
	}
	cases[i]["query"], err = json.Marshal(query)
	if err != nil {
		return nil, err
	}
	doc["cases"], err = json.Marshal(cases)
	if err != nil {
		return nil, err
	}
	return json.Marshal(doc)
}

// CheckStudentFiles only inspects bytes. SQL scripts never reach a driver.
// This can detect conflicting committed source, but cannot attest to the
// actual contents of a student's local database.
func CheckStudentFiles(raw json.RawMessage, files map[string][]byte) error {
	i, err := loanCase(raw)
	if err != nil || i < 0 {
		return err
	}
	schema := files["schema.sql"]
	if len(schema) == 0 || len(schema) > 1<<20 {
		return errors.New("请提供 schema.sql，文件最多 1 MiB")
	}
	if err := loanTables(schema); err != nil {
		return fmt.Errorf("schema.sql 检查失败。%w", err)
	}
	if seed, ok := files["seed.sql"]; ok {
		if len(seed) > 1<<20 {
			return errors.New("seed.sql 最多 1 MiB")
		}
		if _, err := importSQL(seed, "mysql", true); err != nil {
			return fmt.Errorf("seed.sql 检查失败。%w", err)
		}
	}
	query, err := studentQuery(files["queries.sql"])
	if err != nil {
		return err
	}
	return checkSummary(query)
}

// Match whole definitions on normalized tokens. Comments disappear and quoted
// strings become placeholders, so neither can stand in for a real foreign key.
var loanFK = regexp.MustCompile(`^(?:CONSTRAINT (?:` + identifier + ` )?)?FOREIGN KEY (?:` + identifier + ` )?` +
	`\( BOOK_ID \) REFERENCES BOOKS \( ID \)` +
	`(?: ON (?:DELETE|UPDATE) (?:RESTRICT|CASCADE|SET NULL|NO ACTION)){0,2}$`)

func loanTables(data []byte) error {
	statements, err := tokenize(data)
	if err != nil {
		return err
	}
	columns := map[string]map[string]bool{}
	linked := false
	for _, st := range statements {
		words := st.tokens
		if insert.MatchString(strings.Join(words, " ")) {
			continue
		}
		if len(words) > 4 && strings.Join(words[:4], " ") == "ALTER TABLE LOANS ADD" && loanFK.MatchString(strings.Join(words[4:], " ")) {
			linked = true
			continue
		}
		if !st.isCreate("mysql") {
			return errors.New("请用 CREATE TABLE 定义图书和借阅表，初始数据仅使用 INSERT INTO … VALUES")
		}
		start := slices.Index(words, "(")
		table := words[start-1]
		if table != "BOOKS" && table != "LOANS" {
			continue
		}
		if columns[table] != nil {
			return errors.New("同一张表只能创建一次")
		}
		columns[table] = map[string]bool{}
		// Split only top-level definitions, not type arguments or index columns.
		begin, depth := start+1, 1
		for j := begin; j < len(words); j++ {
			switch words[j] {
			case "(":
				depth++
			case ")":
				depth--
			}
			endOfColumn := depth == 1 && words[j] == ","
			if depth != 0 && !endOfColumn {
				continue
			}
			if j-begin < 2 {
				return errors.New("请检查字段定义")
			}
			columns[table][words[begin]] = true
			if table == "LOANS" && loanFK.MatchString(strings.Join(words[begin:j], " ")) {
				linked = true
			}
			if depth == 0 {
				break
			}
			begin = j + 1
		}
	}
	if !columns["BOOKS"]["ID"] || !columns["BOOKS"]["TITLE"] || !columns["LOANS"]["ID"] || !columns["LOANS"]["BOOK_ID"] {
		return errors.New("请创建 books(id, title) 和 loans(id, book_id)")
	}
	if !linked {
		return errors.New("请在 loans 建立 book_id 到 books.id 的外键")
	}
	return nil
}

var (
	loanJoin  = regexp.MustCompile(`^SELECT (.+) FROM BOOKS(?: (?:AS )?(` + identifier + `))? LEFT (?:OUTER )?JOIN LOANS(?: (?:AS )?(` + identifier + `))? ON (.+) GROUP BY .+$`)
	loanCount = regexp.MustCompile(`(?:^| )COUNT \( (?:(?:ALL|DISTINCT) )?(?:(` + identifier + `) \. )?(ID|BOOK_ID) \)`)
)

func checkSummary(query string) error {
	stmts, err := tokenize([]byte(query))
	if err != nil || len(stmts) != 1 {
		return errors.New("请检查 queries.sql 中的 SELECT")
	}
	parts := loanJoin.FindStringSubmatch(strings.Join(stmts[0].tokens, " "))
	if parts == nil {
		return errors.New("请在 queries.sql 中从 books 左连接 loans，使用 LEFT JOIN 并按图书分组")
	}
	books, loans := parts[2], parts[3]
	if books == "" {
		books = "BOOKS"
	}
	if loans == "" {
		loans = "LOANS"
	}
	count := loanCount.FindStringSubmatch(parts[1])
	if count == nil || strings.Contains(parts[1], "COUNT ( * )") || (count[1] != loans && !(count[1] == "" && count[2] == "BOOK_ID")) {
		return errors.New("请用 COUNT 统计匹配到的借阅编号或 book_id，避免 COUNT(*) 把零借阅计成一次")
	}
	on := strings.NewReplacer(" ", "", "(", "", ")", "").Replace(parts[4])
	for _, fk := range []string{loans + ".BOOK_ID", "BOOK_ID"} {
		if on == books+".ID="+fk || on == fk+"="+books+".ID" {
			return nil
		}
	}
	return errors.New("请核对 LEFT JOIN 的关联条件，应将 books.id 与 loans.book_id 对应")
}
