# 一行

**从第一行代码开始**

[官网与当前下载](https://s.somecoder.cn/#download) · [在线学习](https://s.somecoder.cn/learn/) · [所有版本](https://github.com/zuozhiwei/yihang-releases/releases)

## 下载安装

| 电脑 | 在 Releases 的 Assets 中选择 | 使用方式 |
| --- | --- | --- |
| Windows 10 / 11，x64 | `…-Windows-x64.exe` | 推荐。双击安装，包含 WebView2 离线安装程序。 |
| Windows 10 / 11，x64，已有 WebView2 | `…-Windows-x64-Portable.exe` | 存到可写文件夹中，双击使用。移动时带上旁边的数据目录。 |
| Mac，Apple 芯片，macOS 13 及以上 | `…-macOS-arm64.dmg` | 打开磁盘映像，把「一行」拖到「应用程序」。 |
| Mac，Intel 处理器，macOS 13 及以上 | `…-macOS-x64.dmg` | 打开磁盘映像，把「一行」拖到「应用程序」。 |

在苹果菜单打开「关于本机」，M 系列选 Apple 芯片版，Intel 选 x64 版。Mac 版目前仅有本机临时签名，尚未完成 Apple 公证。Windows 版尚未进行 Authenticode 签名。

已安装的同学请优先在学习器内更新，继续使用原来的安装方式和学习记录。Beta 测试期间，欢迎通过学习器的「问题反馈」报告遇到的问题。请勿公开个人信息、登录凭据或包含敏感信息的日志。

本仓库提供源码和安装包。`.sig` 是学习器校验更新用的签名，`SHA256SUMS` 用于手动核对下载文件。GitHub 的 Source code 压缩包用于开发，请从 Assets 选择上表中的 EXE 或 DMG 安装。

## 学习内容

面向计算机初学者的学生网站和桌面学习器。八个阶段从整理工作区开始，经过 HTML、CSS、JavaScript、Java、数据库、Vue 和 Spring Boot，最后交付并部署完整系统。仓库内含 77 个学习节点、86 门课程和校园图书借阅系统的练习项目、专项评级项目。

[打开打字追捕](http://127.0.0.1:8080/learn/#typing) · [学习地图](http://127.0.0.1:8080/learn/) · [第七阶段玩法、联调和实测截图](docs/student-journey/phase7/README.md)

八个阶段共 63 个即时练习、5 个本地实操和 9 个在线综合关。前五个综合关在桌面学习器验收并同步后即可通关。做完 CSS 卡片再用 Git 练习保存和找回版本，做完 JavaScript 报名表再用 GitHub 分享这一份作品。详见[学习顺序与验收方式](docs/CONTENT.md#学习顺序与验收方式)。

打字追捕可选三档浣熊速度。正确输入让警犬加速，换词时短暂滑行，追上才算抓获。四级词表含 [6,289 个练习条目](apps/server/typing/README.md)，按字母顺序学习并穿插到期复习。编程词汇随机出题，两套速度榜独立计分。

## 个人中心与学习问答

登录并联网后，可在「账号与设置」修改用户名或密码。用户名就是登录名，修改后原用户名仅原账号可以重新使用。两项操作均需验证当前密码，保留本次登录，其他会话会退出。

从「账号与设置」进入个人中心，可以继续学习、查看进度，或点「提意见」向管理员发送反馈。反馈保留 90 天，不会发布到问答区。

管理员可以从学习端侧栏打开[管理后台](https://s.somecoder.cn/admin/)，也可以在「账号与设置」中点「查看用户反馈」。后台需单独登录。工作台汇总新反馈、待分配作业、专项评级和课程草稿。点新反馈直接进入待处理列表。想单独看用户建议，可在「问题反馈」展开「按类型、平台或版本筛选」，选择「手动反馈」。

登录后进入[学习问答](http://127.0.0.1:8080/learn/#questions)，可搜索标题、提问、回复和查看自己的提问。用户名及帖子对登录用户可见。作者与管理员可以删除帖子，删除问题时会一并删除回复。列表每页 12 条，按发布时间倒序排列，打开问题才加载正文。点「刷新」查看新回复。

其他人回复你的问题时，「消息」会收到提醒。同一问题只保留一条提醒，自己回复不会提醒自己。登录、返回学习地图或刷新消息时会更新未读提示，点击消息可直接打开对应问题，加载成功后标为已读。没有自动轮询或实时推送。

## Beta 测试

[官网下载](https://s.somecoder.cn/#download) · [试用清单、反馈与发版流程](docs/BETA.md) · [管理后台](https://s.somecoder.cn/admin/)

当前测试版为 [26.12.31-beta.1](https://github.com/zuozhiwei/yihang-releases/releases/tag/v26.12.31-beta.1)。程序版本使用北京时间的 `YY.M.D-beta.N`。官网直接提供 Beta 安装包，使用 0.3.1 的同学需要手动升级一次，之后可在应用内更新。登录页和学生端的「问题反馈」可发送手动描述或审核后的异常摘要，在管理后台的同名栏目处理。

## 首页与正式发布

[本地首页](http://127.0.0.1:8080/) · [下载学习器](http://127.0.0.1:8080/#download) · [本地管理后台](http://127.0.0.1:5174/) · [首次上线说明](deploy/LAUNCH.md)

首页随服务端编译，展示当前已发布的课程大纲和安装包。学生网页在 `/learn/`。设置 `APP_ADMIN_DIR` 后同一服务可以在 `/admin/` 提供管理员网页。管理员先在「课程内容」保存草稿，再从「发布审核」发布。首页和网页刷新后可见，学习器联网启动或点击「同步课程」时更新。

给某一节课配视频，在「管理本关课程」中选中该课，把 B 站播放器代码粘贴到「简介」下方的「教学视频」中。给整关配视频，直接填在关卡的同名栏位。详见[视频位置与预览](docs/CONTENT.md#添加-b-站教学视频)。

安装包由 [GitHub Releases](https://github.com/zuozhiwei/yihang-releases/releases) 提供。打包机执行 `./scripts/publish-github.py --build --notes-file 更新说明.txt`，在[管理后台](https://s.somecoder.cn/admin/)的「安装包」里展开「导入新版本」，填写标签，点「导入并校验」，核对后点「发布全部平台」。首页和应用内更新同时切换。详见[发布与回滚](docs/DEPLOYMENT.md#github-releases-发布与回滚)和[升级与数据保留](docs/DEPLOYMENT.md#学习器自动更新)。

正式版固定连接 `https://s.somecoder.cn`。离线试用包及本地开发环境保留独立调试能力，分发给学生时请用 `scripts/package-release.sh` 生成的正式版文件。

## 离线试用版

在 Mac 上用 [试用版打包脚本](scripts/package-trial-macos.sh) 生成独立的应用和 DMG。默认从本机正在使用的数据库导出已发布课程，并带上网页验收组件。参见[打包和首次试用](docs/DEPLOYMENT.md#离线试用版)。

使用 [Windows x64 打包脚本](scripts/package-trial-windows.sh) 可以生成单个 EXE 安装包，内置课程、Windows 版网页验收组件及 WebView2 离线安装程序。见[构建和验证说明](docs/DEPLOYMENT.md#windows-x64-离线安装包)。

在已有 WebView2 的 Windows 电脑上，可直接双击[便携版](docs/DEPLOYMENT.md#windows-x64-便携版)。用 `./scripts/package-trial-windows.sh --portable` 构建。新用户的学习记录保存在 EXE 旁的「一行数据」文件夹，与安装版分开。原目录中有「全栈学徒营数据」时会继续使用它。

首次启动无需账号。阅读、随包即时练习、错题复练、前五个本地实操关和两套打字自由练习可离线使用。在「账号与设置」关闭「离线练习」会连接所选服务器，同步学习记录并确认 XP。试用版和原学习器使用独立的本机数据目录。

## 本地启动

开发机需安装 Go 1.27、Node.js 22.23.2、npm、Git。macOS 的原生客户端另需 Apple Command Line Tools。桌面和管理员前端的直接依赖固定在各自的 `package-lock.json`，Go 依赖固定在 `go.mod` 与 `go.sum`。Wails 版本为 3.1.0。 [Wails 安装要求](https://v3.wails.io/getting-started/installation/) · [Wails 稳定发行](https://github.com/wailsapp/wails/releases/tag/v3.1.0)

从仓库根目录运行以下命令。三个服务使用独立终端。

**学生网页与云端 API**

```sh
npm --prefix apps/desktop/frontend ci
npm --prefix apps/desktop/frontend run build:student
go run ./apps/server
```

API 默认监听 `127.0.0.1:8080`，数据库默认位于 `data/server.db`。启动时执行版本化迁移，并在首次初始化时导入内置课程。健康检查为 `curl -fsS http://127.0.0.1:8080/healthz`。

打开[学生登录页](http://127.0.0.1:8080/learn/)，选择登录、注册账号或「游客试学」。浏览器可以注册、加入班级、领任务、读课和交作业。初次验收本机文件、网页或服务时，请在桌面学习器登录相同账号并运行检查，然后回网页刷新验收结果。游客请在关闭标签页前注册。网页和桌面的未发送作品分设备保存。课程阅读位置、已同步的自测摘要、正式提交和评审结果随账号同步。

**桌面学习器**

```sh
npm --prefix apps/desktop/frontend ci
npm --prefix apps/desktop/frontend run build
go run ./apps/desktop
```

若需要在浏览器调试同一个 Vue 界面和 Go 服务，运行 `go run ./apps/desktop --web 127.0.0.1:5173`。浏览器调试模式使用手动路径输入。macOS 新安装的默认数据目录为 `~/Library/Application Support/一行`，已有用户沿用原目录。可用 `ALLSTACK_LOCAL_DIR` 指向新的绝对路径。用 `ALLSTACK_API` 覆盖云端地址，远端须使用 HTTPS。

**管理员网页**

```sh
npm --prefix apps/admin ci
npm --prefix apps/admin run dev
```

访问 [本地管理员网页](http://127.0.0.1:5174)。开发服务器将请求代理到本机 8080 端口。首次使用需初始化管理员。在启动云端 API 的终端设置 `APP_ADMIN_USERNAME` 和 `APP_ADMIN_PASSWORD`，密码由操作者提供。已有管理员不会被初始化流程覆盖。生产环境的首次启动、HTTPS、独立静态托管和 GitHub Client ID 配置见[部署文档](docs/DEPLOYMENT.md)。

**网页验收组件**

```sh
npm --prefix packages/test-runner ci
npm --prefix packages/test-runner run build
npm --prefix packages/test-runner run prepare:chromium
```

如在仓库外运行客户端，可通过 `ALLSTACK_RUNNER` 指定组件目录，通过 `ALLSTACK_NODE` 指定 Node.js 可执行文件。包含组件的 macOS 应用提供自己的 Node.js 和 Chromium。学生运行已打包学习器无需 Go 或 npm，课程自身需要的 Git、JDK、MySQL 等工具由课程引导安装。

**服务器隔离复验**

MySQL 关由学生桌面端只读访问本机已有的练习库，服务器核对固定提交、文件摘要及内置关的 SQL 脚本。老师无需安装 MySQL，单独开设此类关卡也无需 Docker。

网页交互、Java、HTTP 接口和 SQLite 作业需要服务端 Docker 复验。管理员在 API 所用的 Docker 环境中准备 Linux 容器，从仓库根目录执行以下命令。在线作业需要先同步本地验收，再提交 GitHub 链接。本地实操无需 Docker。

```sh
npm --prefix packages/test-runner ci
./scripts/build-replay.sh
```

API 自带后台队列，按固定提交取回作品，对需要隔离运行的课程使用离线容器。复验通过后才计分或进入评审。环境不可用时保留原提交，修复后可重试。详见[各类作业提交示例、镜像部署与联调](docs/ISOLATED_REPLAY.md)。

## 拜师和收徒

打开「师父与同学」，切换「找师父」或「收徒弟」。可以直接浏览候选人，也可以输入部分用户名筛选。点候选人旁的「拜师」或「邀请」，确认后发送。收到的申请会排在「我的师徒关系」顶部的「等我确认」中。

有邀请码时，点「加入班级或小组」。教师和管理员也可以在「班级与小组」中点「＋ 新建」，进入详情后再布置任务。

师父的云端 XP 要高于徒弟，同分不能申请。每个人可以同时有多位师父和徒弟，解除一段关系不会影响其他人。徒弟 XP 追平或超过师父，且已掌握师父能指导的全部关卡时，系统只结束这一段关系。双方会收到通知，并可在「出师记录」查看当时的 XP。

普通作业进入人工评审后，系统依次寻找通过同版本关卡的师父、通过同版本且 XP 更高的一位同学、后台指定的课程评审人、全站默认评审人。多位合格师父会同时收到消息，一人评完即可。徒弟的 XP 更高时，已通关的师父依然可以评审。收到消息后点开即可打分，也可进入「评审与评级」查看。

在后台「作业评审」查看全站默认评审人和待分配作业。选中账号后可以设置默认评审人。只有前面三种人选都不符合条件的普通作业才交给此人，包含积压作业和以后新设的关卡。所有人都不能自评。

如需指定某项作业的评审人，在同一页选中账号，展开「指定部分作业」，勾选并保存。列表随人工评审的关卡和项目更新，也会保留有待审作业或授权的历史任务。授权覆盖该项的各版本，无需评审人提前通关。补充人选后系统自动分配，学生无需重交。

专项评级单独授权。管理员在「专项评级」查看各项目需要的资格和人数，在「账号管理」选择相应人员，展开「正式评级资格」授权。申请时按作品提交时的评分标准检查，每位评审人都要具备全部所需资格，申请人本人不计入。人数不够时仍可练习和提交，等人齐后打开原作品刷新即可申请。

在 Mac 上双击[师徒演练](scripts/try-mentors.command)，进入 `river` 的「评审与评级」，查看 `leaf_one` 的师父评审和 `leaf` 的同学互评。给 `leaf_one` 打分并通过后，双方会收到出师消息。进入 `maple` 可以看到 `spring` 的课程评审任务。演练使用临时数据库，关闭服务或运行两小时后清空。

## 演示路径

- 打开「整理学习工作区」，进入「本地验收」。先选 `examples/acceptance/files/fail`，再选 `examples/acceptance/files/pass`。两次结果会分别显示需要修改和本地自测通过。同步成功后直接记为已完成，首次通过领取 XP。
- 打开「用 CSS 排列卡片」，分别选择 `examples/acceptance/layout/fail` 和 `examples/acceptance/layout/pass` 文件夹，观察窄屏排版检查结果。Java 费用关选择 `examples/acceptance/replay/java-cost`，需 JDK 21。
- 打开 HTML/CSS/JavaScript 阶段的「制作交互报名表」。分别选择 `examples/acceptance/browser/fail/index.html` 与 `examples/acceptance/browser/pass/index.html`，观察浏览器按规则填写表单并断言反馈。
- 在后台「课程内容」依次选择「电脑基本使用与配置 → 管理本阶段关卡 → 整理学习工作区 → 管理本关课程」，选中课程再点「编辑课程」，修改课程正文并保存草稿。确认桌面同步后仍显示原正文。从发布预览检查差异并发布，再在学习地图点击「同步课程」。
- 普通作品无需绑定 GitHub。有用例的在线关卡先用自己的作业目录验收，推送到公开仓库后粘贴本次提交或 PR 链接，桌面端也可点「从本地 Git 获取」。核验通过才能计分，分数和首次通关 XP 分开显示。如需换仓库，点「查看关联仓库 → 更换仓库」，确认影响的阶段或项目。历史作品保留原仓库和提交版本。[作业评分与实测截图](docs/student-journey/assignments/README.md) · [作品提交与身份绑定说明](docs/DEPLOYMENT.md#github-作品提交与身份绑定)
- 首次离线也可阅读内置课程并使用已准备的本地验收组件。打包版带有离线练习题库。联网后会建立匿名会话并发送学习进度，提交作品需另行操作。

- 用 [静态查询页](examples/acceptance/catalog/static/index.html) 试一次「制作 Vue 图书查询页」。只显示固定书名应被拒绝。运行正例和完整联调的方法见[第一阶段复验](docs/student-journey/phase1/README.md)。

- 在后台打开「小组任务 → 新建任务 → 填入库存筛选示例」。两名学生可以用桌面端和网页端一起认领、分工、交付，发布人逐项验收。见[第二阶段演练和截图](docs/student-journey/phase2/README.md)。

- 有预算的任务验收通过后，在「小组任务 → 待结清」逐人登记线下付款。成员可核实到账、提出异议和确认收款。见[第三阶段演练和截图](docs/student-journey/phase3/README.md)。

- 在「我的成长」查看实战、个人贡献、协作和收入。后台「学生成长」可以按组织和用户名查档案。见[第四阶段复验和实测截图](docs/student-journey/phase4/README.md)。

- 发布小组任务时，按里程碑选择能力，预览组长、互补组员与候补。可打开[本机隔离演练](scripts/try-job-match.command)，按[第五阶段指南和实测截图](docs/student-journey/phase5/README.md)查看推荐。

- 已发布的任务可以向推荐人选发送邀请，按角色补位，全员接受后由发布人确认，再由受邀组长认领。见[第六阶段分角色演练与实测截图](docs/student-journey/phase6/README.md)。

## 验证与构建

```sh
npm --prefix apps/desktop/frontend test
npm --prefix apps/desktop/frontend run build:student
npm --prefix apps/desktop/frontend run build
npm --prefix apps/admin run build
npm --prefix packages/test-runner test
ALLSTACK_TEST_RUNNER_DIR=../../packages/test-runner go test ./...
go vet ./...
go build -trimpath -o bin/allstack-server ./apps/server
./scripts/package-macos.sh
```

包含浏览器组件的 macOS 打包方式见[部署文档](docs/DEPLOYMENT.md)。在前端构建或打包时设定 `VITE_ALLSTACK_INSTALL_URL` 可以在设置中提供 HTTPS 安装包页面。`scripts/smoke.mjs` 用于临时环境联调，要求提供 `SMOKE_API`、`SMOKE_DESKTOP`、`SMOKE_ADMIN_USERNAME`、`SMOKE_ADMIN_PASSWORD`。它会实际发布课程变更并恢复原文。请给联调服务单独的 `APP_DB` 和 `ALLSTACK_LOCAL_DIR`。真实执行记录与平台覆盖范围见[验收记录](docs/IMPLEMENTATION_STATUS.md)。

## 代码与文档

| 路径 | 职责 |
| --- | --- |
| `apps/desktop` | Wails 原生窗口、SQLite 缓存、Vue 学习界面和 Go 本地服务 |
| `apps/server` | 云端 Go API、平台迁移、账号、提交、组织和评审 |
| `apps/admin` | 独立管理员网页，支持外部静态托管 |
| `internal/content`、`content/seed` | 内容发布、历史快照、增量同步和可编辑样例 |
| `internal/acceptance`、`packages/test-runner` | 声明式规则和隔离 Chromium 执行器 |
| `examples/acceptance` | 正常及故障验收样例 |
| `deploy` | macOS 打包元数据、systemd、Nginx 和热备份 |

[架构说明](docs/ARCHITECTURE.md) · [HTTP 接口](packages/contracts/API.md) · [课程编写](docs/CONTENT.md) · [验收规则](docs/ACCEPTANCE_RULES.md) · [部署与备份](docs/DEPLOYMENT.md) · [实施状态](docs/IMPLEMENTATION_STATUS.md)
