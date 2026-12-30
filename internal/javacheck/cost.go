// Package javacheck describes one fixed course exercise. It never executes
// commands. The API can grade observations without loading or running Java.
package javacheck

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	CaseID    = "java-cost"
	Source    = "Main.java"
	MaxBytes  = 64 << 10
	MaxOutput = 512
)

// Keep the Java exercise closed: course JSON cannot supply source paths,
// commands, class names, options, environment or command-line arguments.
func ValidateRules(raw json.RawMessage) error {
	var set struct{ Cases []json.RawMessage }
	if json.Unmarshal(raw, &set) != nil {
		return errors.New("无法解析 Java 验收规则")
	}
	seen := false
	for _, item := range set.Cases {
		var c struct{ Type string }
		if json.Unmarshal(item, &c) != nil {
			return errors.New("无法解析验收类型")
		}
		if !strings.EqualFold(c.Type, "java") {
			continue
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(item, &fields) != nil {
			return errors.New("无法解析 Java 用例")
		}
		var typ, id string
		if seen || json.Unmarshal(fields["caseId"], &id) != nil || id != CaseID || json.Unmarshal(fields["type"], &typ) != nil || typ != "java" {
			return errors.New("只支持一个 type 为 java、caseId 为 java-cost 的费用计算器用例")
		}
		seen = true
		for key, value := range fields {
			switch key {
			case "caseId", "type":
			case "timeoutMs":
				var ms *int
				if json.Unmarshal(value, &ms) != nil || ms == nil || *ms < 0 || *ms > 60000 {
					return errors.New("Java 用例的 timeoutMs 应为 0 到 60000 的整数")
				}
			default:
				return fmt.Errorf("Java 用例不支持字段 %q", key)
			}
		}
	}
	return nil
}

// Probe varies both a free and a paid duration for each run.
func Probe() (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(30000))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()) + 21, nil
}

func Arguments(probe int) [][]string {
	if probe < 21 || probe > 30020 {
		return nil
	}
	return [][]string{
		{"0"}, {"7"}, {"8"}, {"20"}, {strconv.Itoa(probe%6 + 1)}, {strconv.Itoa(probe)}, {"2147483647"},
		{}, {"7", "8"}, {"-1"}, {"abc"}, {"1.5"},
	}
}

// A sandbox can only emit bounded program observations. Its stdout never
// supplies a grade or a message to display to the learner.
type Transcript struct {
	State string
	Lines []string
}

const (
	Complete    = "complete"
	Compile     = "compile"
	Runtime     = "runtime"
	Deadline    = "deadline"
	TooLong     = "too_long"
	Missing     = "source"
	Unavailable = "unavailable"
)

// Grade returns an empty string for a pass. None of the learner's output is
// included in a failure message, even when it looks like a protocol response.
func Grade(probe int, t Transcript) string {
	cases := Arguments(probe)
	failedCommand := ""
	if i := len(t.Lines); i < len(cases) {
		failedCommand = strings.TrimSpace("java Main " + strings.Join(cases[i], " "))
	}
	switch t.State {
	case Missing:
		return "请在作品目录里放一份非空的 UTF-8 源码文件 Main.java，文件不能超过 64 KiB。"
	case Compile:
		return "Main.java 编译失败。请用 JDK 21 运行 javac Main.java，检查类名和语法。只支持不含 package 声明的单文件程序。"
	case Runtime:
		return "运行 " + failedCommand + " 时程序异常退出。请检查 main 方法、命令行参数和异常处理。验收时只允许读取参数并打印结果。"
	case Deadline:
		return "程序运行超时，请检查循环条件。通过 args 读取参数，无需等待键盘输入。"
	case TooLong:
		return "输出过长。每次只打印一行费用或输入提示。"
	case Complete:
	default:
		return "JDK 21 验收环境不可用，请检查 java 和 javac 的版本。"
	}
	if len(cases) == 0 || len(cases) != len(t.Lines) {
		return "没有拿到完整的 Java 运行结果。"
	}
	for i, args := range cases {
		line := strings.TrimSpace(t.Lines[i])
		if len(t.Lines[i]) > MaxOutput || !utf8.ValidString(line) || line == "" || strings.ContainsAny(line, "\r\n") {
			return "每次只打印一行费用或输入提示。"
		}
		compact := strings.ReplaceAll(line, " ", "")
		if len(args) != 1 {
			if !strings.Contains(line, "java Main 8") {
				return "没填天数或填了多个参数时，请提示运行示例 java Main 8。"
			}
			continue
		}
		n, err := strconv.ParseInt(args[0], 10, 32)
		switch {
		case err != nil:
			if !strings.Contains(line, "整数") {
				return "输入字母或小数时，提示中要写明需要输入整数。"
			}
		case n < 0:
			if !negativeHint(compact) {
				return "输入负数时，请明确提示天数不能小于 0。"
			}
		default:
			want := strconv.FormatInt(max(n-7, 0)*2, 10)
			if strings.TrimSpace(strings.TrimSuffix(line, "元")) != want {
				if n == 2147483647 {
					return "借阅 2147483647 天应收 4294967280 元。请用 long 算费用，注意乘法发生时的类型。"
				}
				return fmt.Sprintf("借阅 %d 天应收 %s 元。请只打印费用数字，末尾可以带“元”。", n, want)
			}
		}
	}
	return ""
}

func negativeHint(text string) bool {
	for _, hint := range []string{"非负", "不能为负", "不能是负", "不能小于0", "不得小于0", "大于等于0", "大于或等于0", ">=0", "≥0"} {
		if strings.Contains(text, hint) {
			return true
		}
	}
	return false
}
