package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
	"testing"

	"allstack/internal/worktree"
)

// Build the actual ZIP bytes once for the local workspace and the Git blobs.
func archiveFiles(t *testing.T, entry, text string) map[string][]byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	file, err := w.Create(entry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{
		"workshop.zip":          buf.Bytes(),
		"restored/exercise.txt": []byte(text),
	}
}

func TestArchiveSubmissionVerifiesBothCommittedFiles(t *testing.T) {
	a, h := testApp(t)
	student := account(t, h, "archive-student")
	id := publishOnlineFixture(t, a, "archive-exercise")
	task, err := a.courses.Snapshot(t.Context(), id, 0)
	if err != nil {
		t.Fatal(err)
	}
	if task.Evaluation != "auto" || task.Kind != "file" || task.XP <= 0 {
		t.Fatalf("expected an automatic archive exercise with a reward, got %s/%s/%d", task.Kind, task.Evaluation, task.XP)
	}
	progress := func(t *testing.T, want int) {
		t.Helper()
		me := expect[struct {
			XP         int
			Completion []taskCompletion
		}](t, api(h, "GET", "/api/me", student.Token, nil), 200)
		if len(me.Completion) != want || me.XP != want*task.XP ||
			want == 1 && (me.Completion[0].TaskID != id || me.Completion[0].TaskVersion != task.TaskVersion) {
			t.Fatalf("expected %d archive completions, got %+v", want, me)
		}
	}
	work := sampleSubmission(id, "archive-submission", "https://github.com/student/computer-lab", "archive-exercise")
	work.TaskVersion = task.TaskVersion
	const path = "/api/submissions"
	expect[failure](t, api(h, "POST", path, student.Token, work), 400)
	work.SelfTest = passingReport(t, a, id)
	syncReport := func(t *testing.T, files map[string][]byte) {
		t.Helper()
		digest, err := worktree.DigestFiles(files)
		if err != nil {
			t.Fatal(err)
		}
		work.SelfTest.WorktreeDigest = digest
		syncPass(t, h, student.Token, work)
	}
	valid := archiveFiles(t, "exercise.txt", "归档练习")
	const restored = "restored/exercise.txt"
	edited := map[string][]byte{"workshop.zip": valid["workshop.zip"], restored: []byte("归档练笔")}
	for index, tc := range []struct {
		name  string
		files map[string][]byte
	}{
		{"fake ZIP", map[string][]byte{"workshop.zip": []byte("归档练习"), restored: valid[restored]}},
		{"wrong ZIP root", archiveFiles(t, "nested/exercise.txt", "归档练习")},
		{"wrong matching texts", archiveFiles(t, "exercise.txt", "归档作业")},
		{"missing restored file", map[string][]byte{"workshop.zip": valid["workshop.zip"]}},
		{"same size different restored bytes", edited},
		{"restored with extra newline", map[string][]byte{"workshop.zip": valid["workshop.zip"], restored: []byte("归档练习\n")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The forged passing report even matches the invalid commit's digest.
			// A digest-only verifier would award full marks in all of these cases.
			syncReport(t, tc.files)
			a.github.client.Transport = githubFixtureFiles(t, tc.files)
			work.CommitSHA = fmt.Sprintf("%040x", index+1)
			f := expect[failure](t, api(h, "POST", path, student.Token, work), 422)
			if f.Code != "REMOTE_CHECK_FAILED" || !strings.Contains(f.Message, "archive") {
				t.Fatalf("expected the archive rule to reject this commit, got %+v", f)
			}
			progress(t, 0)
		})
	}
	a.github.client.Transport = githubFixtureFiles(t, valid)
	work.CommitSHA = strings.Repeat("a", 40)
	// A valid commit must still match the exact last reported working tree.
	syncReport(t, edited)
	if f := expect[failure](t, api(h, "POST", path, student.Token, work), 422); f.Code != "WORKTREE_MISMATCH" {
		t.Fatalf("accepted a different revision: %+v", f)
	}
	progress(t, 0)
	items := expect[struct{ Items []submission }](t, api(h, "GET", path, student.Token, nil), 200)
	if len(items.Items) != 0 {
		t.Fatal("a rejected archive created a submission")
	}
	syncReport(t, valid)
	first := expect[submission](t, api(h, "POST", path, student.Token, work), 201)
	if first.Status != "passed" || first.Review != nil || first.NeedsReviewer || first.Grade == nil ||
		first.Grade.Automatic != 100 || first.Grade.Total == nil || *first.Grade.Total != 100 {
		t.Fatalf("expected full automatic credit without review: %+v", first)
	}
	progress(t, 1)
	retry := expect[submission](t, api(h, "POST", path, student.Token, work), 200)
	if retry.ID != first.ID {
		t.Fatal("retry created a second archive submission")
	}
	work.IdempotencyKey, work.CommitSHA = "archive-second-submit", strings.Repeat("b", 40)
	second := expect[submission](t, api(h, "POST", path, student.Token, work), 201)
	if second.Status != "passed" || second.ID == first.ID {
		t.Fatalf("expected a new passing commit, got %+v", second)
	}
	progress(t, 1)
}
