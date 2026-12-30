package javacheck

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCostContract(t *testing.T) {
	for _, bad := range []string{
		`{"type":"java","caseId":"other"}`,
		`{"type":"java","caseId":"java-cost","command":"run"}`,
		`{"type":"java","caseId":"java-cost","timeoutMs":60001}`,
		`{"type":"java","caseId":"java-cost","timeoutMs":null}`,
		`{"type":"java","caseId":"java-cost","path":"somewhere"}`,
		`{"type":"java","caseId":"java-cost"},{"type":"java","caseId":"java-cost"}`,
		`{"Type":"java","caseId":"java-cost"}`,
	} {
		if err := ValidateRules(json.RawMessage(`{"cases":[` + bad + `]}`)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	if err := ValidateRules(json.RawMessage(`{"cases":[{"type":"file","caseId":"readme"},{"type":"java","caseId":"java-cost","timeoutMs":30000}]}`)); err != nil {
		t.Fatal(err)
	}
}

func TestGrade(t *testing.T) {
	const probe = 30
	good := Transcript{State: Complete, Lines: []string{"0", "0 元", "2元", "26\r\n", "0", "46", "4294967280", "运行示例 java Main 8", "java Main 8", "天数不能小于 0", "请输入整数", "请输入非负整数"}}
	if why := Grade(probe, good); why != "" {
		t.Fatal(why)
	}
	if Grade(probe+1, good) == "" {
		t.Error("ignored random challenge")
	}
	if Grade(probe, Transcript{State: Complete, Lines: good.Lines[:3]}) == "" {
		t.Error("ignored incomplete run")
	}
	for i, bad := range []string{"xx0", "2", "0", "26\n0", "-12", "0", "-16", "请输入整数", "0", "0", "NumberFormatException", "1"} {
		old := good.Lines[i]
		good.Lines[i] = bad
		if why := Grade(probe, good); why == "" {
			t.Errorf("trial %d accepted %q", i, bad)
		}
		good.Lines[i] = old
	}
	good.Lines[0] = "secret"
	if strings.Contains(Grade(probe, good), "secret") {
		t.Fatal("exposed stdout")
	}
}
