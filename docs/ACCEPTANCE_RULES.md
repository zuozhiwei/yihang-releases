# 本地验收规则

在管理端打开关卡，展开“语法说明和可运行示例”。先选择与输入类型匹配的示例，再点“插入到空规则”，对照任务要求替换路径、选择器和预期结果。已有规则可以复制示例后合并。保存前分别用一份正确作品和一份看起来正确却缺了关键行为的作品试跑。

首层的 `cases` 是有序数组，最多 40 条。每条需要唯一且稳定的 `caseId`，以小写字母开头，可用小写字母、数字、下划线和连字符，最长 96 字符。整份规则最多 64 KiB。默认每条用例限时 15 秒，可用 `timeoutMs` 调整到最多 60 秒。一次验收的业务步骤共用两分钟预算，清理另设短时限。

| 交付方式 | 写法 | 适用范围 |
| --- | --- | --- |
| 本地实操 | 选择本地实操，至少一条用例 | 在学习器验收并同步。完成后发首次 XP，文件留在本机，无需提交链接。 |
| 自动验收 | 选择自动验收，至少一条用例 | 本地自测全部通过，固定版本核验成功后自动通关，计 100 分。 |
| 纯人工评审 | 选择人工评审，填写 `{"cases":[]}` | 没有自动得分。评审人核对固定版本，给功能正确性打 0–60 分，再评其余三项。 |
| 混合评分 | 选择人工评审并保留用例 | 本地检查全部通过，固定版本核验成功后，功能正确性得 60 分。评审人再评其余三项。内置借阅联调和 Linux 部署关需要结合现场情况评审。 |

普通人工任务和混合评分都先派给已通过该版本的师父。如果没有，系统依次寻找已通过该版本且 XP 更高的一位同学、后台「账号与资格」为本关指定的课程评审人、全站默认评审人。新作业的普通同学互评会留出全站默认评审人。这位评审人作为合格师父时仍然优先，已接手的同学互评也继续保留。仍无人可评时，管理员会收到提醒，学生无需重交。所有路径均禁止自评，多人收到同一作业时仅首份有效评审生效。

评审人登录学习端，打开「评审与评级」，选择学生和提交版本，查看历史要求及固定源码。剩余三项为代码质量（0–20）、规范与可维护性（0–10）、独立完成与理解（0–10）。文件类作业可以按资料完整性、命名和目录组织评分。每项都填整数，写明依据或修改建议，再选择通过或要求修改。

成绩用于反馈。人工评审的通关依据是评审结论，要求修改时会保留本次成绩和意见。学生按反馈修改后提交新版本。XP 按首次通过奖励独立计算。普通作业的百分制得分与专项评级分开记录。

本地验收在桌面学习器中运行。网页上的同一账号可以刷新验收结果。课程里的自测用于教学反馈，正式等级需单独评审。发布新动作前，应先给学生更新桌面学习器和配套浏览器组件。

