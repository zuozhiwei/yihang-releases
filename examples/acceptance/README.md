# 验收引擎测试样例

这些文件用于观察验收器实际运行。它们只覆盖相关页面操作和声明式检查。

- `browser/pass/index.html` 实现姓名表单逻辑。
- `browser/fail/index.html` 保留相同表单结构，其脚本故意给出错误的反馈。
- `browser/static/index.html` 将两种提示同时写死，必须被精确文字断言拒绝。
- `catalog/static/index.html` 只显示书名，点击后不会发送查询，必须失败。
- `catalog/pass/index.html` 是行为测试夹具，配合 Go 测试启动的临时同源 API 运行。直接打开文件时没有接口。它只用于验证浏览器检查器，不能作为 Vue 工程交付。
- Go 的验收测试在临时目录建立文件、HTTP 练习服务和 SQLite 数据库，运行后自动清理。

在仓库根目录执行以下命令安装锁定版本并运行真实浏览器检查。

```sh
cd packages/test-runner
npm ci
npm run prepare:chromium
npm test
```

也可以在「一行」的表单验收关卡中选择上述任一 `index.html`。桌面端把所选文件及同目录资源临时通过本机回环地址提供给隔离浏览器。

回到仓库根目录可执行完整种子规则测试。浏览器测试会额外验证结果是否跟随接口变化，以及漏掉加载、空状态或失败提示时能否准确报告失败。

```sh
ALLSTACK_TEST_RUNNER_DIR=../../packages/test-runner go test -count=1 ./internal/acceptance -run TestSeed -v
```

## 文件与 SQLite

- `files/pass` 和 `files/fail` 是「制作个人介绍页」的正常和故障目录。故障版本缺少语义标题和 HTTPS 链接。
- `database/pass.sql` 和 `database/fail.sql` 是「建表并查询图书目录」的练习数据库脚本。用两份独立的新数据库文件运行脚本，避免重复导入覆盖证据。

```sh
sqlite3 /tmp/apprentice-pass.db < examples/acceptance/database/pass.sql
sqlite3 /tmp/apprentice-fail.db < examples/acceptance/database/fail.sql
go test ./internal/content -run TestSeedRulesDistinguishPassingAndFailingFixtures -v
```

在桌面端选择对应文件或目录运行验收。故障数据库应报告第一个借阅库存断言不符。

「整理学习工作区」可选择 `files/pass` 和 `files/fail`。两者分别包含正确的 `notes/readme.txt` 与错误的双扩展名。

数据库课可使用 `sqlite3 /tmp/apprentice-pass.db < examples/acceptance/database/pass.sql` 生成正常练习库，将 `pass` 换成 `fail` 可生成故障库。
