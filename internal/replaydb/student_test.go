package replaydb

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"strings"
	"testing"
)

func loanFixtureScripts(t *testing.T) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	for _, name := range []string{"schema.sql", "queries.sql"} {
		data, err := os.ReadFile("testdata/mysql/" + name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = data
	}
	return files
}

func TestStudentRulesKeepAssertionsAndUnrelatedCases(t *testing.T) {
	raw := json.RawMessage(`{"meta":"lesson","cases":[
 {"caseId":"readme","type":"file","path":"readme.md"},
 {"caseId":"loan-summary","type":"database","driver":"mysql","query":"SELECT teacher FROM books","assert":[{"path":"1.loan_count","equals":0}],"timeoutMs":500,"extra":true},
 {"caseId":"loan-foreign-key","type":"database","driver":"mysql","query":"SELECT COUNT(*) FROM information_schema.KEY_COLUMN_USAGE"}
 ]}`)
	original := bytes.Clone(raw)
	out, err := StudentRules(raw, []byte("-- 我的查询\n SELECT  COUNT(l.id) AS n FROM loans l;"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(original, raw) {
		t.Fatal("altered published rules")
	}
	expected := bytes.Replace(original, []byte("SELECT teacher FROM books"), []byte("SELECT COUNT(l.id) AS n FROM loans l"), 1)
	var want, got any
	if json.Unmarshal(expected, &want) != nil || json.Unmarshal(out, &got) != nil || !reflect.DeepEqual(want, got) {
		t.Fatalf("unrelated fields or assertions changed: %s", out)
	}
}

func TestStudentRulesRejectUnsafeOrOversizeQuery(t *testing.T) {
	raw := seedRule(t, "mysql-borrows")
	for _, q := range []string{
		"", "-- SELECT id FROM loans", "UPDATE loans SET id=1", "SELECT * FROM loans; DELETE FROM books",
		"SELECT * FROM books FOR UPDATE", "SELECT * FROM loans INTO OUTFILE 'file'", "SELECT load_file('file') FROM books",
		"SELECT * FROM loans UNION SELECT * FROM books", strings.Repeat(" ", 16<<10) + "SELECT id FROM loans",
	} {
		if _, err := StudentRules(raw, []byte(q)); err == nil {
			t.Errorf("accepted unsafe or oversized query %.50q", q)
		}
	}
}

func TestStudentFilesCheckLoanExercise(t *testing.T) {
	raw := seedRule(t, "mysql-borrows")
	good := loanFixtureScripts(t)
	if err := CheckStudentFiles(raw, good); err != nil {
		t.Fatal(err)
	}
	schema := string(good["schema.sql"])
	q := string(good["queries.sql"])
	const relation = "FOREIGN KEY (book_id) REFERENCES books(id)"
	for name, val := range map[string]string{
		"missing schema":    "",
		"oversize schema":   schema + strings.Repeat(" ", 1<<20),
		"missing field":     strings.ReplaceAll(schema, "book_id INT", "other INT"),
		"wrong table":       strings.ReplaceAll(schema, "CREATE TABLE loans", "CREATE TABLE other"),
		"wrong reference":   strings.ReplaceAll(schema, "REFERENCES books(id)", "REFERENCES books(title)"),
		"wrong foreign key": strings.ReplaceAll(schema, "FOREIGN KEY (book_id)", "FOREIGN KEY (id)"),
		"comment":           strings.ReplaceAll(schema, ",\n  "+relation, "") + "\n-- " + relation,
		"quoted":            strings.ReplaceAll(schema, relation, "notes varchar(100) DEFAULT '"+relation+"'"),
		"drop":              schema + "DROP TABLE loans;",
		"no table":          "-- " + schema[:16] + "\nINSERT INTO books VALUES (1,'" + relation + "');",
	} {
		t.Run(name, func(t *testing.T) {
			files := maps.Clone(good)
			files["schema.sql"] = []byte(val)
			if err := CheckStudentFiles(raw, files); err == nil {
				t.Fatal("invalid schema accepted")
			}
		})
	}
	for name, val := range map[string]string{
		"missing query":   "",
		"count all":       strings.ReplaceAll(q, "COUNT(l.id)", "COUNT(*)"),
		"count constant":  strings.ReplaceAll(q, "COUNT(l.id)", "COUNT(1)"),
		"count books":     strings.ReplaceAll(q, "COUNT(l.id)", "COUNT(b.id)"),
		"wrong join":      strings.ReplaceAll(q, "LEFT JOIN", "INNER JOIN") + "\n-- LEFT JOIN loans",
		"fake query":      "SELECT '" + strings.TrimSuffix(q, ";") + "' FROM books",
		"wrong condition": strings.ReplaceAll(q, "b.id = l.book_id", "b.id = l.id"),
		"no grouping":     strings.ReplaceAll(q, "GROUP BY b.id, b.title", ""),
		"write command":   q + "DELETE FROM loans;",
	} {
		t.Run(name, func(t *testing.T) {
			files := maps.Clone(good)
			files["queries.sql"] = []byte(val)
			if err := CheckStudentFiles(raw, files); err == nil {
				t.Fatal("invalid summary accepted")
			}
		})
	}
	for _, seed := range []string{"CREATE TABLE demo(id INT)", "DELETE FROM loans", strings.Repeat(" ", 1<<20+1)} {
		files := maps.Clone(good)
		files["seed.sql"] = []byte(seed)
		if err := CheckStudentFiles(raw, files); err == nil {
			t.Fatal("invalid seed accepted")
		}
	}
}

func TestStudentFilesEquivalentStatements(t *testing.T) {
	raw := seedRule(t, "mysql-borrows")
	schema := "CREATE TABLE IF NOT EXISTS `books` (`title` varchar(40), id BIGINT, PRIMARY KEY(id));" +
		"create table loans(book_id BIGINT NOT NULL, id BIGINT PRIMARY KEY"
	const fk = "CONSTRAINT fk_books FOREIGN KEY (`book_id`) REFERENCES `books` (`id`) ON DELETE CASCADE"
	for _, ddl := range []string{schema + ", " + fk + ") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;", schema + "); ALTER TABLE loans ADD " + fk + ";"} {
		for _, q := range []string{
			"select title, count(book_id) loan_count from books left join loans on books.id=book_id group by books.id order by books.id",
			"SELECT b.title, COUNT(DISTINCT x.id) AS loan_count FROM books AS b LEFT OUTER JOIN loans AS x ON (x.book_id = b.id) GROUP BY b.id,b.title ORDER BY b.id ASC;",
			"SELECT `books`.`title`, count(loans.book_id) as loan_count FROM books LEFT JOIN loans ON loans.book_id = books.id GROUP BY books.id ORDER BY books.id;",
		} {
			files := map[string][]byte{"schema.sql": []byte(ddl), "seed.sql": []byte("INSERT INTO books VALUES ('a', 1);"), "queries.sql": []byte(q)}
			if err := CheckStudentFiles(raw, files); err != nil {
				t.Fatalf("equivalent statements rejected: %s, %s: %v", ddl, q, err)
			}
		}
	}
}

func TestStudentFilesCustomExercises(t *testing.T) {
	for _, raw := range []json.RawMessage{
		seedRule(t, "sqlite-catalog"),
		json.RawMessage(`{"cases":[{"caseId":"books","type":"database","driver":"mysql","query":"SELECT title FROM books"}]}`),
		json.RawMessage(`{"cases":[{"caseId":"loan-summary","type":"database","driver":"sqlite"}]}`),
	} {
		if err := CheckStudentFiles(raw, nil); err != nil {
			t.Fatal(err)
		}
		if out, err := StudentRules(raw, nil); err != nil || !bytes.Equal(raw, out) {
			t.Fatalf("custom case changed: %s %v", out, err)
		}
	}
	if err := CheckStudentFiles(json.RawMessage("{"), nil); err == nil {
		t.Fatal("invalid rules accepted")
	}
}

func TestStudentProbeOnlyIncludesStudentSelect(t *testing.T) {
	dir := t.TempDir()
	raw := seedRule(t, "mysql-borrows")
	fixture := loanFixtureScripts(t)
	write(t, dir, "schema.sql", string(fixture["schema.sql"]))
	write(t, dir, "queries.sql", strings.ReplaceAll(string(fixture["queries.sql"]), "COUNT(l.id)", "COUNT(l.book_id)"))
	probe, err := StudentProbe(raw, dir)
	if err != nil {
		t.Fatal(err)
	}
	var got struct{ Cases []check }
	if json.Unmarshal(probe, &got) != nil || len(got.Cases) != 1 || got.Cases[0].ID != "loan-summary" ||
		got.Cases[0].Driver != "mysql" || !strings.Contains(got.Cases[0].Query, "COUNT(l.book_id)") || len(got.Cases[0].Assert) == 0 {
		t.Fatalf("unexpected probe: %s", probe)
	}
	write(t, dir, "queries.sql", strings.ReplaceAll(string(fixture["queries.sql"]), "LEFT JOIN", "JOIN"))
	if _, err := StudentProbe(raw, dir); err == nil {
		t.Fatal("expected static check to reject INNER JOIN before any query")
	}
}
