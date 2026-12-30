package acceptance

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The client and the pinned-commit reader can corroborate the same observations.
// Only a reviewer with access to a demonstration can verify their provenance.
func checkPracticeReport(c rule, data []byte) Result {
	fail := func(message string) Result { return result(c.ID, AssertionFailed, c.Path+"："+message) }
	invalid := func() Result {
		return fail("请用本关提供的脚本重新生成完整记录，只保留脚本输出的 JSON。")
	}
	if len(data) > 8<<10 || !utf8.Valid(data) {
		return invalid()
	}
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	decoder.DisallowUnknownFields()
	read := func(dst any) bool { return decoder.Decode(dst) == nil && decoder.Decode(new(any)) == io.EOF }
	if c.Kind == "linuxReport" {
		var report struct {
			Version  string
			Mode     string
			LogBytes []int64
			Health   []struct {
				Listening *bool
				Code      *int
				Status    string
			}
		}
		if !read(&report) || len(report.Health) != 3 || len(report.LogBytes) != 2 {
			return invalid()
		}
		mode, err := strconv.ParseUint(strings.TrimPrefix(report.Mode, "0o"), 8, 12)
		if err != nil || mode&0600 != 0600 || report.Version != "v1" {
			return fail("检查 version.txt，第一行应为 v1，所有者需要读写权限。")
		}
		if report.LogBytes[0] <= 0 || report.LogBytes[1] <= report.LogBytes[0] {
			return fail("重启后 app.log 应该有新日志。")
		}
		for i, h := range report.Health {
			if h.Listening == nil || h.Code == nil {
				return invalid()
			}
			if i == 1 {
				if *h.Listening || *h.Code != 0 || h.Status != "stopped" {
					return fail("停止服务后，8091 端口不应继续监听。")
				}
			} else if !*h.Listening || *h.Code != 200 || h.Status != "ok" {
				return fail("启动和重启后的健康检查都应返回 HTTP 200 和 ok。")
			}
		}
		return result(c.ID, Passed, "记录中的版本、读写权限、日志增长和服务启停顺序符合要求")
	}
	var report struct {
		BookID       int64
		IDs          []int64
		Stocks       []*int
		Denied       int
		Conflict     int
		AfterRestart string
	}
	if !read(&report) || report.BookID <= 0 || len(report.IDs) != 3 || report.IDs[0] <= 0 {
		return invalid()
	}
	if report.IDs[0] != report.IDs[1] || report.IDs[0] != report.IDs[2] || report.AfterRestart != "returned" {
		return fail("重试和重启后应能查到同一笔借阅，最后状态应为 returned。")
	}
	if len(report.Stocks) != 7 {
		return invalid()
	}
	for i, stock := range []int{1, 0, 0, 0, 1, 1, 1} {
		if report.Stocks[i] == nil || *report.Stocks[i] != stock {
			return fail("库存只应在第一次借出和第一次归还时变化。")
		}
	}
	if (report.Denied != 403 && report.Denied != 404) || report.Conflict != 409 {
		return fail("请检查读者隔离和重复借阅时的响应状态码。")
	}
	return result(c.ID, Passed, "记录中的借阅编号、权限、库存变化和重启后的归还状态符合要求")
}
