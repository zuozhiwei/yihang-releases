package main

import (
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"allstack/content/seed"
	"allstack/internal/acceptance"
	"allstack/internal/content"
	"allstack/internal/replaydb"
	"allstack/internal/worktree"
)

// A text-protocol fixture for the real go-sql-driver/mysql client. No database
// or credentials are needed. The only accepted SQL is an exact read-only
// transaction around one of the three expected SELECTs.
type borrowFixture struct {
	queries             []string
	started, rolledBack int
	badFK, badStudent   bool
}

func (f *borrowFixture) serve(t *testing.T, conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	read := func() []byte {
		var header [4]byte
		if _, err := io.ReadFull(conn, header[:]); err != nil {
			return nil
		}
		n := int(header[0]) | int(header[1])<<8 | int(header[2])<<16
		if n > 8192 {
			return nil
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(conn, body); err != nil {
			return nil
		}
		return body
	}
	send := func(seq byte, data string) {
		// All response packets in this fixture fit in a single length byte.
		_, _ = io.WriteString(conn, string([]byte{byte(len(data)), 0, 0, seq})+data)
	}
	field := func(s string) string { return string([]byte{byte(len(s))}) + s }
	column := func(name string, kind byte) string {
		// ColumnDefinition41, collation utf8mb4_general_ci.
		return field("def") + "\x00\x00\x00" + field(name) + "\x00\x0c\x2d\x00\x40\x00\x00\x00" + string([]byte{kind}) + "\x00\x00\x00\x00\x00"
	}
	const ok = "\x00\x00\x00\x02\x00\x00\x00"
	const eof = "\xfe\x00\x00\x02\x00"
	const bigint = 8
	const varchar = 253
	// The test client uses a passwordless DSN. Discard its greeting response.
	send(0, "\x0a8.0.0\x00\x01\x00\x00\x00abcdefgh\x00\x09\xa2")
	if read() == nil {
		return
	}
	send(2, ok)
	readOnly := false
	for p := read(); len(p) > 0; p = read() {
		switch p[0] {
		case 1:
			return // COM_QUIT
		case 14:
			send(1, ok)
			continue // COM_PING
		case 3: // COM_QUERY
		default:
			t.Errorf("unexpected MySQL command %d", p[0])
			return
		}
		query := strings.Join(strings.Fields(string(p[1:])), " ")
		switch {
		case query == "START TRANSACTION READ ONLY" && !readOnly:
			readOnly = true
			f.started++
			send(1, ok)
		case query == "ROLLBACK" && readOnly:
			readOnly = false
			f.rolledBack++
			send(1, ok)
		case readOnly && strings.HasPrefix(query, "SELECT "):
			f.queries = append(f.queries, query)
			if strings.Contains(query, "KEY_COLUMN_USAGE") {
				count := "1"
				if f.badFK {
					count = "0"
				}
				send(1, "\x01")
				send(2, column("fk_count", bigint))
				send(3, eof)
				send(4, field(count))
				send(5, eof)
				continue
			}
			loans := "0"
			if f.badStudent && len(f.queries) == 3 {
				loans = "1"
			}
			send(1, "\x02")
			send(2, column("title", varchar))
			send(3, column("loan_count", bigint))
			send(4, eof)
			send(5, field("数据库入门")+field("2"))
			send(6, field("Java 实践")+field(loans))
			send(7, eof)
		default:
			t.Error("unexpected SQL or query outside a read-only transaction")
			return
		}
	}
}

func TestStudentMySQLCheck(t *testing.T) {
	var catalog struct{ Tasks []content.Record }
	if err := json.Unmarshal([]byte(seed.Data), &catalog); err != nil {
		t.Fatal(err)
	}
	var task content.Record
	for _, item := range catalog.Tasks {
		if item.ID == "mysql-borrows" {
			task = item
		}
	}
	var rules struct{ Cases []struct{ Query string } }
	if err := json.Unmarshal(task.Rule, &rules); err != nil || len(rules.Cases) != 2 {
		t.Fatal("missing MySQL rules", err)
	}
	dir, err := filepath.Abs("../../internal/replaydb/testdata/mysql")
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(dir, "queries.sql"))
	if err != nil {
		t.Fatal(err)
	}
	student := strings.TrimSuffix(strings.Join(strings.Fields(string(source)), " "), ";")
	expected := []string{rules.Cases[0].Query, rules.Cases[1].Query, student}
	wantDigest, err := worktree.Digest(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name                string
		summary, foreignKey acceptance.Status
	}{
		{"pass", acceptance.Passed, acceptance.Passed},
		{"foreign-key", acceptance.Passed, acceptance.AssertionFailed},
		{"student-query", acceptance.AssertionFailed, acceptance.Passed},
		{"offline", acceptance.EnvironmentNotReady, acceptance.EnvironmentNotReady},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := borrowFixture{badFK: tc.name == "foreign-key", badStudent: tc.name == "student-query"}
			const marker = "OFFLINE_TEST_DO_NOT_ECHO"
			input := acceptance.Input{ProjectDir: dir, DatabaseDSN: "student:" + marker + "@tcp(127.0.0.1:0)/practice"}
			if tc.name != "offline" {
				ln, err := net.Listen("tcp4", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				done := make(chan struct{})
				go func() {
					defer close(done)
					for {
						conn, err := ln.Accept()
						if err != nil {
							return
						}
						f.serve(t, conn)
					}
				}()
				t.Cleanup(func() {
					ln.Close()
					<-done
					if !slices.Equal(f.queries, expected) || f.started != len(expected) || f.rolledBack != len(expected) {
						t.Errorf("unexpected SQL: %v (began %d, rolled back %d)", f.queries, f.started, f.rolledBack)
					}
				})
				input.DatabaseDSN = "student@tcp(" + ln.Addr().String() + ")/practice"
			}
			results, digest := runBoundCheck(t.Context(), task, input, acceptance.Config{})
			raw, err := json.Marshal(results)
			if err != nil || strings.Contains(string(raw), marker) || strings.Contains(string(raw), "@tcp(") {
				t.Fatal("result includes connection data or is not serializable")
			}
			if len(results) != 2 || results[0].CaseID != "loan-summary" || results[0].Status != tc.summary || results[1].CaseID != "loan-foreign-key" || results[1].Status != tc.foreignKey {
				t.Fatalf("unexpected check: %s", raw)
			}
			if tc.name == "student-query" && !strings.Contains(results[0].Message, "queries.sql") {
				t.Error("missing student query failure hint")
			}
			want := ""
			if tc.name == "pass" {
				want = replaydb.StudentDigest(wantDigest)
			}
			if digest != want {
				t.Fatalf("digest: got %q, want %q", digest, want)
			}
		})
	}
}
