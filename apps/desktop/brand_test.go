package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLearningDirPreservesLegacyPath(t *testing.T) {
	for _, suffix := range []string{"", "-试用版", "数据"} {
		root := t.TempDir()
		fresh := filepath.Join(root, "一行"+suffix)
		legacy := filepath.Join(root, "全栈学徒营"+suffix)
		if got := learningDir(root, suffix); got != fresh {
			t.Fatalf("new profile path: %s", got)
		}
		for _, dir := range []string{legacy, fresh} {
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if got := learningDir(root, suffix); got != legacy {
				t.Fatalf("changed existing profile path: %s", got)
			}
		}
	}
}