含 `browser`、`java`、`http` 或 SQLite 用例的在线作业和专项评级还需按 GitHub 固定提交[隔离复验](ISOLATED_REPLAY.md)。MySQL 由学生本机只读验收，平台核对固定版本和提交文件。每关可搭配文件检查和一种动态类型，数据库用例共用一种驱动。教学用的本地地址、服务和数据库不会随提交带入复验环境。发布前请在交付清单写明[运行入口、依赖和建库脚本](ISOLATED_REPLAY.md#各类课程交什么)，并更新服务端验收镜像。

## 文件与目录

```json
{
  "cases": [
    {"caseId":"folder","type":"file","path":"assets","kind":"directory","nonEmpty":true},
    {"caseId":"note","type":"file","path":"notes/readme.txt","firstLine":"我的学习笔记"},
    {"caseId":"page","type":"file","path":"index.html","html":["doctype","charset","title","heading","paragraph","list","httpsLink"]}
  ]
}
```

路径相对于学生明确选择的项目目录，使用 `/`。文件应为普通文件。文本检查最多读取 1 MB。正则表达式使用 Go 的语法，符号链接不得越出项目目录。

- `kind` 默认为 `file`，目录用 `directory`，检查 ZIP 压缩包和解压结果用 `zip`。普通文件和目录可以用 `nonEmpty: true` 检查是否为空。
- `extension` 含点，如 `.txt`。用 `contains` 查找原文，用 `match` 匹配正则。`firstLine` 要求 UTF-8，忽略开头的 BOM 和行尾换行符，保留行内空格。
- `html` 使用 HTML 解析器读取文档，忽略注释、脚本、模板和带 `hidden` 的内容。可选值依次表示 HTML 文档声明、UTF-8 声明、非空标题、唯一非空 h1、非空段落、至少两个有文字的列表项、带文字的 HTTPS 链接。另有 `stylesheet` 检查是否通过 link 引入同目录的 `style.css`。这些检查不访问外链，也不推断最终渲染效果。

### ZIP 压缩与解压

输入类型选“文件与目录”，在“语法说明和可运行示例”里选“ZIP 压缩与解压”。下面这条规则同时检查压缩包、解压后的文件和文件里的文字。

```json
{
  "cases": [
    {
      "caseId": "archive",
      "type": "file",
      "kind": "zip",
      "path": "workshop.zip",
      "entry": "exercise.txt",
      "restored": "restored",
      "text": "归档练习"
    }
  ]
}
```

| 字段 | 填什么 | 示例要求 |
| --- | --- | --- |
| `path` | 压缩包在作品文件夹里的相对路径 | 打开作品文件夹就能看到 `workshop.zip` 文件。 |
| `entry` | 压缩包第一层唯一的普通文件名 | 打开压缩包就能看到 `exercise.txt`，外面没有再套一层文件夹。 |
| `restored` | 解压后存放文件的文件夹相对路径 | `restored` 文件夹里只放解压出来的 `exercise.txt`。压缩包留在这个文件夹外面。 |
| `text` | 一行非空文字，按 UTF-8 编码最多 4096 字节 | 正文只有“归档练习”四个字，不含引号，前后也不加空格。 |

示例中的七个字段都要填，还可以加 `timeoutMs`。其他字段不能和 `kind: "zip"` 混用。`entry`、`restored`、`text` 仅用于 ZIP 检查。

- `path` 和拼好的 `restored/entry` 各自最多 1024 个 UTF-8 字节、31 个斜杠。路径中不能含控制字符、冒号和反斜杠。每一段都不能留空、只写空格，或使用 `.`、`..`、`.git`、`node_modules`、`.idea`、`.vscode`、`__pycache__`。`entry` 只写文件名，不带斜杠，也不能用 `.DS_Store`、`Thumbs.db`、`desktop.ini` 或 `__MACOSX`。
- ZIP 文件最多 1 MiB，只支持 Store 和 Deflate。请勿设置密码。文件名要与 `entry` 的大小写完全相同，不能有重复项、符号链接或特殊文件。
- 压缩包内仅允许额外出现 `.DS_Store`、`__MACOSX/` 目录和对应目标文件的访达元数据（本例为 `__MACOSX/._exercise.txt`）。所有成员解压后合计最多 64 KiB，系统元数据也计入大小。解压文件夹中忽略工作区排除的系统文件。
- 核对正文时，允许 UTF-8 文件开头有一个 BOM，末尾有一个 LF 或 CRLF 换行。解压后的文件和包内原件还要逐字节相同。如果编辑器只给其中一份补了换行，验收也不会通过。

内置练习的本地工程目录选 `archive-exercise` 文件夹。保留 `workshop.zip` 和 `restored/exercise.txt`，验收通过并同步后即可通关，无需上传文件。本地验收后又修改或重新压缩了文件，要重新验收。

## 课程专用检查

在后台的“语法说明和可运行示例”里选择对应关卡即可插入规则。桌面端和隔离复验使用随版本发布的检查程序，规则中不能填任意可执行命令。

| 检查 | 配置和运行方式 |
| --- | --- |
| 响应式布局 | 输入类型选文件与目录。`browser` 先 `goto /`，再用 `{"action":"responsiveCards","selector":".cards"}` 检查列表。需安装含网页验收组件的学习器。检查视口、Grid 或 Flexbox、四种宽度、溢出和按 Tab 后链接焦点的可见变化。[正常样例](../examples/acceptance/layout/pass/style.css) |
| 表单 | 打开根目录的 `index.html` 后，`{"action":"liveRegion","selector":"#output"}` 检查读屏提示区域。`{"action":"submitProbe","selector":"#name","resultSelector":"#output","value":"报名成功："}` 使用两端带空格的随机姓名，按回车后核对完整输出和页面地址。 |
| Java | 输入选文件与目录。`{"caseId":"java-cost","type":"java","timeoutMs":30000}` 固定编译不带包名的 `Main.java`，上限 64 KiB。JDK 21 测试 0、7、8、20、免费期内和超期的随机天数、2147483647、空参数、多参数、负数、字母和小数。[命令示例](../examples/acceptance/replay/java-cost/README.md) |
| Nginx | 输入选 HTTP。`kind` 分别填 `nginxHome` 和 `nginxProxy`，对应 `GET /` 和 `GET /api/health`，均要求 HTTP 200。后者要求 `status` 为 `ok`，响应头 `X-Allstack-Upstream` 为实际后端地址。复验用随机标记确认代理生效。只在练习站点暴露此地址。 |
| 借阅联调 | 文件检查 `kind: "loanReport"` 读取 `loan-check.json`。学生在本机使用[练习脚本](../scripts/acceptance/check-loans.mjs)实测权限、重试、库存和重启。只使用测试账号和练习库，确认运行会实际借还并留下记录。 |
| Linux 部署 | 文件检查 `kind: "linuxReport"` 读取 `linux-check.json`。[只读脚本](../scripts/acceptance/check-linux.py)在 Linux 练习机上运行。学生手动停止和重启自己的后端，脚本观察版本、权限、端口、日志大小和健康响应。 |

两种记录检查都选混合评分。客户端只提供内置脚本，学生可以先看源码再运行。不要收集真实凭据、令牌和整份日志。提交记录只反映脚本测到的数据，老师还应结合演示查看代码和排错过程。

## HTTP

```json
{
  "cases": [
    {
      "caseId":"new-book","type":"http","method":"POST","path":"/api/books",
      "headers":{"X-Practice-Run":"${runId}"},
      "body":{"title":"验收图书-${runId}"},"statusCode":201,
      "capture":{"createdId":"id"}
    },
    {
      "caseId":"look-up","type":"http","path":"/api/books/${createdId}",
      "assert":[{"path":"title","equals":"验收图书-${runId}"}]
    },
    {
      "caseId":"clean-up","type":"http","method":"DELETE","path":"/api/books/${createdId}",
      "statusCode":204,"cleanup":true
    }
  ]
}
```

Go HTTP 验收先探测端口，服务未启动时提示环境未就绪。默认只访问 `localhost` 或回环 IP，部署关卡须同时在规则和用户操作中授权远端。请求路径以 `/` 开头，查询参数用 `query` 对象填写。默认方法为 GET、默认预期状态为 200，最多读取 1 MB 响应。重定向限于同源。

断言中的字段用点分隔，数组索引从 0 开始。省略 `path` 或使用 `$` 表示整个结果。使用 `equals` 断言 JSON 值，使用 `count` 断言集合大小。每次验收使用独立 Cookie 容器。规则可提取字符串、数字或布尔值，再以 `${变量名}` 填入路径、查询、请求头和 JSON 字符串。令牌只在本次运行中使用，名称与实际值均无需同步。

写入类用例应使用独立练习服务和本次运行产生的数据。内置 `${runId}` 生成随机后缀。标记 `cleanup` 的 DELETE 在业务步骤之后运行，路径必须引用本次 POST 返回 201 后提取的值。需要证明落盘时，另外安排重启后再次读取或独立查询数据库，评分要求应明确对应证据。

## 数据库

```json
{
  "cases": [{
    "caseId":"available-books","type":"database","driver":"sqlite",
    "query":"SELECT title, stock FROM books WHERE stock > 0 ORDER BY id",
    "assert":[{"count":1},{"path":"0.stock","equals":3}]
  }]
}
```

SQLite 连接学生选定的练习数据库文件。MySQL 使用 `driver: "mysql"`，连接字符串示例为 `student:练习密码@tcp(127.0.0.1:3306)/allstack_practice`。MySQL 验收要求本机专用库和专用账号，忽略 DSN 的额外参数。两种数据库均仅允许单条 SELECT，使用只读事务，SQLite 文件使用只读模式打开。查询结果是行对象数组，最多读取 500 行、100 列、512 KiB 文本。用 SQL 别名给结果字段命名。连接信息由用户在本地提供。

图书课的 SQLite 规则还核对字段类型、主键、非空、建表语句中的 `CHECK(stock >= 0)` 声明和练习记录。声明按课程约定的写法检查，等价的其他表达式可能需要人工确认。负数写入在学生自己准备的副本中测试。MySQL 规则读取外键元数据，核对借阅统计。内置借阅关还在学生端只读运行 `queries.sql`，仅允许一条练习 SELECT。服务器只核验 GitHub 文件与本次自测的摘要，并静态检查表、外键、左连接和统计写法。其他自定义 MySQL 题只执行课程中配置的只读查询。详细步骤见[学生自有 MySQL 服务验收](ISOLATED_REPLAY.md#mysql-只访问学生的练习服务)。

## 网页操作

```json
{
  "cases": [{
    "caseId":"signup","type":"browser",
    "steps":[
      {"action":"goto","path":"/"},
      {"action":"clickStay","selector":"button"},
      {"action":"exactText","selector":"#output","value":"请输入姓名"},
      {"action":"fill","selector":"#name","value":"小林"},
      {"action":"clickStay","selector":"button"},
      {"action":"exactText","selector":"#output","value":"报名成功：小林"}
    ]
  }]
}
```

每条浏览器用例最多 40 步。`click` 是普通点击，`clickStay` 还检查点击时主页面没有发生跳转。`select` 使用选项值。用 `wait` 或 `visible` 等待元素可见。用 `text` 等待元素包含指定文字，用 `exactText` 比对完整可见文字，忽略首尾空白。用 `url` 的 `path` 检查最终页面地址。选择本地 HTML 文件或输入已运行的站点地址，前端与 API 使用同源路径或开发代理。浏览器使用隔离上下文，不携带平台凭证。

### 网页和接口联调

查询页应填写运行中的页面地址。下面的练习先访问学生自己的 API，再在同一浏览器内临时替换书名、模拟接口故障。完整的 [Vue 关卡规则](../content/seed/courses.json) 还检查空列表和失败后重试。

```json
{
  "cases": [{
    "caseId":"search","type":"browser","timeoutMs":30000,
    "steps":[
      {"action":"goto","path":"/"},
      {"action":"fill","selector":"#query","value":"数据库"},
      {"action":"clickGet","selector":"#search","path":"/api/books?keyword=数据库",
       "loadingSelector":"#results","loadingText":"加载中",
       "assert":[{"path":"items","count":1},{"path":"items.0.title","equals":"数据库入门"}]},
      {"action":"exactText","selector":"#results","value":"数据库入门"},
      {"action":"clickProbe","selector":"#search","path":"/api/books?keyword=数据库",
       "field":"items.0.title","resultSelector":"#results"},
      {"action":"click503","selector":"#search","path":"/api/books?keyword=数据库"},
      {"action":"exactText","selector":"#results","value":"查询失败"}
    ]
  }]
}
```

- `clickGet` 点击后等待主页面实际发起同源 fetch 或 XHR 的 GET 请求。路径从单个斜线开始，直接带查询参数。允许额外参数。填写 `loadingSelector` 和 `loadingText` 时，请求会短暂停留，直至页面展示加载状态。接口应返回 HTTP 200 和不超过 1 MiB 的 JSON。至少配置一个 `equals` 或 `count` 断言。
- `clickProbe` 再次点击，匹配最近一次真实请求的相同网址。在浏览器中复制上次响应，将 `field` 指定的已有字符串换成随机文字，再核对 `resultSelector` 显示了这段文字。可识别请求接口后仍写死书名的页面。
- `click503` 对这次点击产生的匹配请求模拟 HTTP 503。后续用 `exactText` 检查错误反馈。模拟请求不会写入服务端数据库。这些步骤验证可观察的行为，Vue 组件实现和源码来自哪个版本仍需通过固定提交复查。

### 运行浏览器组件

开发机使用 Node.js 22.23.2。以下步骤安装 Playwright 1.65.2 和它匹配的 Chromium。

```sh
cd packages/test-runner
npm ci
npm run build
npm run prepare:chromium
npm test
```

在同平台和同架构的打包机上，使用 Node.js 官方二进制运行 `npm run bundle -- <新组件目录>`。生成目录包含 Node、锁定的 Playwright 运行依赖和对应 Chromium。把这个目录配置为桌面端的 runner 目录，学习者便可直接使用组件。Linux 发行版还需要 Playwright 要求的 Chromium 系统库。

浏览器正常及故障样例在 [examples/acceptance](../examples/acceptance/README.md)。所有自动验收的输出包含用例编号、状态、消息、预期、实际、耗时和详情。本地通过只表示本次检查满足声明式要求。
