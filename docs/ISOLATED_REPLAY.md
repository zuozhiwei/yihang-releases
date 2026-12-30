# 按 GitHub 固定提交隔离复验

内置课程从第二阶段末的「用 GitHub 交报名表」开始在线提交。此前的本地实操只在桌面学习器运行，同步通过后就能继续。

含 `browser`、`java`、`http` 或 `database` 用例的在线关卡和项目，先在桌面学习器自测，再由服务器按固定提交核验作品目录。网页交互、Java、HTTP 和 SQLite 会在离线容器中重新运行。MySQL 使用学生自己的服务，平台只校验提交文件。网页端和桌面端共用结果。包含动态用例的专项评级也要通过这两步。只含 `file` 的普通作业仍由 API 直接复查文件，纯人工评审和即时小关无需启动容器。

## 学生怎样交作业

1. 在独立的公开练习仓库中为本关建目录。比如 `web-lab/js-form/index.html` 对应本地作品目录 `js-form` 和提交页相对路径 `js-form`。项目用仓库根目录时填 `.`。不要把平台源码、个人信息、密码、令牌或真实数据库放入练习目录。
2. 在桌面端选中作品目录，按课程要求另选页面、服务地址或练习库，运行「本地验收」。确认本次全部通过并已同步。网页端可用同一账号刷新验收结果。
3. 提交并推送同一份文件。在「提交与反馈」粘贴公开的 `https://github.com/用户名/仓库名/commit/完整40位SHA`，或用桌面端「从本地 Git 获取」。普通作业也支持公开 PR 链接。平台固定当时解析到的源仓库和提交，重试继续使用该版本。专项评级另需[绑定 GitHub 身份](DEPLOYMENT.md#管理员启用正式评级的身份绑定)。
4. 核对作品相对路径并提交。排队或运行中可稍后回来查看。改过文件、换了提交或课程规则更新时，请重新自测、同步并提交新版本。

服务端比较作品路径、文件长度和内容摘要。即使 Git 忽略某个文件，学习器仍可能将它计入摘要。两端会排除 `.git`、`node_modules`、`.idea`、`.vscode`、`__pycache__` 和常见系统缩略图。Spring 目录关、图书实践和评级项目还会排除 `target/`、`backend/target/`，Java 费用关排除根目录的 `Main.class`。借阅联调关排除 `backend/target` 和 `frontend/dist`。Vue 图书查询关排除 `dist/`，Nginx 站点会保留 `dist/`。请移出其他无关构建产物、日志和本地配置，检查 Git 的换行符转换。只提交普通文件，避免符号链接和子模块。需要容器复验的作品目录最多 5,000 个文件、128 份不同内容，单文件最多 20 MiB，总计最多 40 MiB，重复文件也计入总大小。

## 各类课程交什么

以下路径均相对作品目录。课程交付清单里的 README、锁文件、测试等仍要一并提交。示例用于说明入口和数据格式，未覆盖课程所有交付要求。

| 课程 | 提交内容与运行方式 |
| --- | --- |
| 用 GitHub 交报名表 `web-publish` 及其他在线网页作业 | 根目录放 `index.html`，带齐页面引用的脚本、样式和资源。隔离浏览器通过本地临时站点执行操作和断言。可对照[正常页面](../examples/acceptance/browser/pass/index.html)与[静态假反馈](../examples/acceptance/browser/static/index.html)。 |
| Vue 图书查询页 `vue-catalog` | 提交 `index.html`、`package.json`、锁文件和入口实际引用的 `.vue` 组件。平台用内置 Vue 3、Vite 和 `@` 指向 `src` 的别名在独立容器离线构建。构建产物最多 16 MiB。检查器为此关提供同源 `GET /api/books?keyword=…`，页面应处理返回数据。参见[组件示例](../internal/replayweb/testdata/vue/src/App.vue)。 |
| HTTP 接口、Spring Boot、图书系统项目 | 在根目录或 `backend/` 放 `src/main/java/` 或单文件 `Main.java`，也支持 Node.js 的 `server.mjs` 或 `server.js`。同时存在时优先 Java。服务需能离线启动，检查器等待 `127.0.0.1:8080`，最长约 33 秒。参见[Spring Boot 示例](../examples/acceptance/replay/spring/)。 |
| Java 费用计算器 | 提交 `Main.java` 和 `README.md`。固定用例 `java-cost` 只向离线容器传入源码和测试数据。禁用注解处理，使用 JDK 21 重新编译，容器外核对 12 次运行结果。不会读取学生提交的字节码。 |
| Nginx 代理 `nginx-proxy` | `nginx.conf` 只写监听 8080 的 `server` 块，另交 `dist/` 和 `deployment.md`。平台执行 `nginx -t`，从另一个容器对比首页、脚本和样式。平台在共享的隔离网络提供 `127.0.0.1:8091` 测试后端，用随机响应头核对真实转发。无需学生另交上游程序。[完整示例](../examples/acceptance/replay/nginx/nginx.conf) |
| 图书系统联调、Linux 部署 | 学生按学习器提示在自己的练习环境中运行脚本。客户端与服务端都校验提交记录。记录可以编辑，无法独立证明环境来源，需由评审人结合实际代码或演示复核。 |
| SQLite 图书目录 | 提交 [schema.sql 和 queries.sql](../internal/replaydb/testdata/sqlite/)，按本关交付清单附练习用 `books.db`。复验从空库重建。若附带 `books.db`，还会对它的副本执行相同的课程检查。关闭练习库，确认写入完成，避免提交 `-wal`、`-shm`、`-journal` 临时文件。 |
| MySQL 借阅汇总 | 提交 [schema.sql 和 queries.sql](../internal/replaydb/testdata/mysql/) 及启动说明。由学生桌面端连接已有的本机练习库。平台只核对固定版本和 SQL 文件，无需 MySQL 服务、镜像或数据库连接信息。 |

### MySQL 只访问学生的练习服务

1. 学生在自己的电脑上准备好专用练习库。建表和导入练习数据由学生完成。建议另建一个仅能读取该库的验收账号。不要开放公网端口，不要使用业务库。
2. 在桌面学习器的「本地验收」选择要提交的目录，填写本机连接信息，例如 `student:练习密码@tcp(127.0.0.1:3306)/practice`。仅允许本机回环地址。连接信息只用于这次验收，不保存在草稿中，也不上传。网页端可查看同步结果。
3. 学习器在只读事务中执行课程查询，内置借阅关还会核对真实外键并运行学生文件 `queries.sql` 里的单条查询。不会在学生库上执行建表或插入操作。连接失败、外键错误或查询不满足断言时，需要修正再测。
4. 提交公开 GitHub 固定版本。老师端核对本次通过记录、目录摘要和文件规则。借阅关还会静态检查 `schema.sql` 的表和外键、可选的 `seed.sql`、`queries.sql` 的左连接及统计写法。其他自定义 MySQL 题按课程规则核验，无需套用借阅表结构。
5. 结果标注 `replay.mode=student_mysql`。真实数据检查来自学生端，服务端无法独立证明该库内容或防止伪造客户端报告。固定版本核验可以发现漏交、文件不一致和部分脚本错误，无法保证建库脚本能在空库中完整重现学生当时的数据。需要独立确认时，老师可安排现场演示或使用人工评审。升级前只跑过参考查询的旧记录需重新自测。

**运行时依赖**

- Java 使用 JDK 21 和[固定的 Spring Boot Web 依赖](../deploy/replay/spring.xml)编译，保留一个 `public static void main` 入口。支持 `src/main/resources/` 普通资源。平台不执行学生的 Maven 或 Gradle 构建流程，不载入提交的 JAR、class 文件或注解处理器。
- Node.js 22 提供 `HOST=127.0.0.1` 和 `PORT`。可使用 `node:http` 等内置模块。复验不会联网安装第三方包、执行项目的 npm 构建脚本或加载自定义 Vite 配置。需要额外依赖时，教师应先确认验收镜像支持。
- SQL 使用 UTF-8。`schema.sql` 至少含一条基础 `CREATE TABLE`，可包含 `INSERT INTO … VALUES` 常量数据。可选的 `seed.sql` 仅用于这类插入。每个文件最多 1 MiB、128 条语句。字符串使用单引号，注释使用 `--`。避免导出工具生成的整库脚本、建库与切库命令、触发器、文件导入或动态 SQL。
- SQLite 的 `borrowable` 在隔离容器中执行学生的 `queries.sql`，MySQL 的 `loan-summary` 在学生电脑上执行。只写一条带 `FROM` 的 `SELECT`，文件最多 16 KiB，规范化后的语句最多 4,096 字节，避免子查询或联合查询。前者按图书编号返回 `id, title, stock`，后者返回 `title, loan_count`，包含没有借阅记录的图书。结果需满足对应课程断言。

## 教师怎样设规则和评分

一关可组合文件检查与**一种**动态类型。所有数据库用例必须共用同一种驱动。不同环境请分关检查。Vue 按上表的任务 ID 选择构建方式，Nginx 也可通过专用 HTTP 规则选择运行环境，其他网页任务默认打开静态入口。课程发布前请用正确作品和缺少关键行为的作品各试一次，核对[规则语法和评分项](ACCEPTANCE_RULES.md)。

`POST /api/submissions` 接收新的动态作业后返回 HTTP 202，提交状态为 `verification_pending`。用 `GET /api/submissions/{id}` 查看 `replay.state`、`replay.message` 和可用的逐项结果 `replay.cases`。

| `replay.state` | 提交状态与处理 |
| --- | --- |
| `queued`、`running` | 等待或正在复验。暂不计分、发放通关 XP 或进入人工评审。 |
| `unavailable` | 仍为 `verification_pending`。环境或配置暂不可用，修复后学生在原记录重试。 |
| `failed` | `changes_requested`。查看失败用例或版本差异，修改后重新自测和提交。本次无自动得分。 |
| `passed` | 自动关为 `passed`，得 100 分。混合评分为 `pending_review`，功能项 60 分，余下 40 分和通过结论由评审人决定。专项评级为 `rating_pending`，交评审组按评级标准评定。 |

本地全通过本身不计分。首次通关 XP 单独计算。通过复验说明固定提交满足已发布的检查。代码质量、真实部署、数据持久化和协作贡献等超出用例的要求，仍需补充针对性的测试或人工证据。

管理员在「学生成长」中打开学生档案，在「作业提交核验」查看最近 10 次记录，展开用例查看结果。点击「刷新结果」读取最新状态。对应接口 `GET /api/admin/users/{id}/replays?limit=10` 只返回有复验信息的提交，按提交时间从新到旧排列，支持 `limit` 与 `offset` 分页。状态字段与重试接口见[作业 API](../packages/contracts/API.md)。

## 管理员部署

只提供 MySQL 练习时无需以下容器部署步骤，老师端无需安装 MySQL。网页、Java、HTTP 和 SQLite 需在运行 API 所用的 Docker 环境中准备 Linux 容器，支持 amd64 和 arm64。构建机需要 Go 1.27、Node.js 22、npm 和 Docker CLI，能访问构建所需的镜像、软件包及 Maven 仓库。有本机 Maven 时脚本使用它，否则使用 Maven 容器。学生电脑无需为了服务器复验安装 Docker。

在仓库根目录运行以下命令。升级检查器、浏览器组件或镜像依赖后重新构建。

```sh
docker info --format '{{.OSType}}/{{.Architecture}}'
npm --prefix packages/test-runner ci
./scripts/build-replay.sh
docker image inspect allstack-replay-web:2 allstack-replay-java:2 --format '{{.Id}}'
```

按[部署说明](DEPLOYMENT.md)备份数据库，更新 API 和学生端。开发机可用 `go run ./apps/server` 启动，已有服务按原部署方式重启。迁移 `016_isolated_replay.sql` 随 API 启动执行，队列由 API 进程消费，已有评分保留。无需单独启动后台程序。API 需要能访问 GitHub 的公开仓库接口，可按[身份与配额说明](DEPLOYMENT.md#管理员启用正式评级的身份绑定)在服务端设置 `GITHUB_TOKEN`。

**部署权限与隔离范围**

- 在 API 的服务账号和运行环境下确认 `docker info`、镜像检查均可用。CLI 从 `PATH` 查找，回退路径为 `/usr/local/bin/docker`。示例 systemd 单元使用 `allstack` 账号，且启用 `ProtectHome`，不能依赖管理员个人的 Docker 上下文。应给服务配置专用、受控的 Docker 环境，避免与生产数据库等敏感工作负载共用。管理 Docker 是高权限操作，请勿把套接字开放给学生或挂入作业容器。
- 服务器按固定 SHA 获取 Git 树和文件内容，校验摘要及文件规则。需要独立复验时，源码通过内存传给容器。MySQL 核验只取文件规则和静态检查所需的对象。学生的宿主路径、GitHub 令牌、本机服务地址和数据库连接信息不会交给复验程序。运行时使用 `--pull=never`，不拉取学生镜像，也不在宿主机执行提交内容。
- 容器以非 root 身份运行，根文件系统只读，写入临时内存盘。去除全部 Linux capabilities，禁止提权，检查器要求 seccomp 生效。每容器限制为 1.5 个 CPU、1 GiB 内存、192 个进程。HTTP 服务与检查器只共享隔离的回环网络，不发布端口。Vue 构建与检查分容器运行。检查器逐项报告，服务端再次核对用例编号、顺序和覆盖范围。
- 每个 API 实例串行处理，建议按现有 SQLite 部署方式只运行一个实例。每人最多 2 份排队或运行中的作业，全站最多 32 份。单次后台处理限时 235 秒，其中容器阶段最多 155 秒。正常停机会尝试立即放回未完成任务，意外退出后，重启的服务可在原任务领取满 270 秒后重新领取。
- 容器隔离仍依赖主机内核和 Docker。接收外部不受信任的提交时，选用专用主机或虚拟机，并维护运行环境的安全更新。

## 联调与排障

准备好镜像后，在仓库根目录运行隔离复验测试。常规测试可先运行第一行。第二行用真实 Docker 检查网页、Vue、Node.js、Spring Boot、Nginx 和 SQLite。MySQL 单独用回环协议测试替身验证真实驱动发出的查询及回滚，测试期间无需数据库服务。提交链路测试使用固定的 GitHub 响应，便于重复验证正确作品与错误作品，无需推送到远端。

```sh
go test -count=1 ./internal/replay... ./apps/server ./apps/desktop
ALLSTACK_SMOKE_REPLAY=1 go test -count=1 -timeout 8m -run Replay ./internal/replay ./apps/server
```

若可访问 GitHub，下面的测试还会在临时班级发布表单规则，直接读取 [MDN 示例的固定版本](https://github.com/mdn/learning-area/tree/21973263ba859ff3477919087b488157f9d618a6/javascript/building-blocks/preventdefault)，用已知文件摘要模拟本地通过记录，再由隔离浏览器填入名字、留空姓氏并检查提交反馈。全程只读访问公开仓库。

```sh
ALLSTACK_SMOKE_GITHUB=1 ALLSTACK_SMOKE_REPLAY=1 go test -count=1 -v -run '^TestReplayPublicGitHubForm$' ./apps/server
```

也可在测试班级用交互报名表走一次提交。先核对能正确反馈的版本是否通过，再将远端脚本改为错误反馈，保留旧自测摘要提交新链接，核对版本差异被拒。要单独验证动态检查，可让本地服务运行正常版本，同时选取功能有误的服务源码目录自测，再提交该目录的固定版本。服务端应依据提交的服务响应判定。

| 现象 | 处理 |
| --- | --- |
| 本地通过，远端提示不一致 | 比较本次 SHA、作品子目录、漏交或被忽略的文件、换行符和构建产物。对同一份干净源码重验后再提交。 |
| 版本过期或缺少自测记录 | 同步课程和桌面验收记录。核对同一账号的最新一次检查是否通过，规则或作品已变更时重新自测。 |
| HTTP 429、`REPLAY_BUSY` | 等待已有作业结束后再发起。不要重复创建提交。 |
| `unavailable` | 查看提示。检查 GitHub 配额、网络、Docker 运行状态、镜像标签、内存及课程规则。`ALLSTACK_REPLAY_DISABLED=1` 会停止调用 Docker，仍保留核验要求。MySQL 的静态检查不依赖 Docker。恢复时取消该设置并重启 API。 |
| 复验待重试 | 环境恢复后，学生在原提交中选择重试，对应 `POST /api/submissions/{id}/verify`。它会检查当前自测和规则版本并重新排队，沿用原 SHA。已排队或运行中的记录无需重发。 |
| 服务无法启动或检查未通过 | 核对入口、监听端口、离线依赖、SQL 建表与初始数据。按提示的用例编号在本地复现，修改代码后重新提交。 |

管理员可用 `docker ps -a --filter label=cn.allstack.purpose=assignment-replay` 查看复验容器，用 `journalctl -u allstack -n 100` 查看 Linux 服务日志。程序会在结束时清理容器。`/healthz` 仅用于检查 API 存活，部署验收应另跑上面的真实容器测试。
