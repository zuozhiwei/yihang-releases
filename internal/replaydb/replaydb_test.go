package replaydb

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"allstack/content/seed"
	"allstack/internal/acceptance"
)

const sqliteSchema = `CREATE TABLE books (
	id INTEGER PRIMARY KEY, title TEXT NOT NULL,
	stock INTEGER NOT NULL CHECK(stock >= 0));`
const data = `-- 书目
INSERT INTO books VALUES (1,'数据库入门',3), (2,'Java 实践',0);`
const query = "SELECT id, title, stock FROM books WHERE stock > 0 ORDER BY id;"

func seedRule(t *testing.T, id string) json.RawMessage {
	t.Helper()
	var cat struct {
		Tasks []struct {
			ID   string
			Rule json.RawMessage
		}
	}
	if err := json.Unmarshal([]byte(seed.Data), &cat); err != nil {
		t.Fatal(err)
	}
	for _, task := range cat.Tasks {
		if task.ID == id {
			return task.Rule
		}
	}
	t.Fatalf("missing task %s", id)
	return nil
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestReplaySQLite(t *testing.T) {
	dir := t.TempDir()
	raw := seedRule(t, "sqlite-catalog")
	run := func(want acceptance.Status) {
		t.Helper()
		got := Validate(t.Context(), raw, dir)
		if want == acceptance.Passed && len(got) != 5 {
			t.Fatalf("expected all rules: %v", got)
		}
		for _, v := range got {
			if v.Status == want && want != acceptance.Passed {
				return
			}
		}
		if want != acceptance.Passed || failed(got) {
			t.Fatalf("wanted %s got %+v", want, got)
		}
	}
	write(t, dir, "schema.sql", sqliteSchema)
	write(t, dir, "seed.sql", data)
	write(t, dir, "queries.sql", query)
	run(acceptance.Passed)
	run(acceptance.Passed) // each run has its own empty database
	write(t, dir, "queries.sql", strings.ReplaceAll(query, "> 0", ">= 0"))
	run(acceptance.AssertionFailed)
	write(t, dir, "queries.sql", query)
	if err := os.Remove(filepath.Join(dir, "seed.sql")); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "schema.sql", sqliteSchema+"\n"+data)
	run(acceptance.Passed)

	snapshot := filepath.Join(dir, "books.db")
	db, err := sql.Open("sqlite", snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(sqliteSchema + "\n" + data); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	run(acceptance.Passed)
	// A valid local DB cannot compensate for incorrect committed migrations.
	write(t, dir, "schema.sql", sqliteSchema)
	run(acceptance.AssertionFailed)
	write(t, dir, "schema.sql", sqliteSchema+"\n"+data)
	if err := os.Remove(filepath.Join(dir, "queries.sql")); err != nil {
		t.Fatal(err)
	}
	run(acceptance.AssertionFailed)
	write(t, dir, "queries.sql", query)
	db, err = sql.Open("sqlite", snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE books SET stock=1 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	run(acceptance.AssertionFailed)
	write(t, dir, "books.db", "not a practice database")
	run(acceptance.AssertionFailed)
	if err := os.Remove(filepath.Join(dir, "schema.sql")); err != nil {
		t.Fatal(err)
	}
	run(acceptance.AssertionFailed)
}

func TestSubmittedSQLiteFixture(t *testing.T) {
	raw := seedRule(t, "sqlite-catalog")
	got := Validate(t.Context(), raw, "testdata/sqlite")
	if len(got) != 5 || failed(got) {
		t.Fatalf("SQLite exercise fixture: %+v", got)
	}
}

func TestSQLiteRejectsOtherDriversBeforeReadingFiles(t *testing.T) {
	for _, rule := range []json.RawMessage{
		seedRule(t, "mysql-borrows"),
		json.RawMessage(`{"cases":[{"caseId":"x","type":"database","driver":"sqlite"},{"caseId":"y","type":"database","driver":"mysql"}]}`),
		json.RawMessage(`{"cases":[{"caseId":"x","type":"database","driver":"unsupported"}]}`),
	} {
		got := Validate(t.Context(), rule, "missing")
		if len(got) != 1 || got[0].Status != acceptance.RunnerError {
			t.Fatal(got)
		}
	}
}

func TestRestrictedSQL(t *testing.T) {
	if stmts, err := importSQL([]byte("CREATE TABLE notes(id INT, note TEXT); INSERT INTO notes VALUES (1,'难点; -- Don''t');"), "sqlite", false); err != nil || len(stmts) != 2 {
		t.Fatal(stmts, err)
	}
	for _, outside := range []string{
		"BEGIN;", "DROP TABLE books;", "ATTACH DATABASE 'file' AS other;", "PRAGMA trusted_schema=ON;",
		"UPDATE books SET title='x';", "INSERT INTO books SELECT * FROM books;",
		"INSERT INTO books VALUES (1, someFn(), 1);", "INSERT INTO books VALUES (1,'x',3) ON DUPLICATE KEY UPDATE stock=1;",
		"CREATE TABLE ext (id int) AS SELECT 1;", "CREATE TABLE ext (id int) ENGINE=Other;",
		"CREATE TABLE ext (id int CHECK(extra(id)))", "CREATE TABLE ext (id int) DATA DIRECTORY='x';",
		"CREATE TABLE db.ext (id int);", "CREATE VIRTUAL TABLE ext USING fts5(a);", "/*! unsafe */", "INSERT INTO books VALUES ('unterminated);",
		"INSERT INTO books VALUES ('a\\'string');", "SELECT 1;", "\x00", ".read other.sql",
	} {
		if _, err := importSQL([]byte(sqliteSchema+outside), "sqlite", false); err == nil {
			t.Errorf("unexpected import: %s", outside)
		}
	}
	if _, err := importSQL([]byte(sqliteSchema), "sqlite", true); err == nil {
		t.Fatal("schema changes in seed.sql")
	}
	for _, q := range []string{"", "SELECT 1;", "SELECT * FROM books; DELETE FROM books;", "SELECT * FROM books INTO OUTFILE 'bad'", "SELECT someFn() FROM books", "SELECT * FROM books UNION SELECT * FROM books", "SELECT * FROM mysql.user"} {
		if _, err := exerciseQuery([]byte(q)); err == nil {
			t.Errorf("unexpected student query: %q", q)
		}
	}
}

func TestCustomRulesAndBounds(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "schema.sql", sqliteSchema+"\n"+data)
	raw := json.RawMessage(`{"cases":[{"caseId":"first","type":"database","driver":"sqlite","query":"SELECT title FROM books WHERE id=1","assert":[{"path":"0.title","equals":"数据库入门"}]}]}`)
	if got := Validate(t.Context(), raw, dir); failed(got) {
		t.Fatal(got)
	}
	write(t, dir, "schema.sql", strings.Repeat("a", (1<<20)+1))
	if got := Validate(t.Context(), raw, dir); got[0].Status != acceptance.AssertionFailed {
		t.Fatal(got)
	}
}
