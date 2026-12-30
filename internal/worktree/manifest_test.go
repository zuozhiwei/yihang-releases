package worktree

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, base, name string, b []byte) {
	t.Helper()
	p := filepath.Join(base, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDigestIncludesSourceAndUntrackedFiles(t *testing.T) {
	if BlobID(nil) != "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391" || BlobID([]byte("hello\n")) != "ce013625030ba8dba906f756967f9e9ca394464a" {
		t.Fatal("wrong Git object format")
	}
	dir := t.TempDir()
	contents := map[string][]byte{
		"notes/介绍.txt": []byte("教学\n"), "assets/.gitkeep": {},
		"dist/app.js": []byte("app()"), ".gitignore": []byte("cache\n"),
		"build/素材.jpg": {0, 1, 2, 255},
	}
	for name, b := range contents {
		write(t, dir, name, b)
	}
	want, err := DigestFiles(contents)
	if err != nil || !ValidDigest(want) {
		t.Fatal(want, err)
	}
	for _, bad := range []string{"", want[:63], want + "a", strings.ToUpper(want), strings.Repeat("g", 64)} {
		if ValidDigest(bad) {
			t.Errorf("accepted invalid digest %q", bad)
		}
	}
	check := func(match bool) {
		t.Helper()
		got, err := Digest(t.Context(), dir)
		if err != nil || (got == want) != match {
			t.Fatalf("digest %s, expected match=%v with %s, err %v", got, match, want, err)
		}
	}
	check(true)
	noise := []string{".git/config", "notes/.DS_Store", "src/.idea/a", "Thumbs.db", "desktop.ini", "node_modules/d/package.json", "tools/__pycache__/a", ".vscode/settings.json"}
	for _, name := range noise {
		write(t, dir, name, []byte("noise"))
		contents[name] = []byte("noise")
	}
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	check(true)
	if got, err := DigestFiles(contents); err != nil || got != want {
		t.Fatal("remote ignore rules differ", got, err)
	}
	write(t, dir, "notes/介绍.txt", []byte("教学\r\n"))
	check(false)
	write(t, dir, "notes/介绍.txt", []byte("课堂\n"))
	check(false)
	write(t, dir, "notes/介绍.txt", contents["notes/介绍.txt"])
	check(true)
	write(t, dir, ".untracked", nil)
	check(false)
	if err := os.Remove(filepath.Join(dir, ".untracked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "assets/.gitkeep"), filepath.Join(dir, "assets/other")); err != nil {
		t.Fatal(err)
	}
	check(false)
}

func TestDigestScopeAndLimits(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "assets/.DS_Store", nil)
	if _, err := Digest(t.Context(), dir); err == nil {
		t.Fatal("accepted empty project")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Digest(ctx, dir); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	write(t, dir, "file", nil)
	if err := os.Truncate(filepath.Join(dir, "file"), maxFileSize+1); err != nil {
		t.Fatal(err)
	}
	if _, err := Digest(t.Context(), dir); err == nil || !strings.Contains(err.Error(), "20 MiB") {
		t.Fatal("large file accepted", err)
	}
	if err := os.Remove(filepath.Join(dir, "file")); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	write(t, outside, "file", []byte("other"))
	symlink := filepath.Join(dir, "link")
	if err := os.Symlink(outside, symlink); err != nil {
		t.Skip(err)
	}
	for _, d := range []string{dir, symlink} {
		if _, err := Digest(t.Context(), d); err == nil || !strings.Contains(err.Error(), "符号链接") {
			t.Fatal("link accepted", err)
		}
	}
}

func TestManifestRejectsInvalidMetadata(t *testing.T) {
	for _, name := range []string{"", ".", "../file", "/absolute", "folder//a", "folder/./a", "file\n", "c:/bad", "dir\\x", strings.Repeat("a/", 32) + "x"} {
		if SafePath(name) {
			t.Errorf("accepted %q", name)
		}
	}
	b := Blob{BlobID(nil), 0}
	for _, pair := range [][2]string{{"foo", "foo"}, {"foo", "foo/bar"}, {"foo/bar", "foo"}} {
		var m Manifest
		if err := m.Add(pair[0], b); err != nil {
			t.Fatal(err)
		}
		if err := m.Add(pair[1], b); err == nil {
			t.Fatal("accepted conflicting paths", pair)
		}
	}
	var m Manifest
	if err := m.Add("dir/.DS_Store", b); err != nil || m.HasDirectory("dir") {
		t.Fatal("thumbnail counted as content")
	}
	if err := m.Add("dir/.gitkeep", b); err != nil || !m.HasDirectory("dir") {
		t.Fatal("gitkeep not counted")
	}
	for _, bad := range []Blob{{"abc", 0}, {strings.Repeat("x", 40), 0}, {b.SHA, -1}, {b.SHA, maxFileSize + 1}} {
		if err := m.Add("bad", bad); err == nil {
			t.Fatal("invalid blob accepted", bad)
		}
	}
	m.total = maxTotalSize
	if err := m.Add("big", Blob{b.SHA, 1}); err == nil {
		t.Fatal("large project accepted")
	}
}

func TestCompiledDirectoriesAreCourseSpecific(t *testing.T) {
	root := t.TempDir()
	files := map[string][]byte{"target/compiled.class": []byte("local bytecode"), "backend/target/app.jar": []byte("local archive"), "dist/index.html": []byte("public"), "src/index.ts": []byte("source")}
	for name, data := range files {
		write(t, root, name, data)
	}
	for _, test := range []struct {
		id string
		n  int
	}{{"spring-catalog", 2}, {"library-rating", 2}, {"vue-catalog", 3}, {"nginx-proxy", 4}} {
		excluded := BuildOutputs(test.id)
		local, err := Digest(t.Context(), root, excluded...)
		if err != nil {
			t.Fatal(err)
		}
		m := Manifest{ExcludedDirs: excluded}
		for name, data := range files {
			if err := m.Add(name, Blob{SHA: BlobID(data), Size: int64(len(data))}); err != nil {
				t.Fatal(err)
			}
		}
		remote, err := m.Digest()
		if err != nil || local != remote || len(m.Paths()) != test.n {
			t.Errorf("%s mismatched files %v %v", test.id, m.Paths(), err)
		}
	}
}
