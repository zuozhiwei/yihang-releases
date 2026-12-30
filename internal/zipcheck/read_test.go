package zipcheck

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io/fs"
	"strings"
	"testing"
)

const file = "exercise.txt"
const text = "归档练习"

var spec = Fields{Entry: file, Restored: "restored", Text: text}

type part struct {
	name, body string
	mode       fs.FileMode
}

func pack(t *testing.T, parts ...part) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, p := range parts {
		h := &zip.FileHeader{Name: p.name, Method: zip.Deflate}
		h.SetMode(p.mode)
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if p.body != "" {
			if _, err = f.Write([]byte(p.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestReadExactSingleDocument(t *testing.T) {
	for _, s := range []string{text, text + "\n", text + "\r\n", "\ufeff" + text, "\ufeff" + text + "\r\n"} {
		data := pack(t, part{"__MACOSX/", "", fs.ModeDir | 0755}, part{"__MACOSX/._" + file, "Finder", 0644}, part{file, s, 0644}, part{".DS_Store", "cache", 0644})
		got, err := Read(data, spec)
		if err != nil || string(got) != s {
			t.Fatalf("must return original bytes %q: %q %v", s, got, err)
		}
	}
	for _, s := range []string{"", " " + text, text + " ", text + "\nmore", text + "\n\n", text + "\r", text + "\x00", "\ufeff\ufeff" + text, string([]byte{0xff}), strings.Repeat("x", maxExpanded+1)} {
		if _, err := Read(pack(t, part{file, s, 0644}), spec); err == nil {
			t.Fatalf("accepted invalid text length %d", len(s))
		}
	}
}

func TestReadRejectsUnexpectedOrCorruptMembers(t *testing.T) {
	valid := part{file, text, 0644}
	corrupted := func(offset int, value uint16) []byte {
		b := pack(t, valid)
		directory := bytes.LastIndex(b, []byte("PK\x01\x02"))
		binary.LittleEndian.PutUint16(b[directory+offset:], value)
		return b
	}
	for name, b := range map[string][]byte{
		"not zip": []byte(text), "empty archive": pack(t), "oversize": make([]byte, MaxArchive+1),
		"extra": pack(t, valid, part{"extra.txt", "x", 0644}), "duplicate": pack(t, valid, valid),
		"symlink":           pack(t, part{file, text, fs.ModeSymlink | 0777}),
		"pipe":              pack(t, part{file, text, fs.ModeNamedPipe | 0600}),
		"directory":         pack(t, part{file + "/", "", fs.ModeDir | 0755}),
		"traversal":         pack(t, valid, part{"../escaped", "", 0644}),
		"absolute":          pack(t, part{"/" + file, text, 0644}),
		"nested":            pack(t, part{"docs/" + file, text, 0644}),
		"windows path":      pack(t, part{"docs\\" + file, text, 0644}),
		"wrong case":        pack(t, part{"Exercise.txt", text, 0644}),
		"metadata only":     pack(t, part{"__MACOSX/._" + file, text, 0644}),
		"unrelated sidecar": pack(t, valid, part{"__MACOSX/._other", "", 0644}),
		"metadata symlink":  pack(t, valid, part{".DS_Store", "", fs.ModeSymlink | 0777}),
		"expansion budget":  pack(t, valid, part{".DS_Store", strings.Repeat("x", maxExpanded), 0644}),
		"truncated":         pack(t, valid)[:42], "encrypted": corrupted(8, 1), "unknown compression": corrupted(10, 99),
		"bad crc": corrupted(16, 0), "inaccurate size": corrupted(24, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Read(b, spec); err == nil {
				t.Fatal("accepted invalid archive")
			}
		})
	}
}

func TestRuleFieldsOnlyForZip(t *testing.T) {
	for _, tc := range []struct {
		key   string
		value any
	}{
		{"kind", "file"}, {"type", "http"}, {"path", "text.rar"}, {"path", "../x.zip"}, {"path", "restored/zip.zip"},
		{"restored", "../r"}, {"restored", "x.zip/dir"}, {"restored", "."}, {"restored", "a/.git/x"},
		{"entry", "x/y.txt"}, {"entry", "__MACOSX"}, {"entry", ".."}, {"entry", ".DS_Store"}, {"entry", "C:\\x.txt"},
		{"text", ""}, {"text", " \t"}, {"text", "abc\n"}, {"text", strings.Repeat("书", 1400)}, {"text", 123},
		{"nonEmpty", false}, {"contains", "anything"}, {"timeoutMs", 60001},
	} {
		rule := map[string]any{"caseId": "z", "type": "file", "kind": "zip", "path": "x.zip", "entry": file, "restored": "restored", "text": text}
		encode := func() []byte {
			b, err := json.Marshal(map[string]any{"cases": []any{rule}})
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		if err := ValidateRules(encode()); err != nil {
			t.Fatal(err)
		}
		rule[tc.key] = tc.value
		if err := ValidateRules(encode()); err == nil {
			t.Errorf("accepted invalid %s", tc.key)
		}
	}
}
