package acceptance

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"allstack/internal/worktree"
)

func TestZIPRestorationParity(t *testing.T) {
	raw := json.RawMessage(`{"cases":[{"caseId":"archive","type":"file","kind":"zip","path":"workshop.zip","entry":"exercise.txt","restored":"restored","text":"归档练习"}]}`)
	const original = "\ufeff归档练习\r\n"
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, err := w.CreateHeader(&zip.FileHeader{Name: "exercise.txt", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(original)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		files map[string]string
		want  Status
	}{
		{"exact", map[string]string{"restored/exercise.txt": original, "restored/.DS_Store": "metadata"}, Passed},
		{"missing", nil, AssertionFailed},
		{"case", map[string]string{"restored/Exercise.txt": original}, AssertionFailed},
		{"nested", map[string]string{"restored/workshop/exercise.txt": original}, AssertionFailed},
		{"extra", map[string]string{"restored/exercise.txt": original, "restored/other/extra.txt": "extra"}, AssertionFailed},
		{"newline", map[string]string{"restored/exercise.txt": "\ufeff归档练习\n"}, AssertionFailed},
		{"encoding", map[string]string{"restored/exercise.txt": "归档练习\r\n"}, AssertionFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			blobs := map[string][]byte{}
			put := func(name, body string) {
				t.Helper()
				file := filepath.Join(dir, name)
				if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(file, []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
				blobs[worktree.BlobID([]byte(body))] = []byte(body)
			}
			put("workshop.zip", buf.String())
			for name, body := range tc.files {
				put(name, body)
			}
			m, err := worktree.Scan(t.Context(), dir)
			if err != nil {
				t.Fatal(err)
			}
			before, err := m.Digest()
			if err != nil {
				t.Fatal(err)
			}
			checkSeed(t, "archive-exercise", Input{ProjectDir: dir}, tc.want)
			after, err := worktree.Digest(t.Context(), dir)
			if err != nil || before != after {
				t.Fatalf("local check modified files: %v", err)
			}
			got, err := CheckCommittedFiles(t.Context(), raw, m, func(b worktree.Blob) ([]byte, error) {
				return blobs[b.SHA], nil
			})
			if err != nil || got.Status != tc.want {
				t.Fatalf("committed: %+v, %v", got, err)
			}
			if tc.want == Passed {
				offline := errors.New("offline")
				_, err := CheckCommittedFiles(t.Context(), raw, m, func(b worktree.Blob) ([]byte, error) {
					if b.SHA == worktree.BlobID([]byte(original)) {
						return nil, offline
					}
					return blobs[b.SHA], nil
				})
				if !errors.Is(err, offline) {
					t.Fatalf("lost transport error: %v", err)
				}
			}
		})
	}
}

func TestMacArchiveExercise(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("requires macOS ditto")
	}
	dir := t.TempDir()
	source := filepath.Join(t.TempDir(), "exercise.txt")
	if err := os.WriteFile(source, []byte("归档练习\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("/usr/bin/xattr", "-w", "com.allstack.test", "fixture", source).Run(); err != nil {
		t.Log("extended attributes unavailable", err)
	}
	archive := filepath.Join(dir, "workshop.zip")
	// Only unpack a locally generated fixture. The checker never extracts to disk.
	for _, args := range [][]string{{"-c", "-k", "--sequesterRsrc", source, archive}, {"-x", "-k", archive, filepath.Join(dir, "restored")}} {
		if out, err := exec.Command("/usr/bin/ditto", args...).CombinedOutput(); err != nil {
			t.Fatalf("ditto: %v %s", err, out)
		}
	}
	checkSeed(t, "archive-exercise", Input{ProjectDir: dir}, Passed)
}
