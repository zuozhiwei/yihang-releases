# 一行 · v0.1.0 交付验收记录

本文记录更名前的版本，当时应用名为「全栈学徒营」。

验证宿主为 macOS 27.0.1 arm64，构建采用 Go 1.27.4、Wails 3.1.0、Node.js 22.23.2。工作目录初始为空。本次工作在本机完成。云端运行、开发预览和管理员联调使用独立的临时数据库。

## 全阶段学习路线

[课程与验收说明](CONTENT.md#学习顺序与验收方式)记录了当前学习路线。首五个实操关通过本地验收后即可完成，下一关沿用报名表练习在线提交。以下各次联调记录保留当时的课程版本和截图。

## 第七阶段轻量闯关与独立打字训练

早期版本的前两个学习阶段分成 6 关和 12 关。新增 39 道即时练习、每日目标、章节徽章和错题复练。网页与 Mac 都可用两种词库进行一分钟打字追捕，个人最佳和速度榜独立计分。详见[操作、测试边界与实测截图](student-journey/phase7/README.md)。

## 第六阶段邀请与认领

2026-12-18 接通推荐后的邀请、站内回复、同角色候补、手动补邀、发布人确认、组长认领与名单锁定。原任务继续支持公开认领。详见[演练步骤、联调结果与截图](student-journey/phase6/README.md)。

## 第五阶段任务与学生能力匹配

2026-12-18 管理端和学习端可在发布前及本人待认领任务中预览合适的组长和组员。推荐按个人实战、协作记录及有效等级计算，展示依据、能力缺口与认领条件。发布仅保存手选的里程碑能力。详见[演练、边界与实测截图](student-journey/phase5/README.md)。

## 第四阶段学生成长档案

2026-12-18 在学生站、Mac 和管理端整合个人贡献、协作、项目验收、正式评级和确认收入。详见[联调、权限与截图](student-journey/phase4/README.md)。

## 第三阶段线下报酬结算

2026-12-17 验收通过后按最终版本锁定成员份额，由发布人登记线下付款、成员确认到账或提出异议。已通过隔离联调、旧数据迁移测试和原有学习流程回归。详见[复验记录和实测截图](student-journey/phase3/README.md)。

## 第二阶段小组交付

2026-12-17 新增小组任务发布、独占认领、成员确认、贡献记录、固定版本交付和逐项退回复验。详见[联调结果、复跑方法与截图](student-journey/phase2/README.md)。

## 第一阶段修复与联调

2026-12-17 复验记录及实测截图见[从发布到学生复核](student-journey/phase1/README.md)。本次升级新增学生站、逐课进度、同关草稿备份、班级任务通知和验收回归。下面保留最初版本的交付记录。

## 需求逐项

| 提示词 | 实现与验证 |
| --- | --- |
| 0–3 工作方式、业务边界与小服务器架构 | 同仓 Go 单体、Wails/Vue、独立 SQLite、静态管理后台和独立执行器。API 做请求限额、课程压缩及进程内限流。媒体与安装包使用外链。 |
| 4 桌面体验 | 四个导航、学习阶段路线、关卡、专注模式、项目、八维正式能力和关系管理。macOS 原生窗口成功启动并渲染中文界面。动态内容可在本地浏览器预览中联调。 |
| 5 公开课程同步 | 原子发布、增量、下架、快照与本地替换。SQLite 并发及回滚测试通过，真实管理员发布后桌面同步显示新 Markdown。 |
| 6 本地验收 | 文件、Go HTTP、SQLite、MySQL 查询适配、Chromium。真实 Chromium 验证正常、故障和取消清理。MySQL 驱动与目标限制已测试，尚无真实 MySQL 实例联调。 |
| 7 GitHub | 支持公开仓库、提交和 PR。固定完整 SHA、代码目录和 fork 来源；API 限流显示待核验。真实公开提交核验通过，fork PR 通过测试传输验证。设备授权实现及测试，真实授权待配置。 |
| 8 账号与 XP | 真实账号和游客会话、双凭据认领、离线表单和进度、唯一奖励账本。并发评审、教程标记和游客合并回放测试通过。 |
| 9 评审与评级 | 普通作业按同版本已通关师父、同版本且更高 XP 的同学、指定课程评审人依次分配，评分时复核资格。正式评级按独立资格、固定快照、盲评、建议中位数、必达、上限、争议与撤销复算工作。补充复跑或答辩由管理员录入证据和复核结论。补充评审没有另设第四评审人角色。 |
| 10 组织和后台 | 按云端 XP 搜索候选、双向申请、多位师父和多位徒弟、自动出师及历史记录、班级和小组、邀请码、任务分配、成员分工、留言通知。后台支持导入、编辑、预览、发布、下架、权限、评级和审计。真实浏览器已验证发布、下架、导入及权限调整。 |
| 11 模型及接口 | 内容、平台、个人数据各有版本化迁移和事务。接口见 [HTTP 契约](../packages/contracts/API.md)。 |
| 12 课程与样例 | 八阶段、77 个学习节点、校园图书借阅练习与评级项目、正常和故障样例。视频与附件允许为空。 |
| 13 桌面安全 | Markdown 清理和 CSP、规则能力边界、外链约束、文件范围、受管理子进程和系统凭据库。macOS 包含原生 WebView 与独立隔离浏览器。 |
| 14 实施顺序 | 从目录、缓存与地图开始，实现发布、规则、在线提交和评审，最终联调与打包。 |
| 15 关键验收 | 见下表。 |
| 16 交付 | macOS arm64 本机签名应用（含 Node 与 Chromium）、本机与 Linux amd64 服务端、管理员构建、启动/部署/备份文档。 |
| 17 官方资料 | 使用了 Wails 稳定发布、SQLite WAL 和 GitHub 官方 REST/OAuth 文档。 [Wails](https://github.com/wailsapp/wails/releases/tag/v3.1.0) · [SQLite](https://www.sqlite.org/wal.html) · [GitHub](https://docs.github.com/en/rest) |

## 关键验收

| 验收项 | 结果 |
| --- | --- |
| 1. 启动与重启持久化 | 原生窗口启动。应用服务测试关闭并重开真实数据库后读取课程、带仓库的提交草稿与本地验收记录；浏览器调试页刷新后读取历史记录。 |
| 2. 空增量、新增、修改、下架和跨版本 | 内容集成测试通过，真实后台新增与下架也已联调。 |
| 3. 草稿隔离与并发发布快照 | SQLite 并发测试和真实后台联调通过。 |
| 4. 客户端应用失败整体回滚 | 注入事务写入失败，旧内容和原版本保留；重建公共缓存保留个人表。 |
| 5. 更新保留个人进度与历史标准 | 内容与平台集成测试通过；UI 联调显示新版正文后仍能读取原自测记录。 |
| 6. HTTP 连通性与断言错误区分 | 真实测试 HTTP 服务验证成功、业务断言不符和服务未启动。 |
| 7. Playwright 正常、故障、取消和进程清理 | Node 测试三项通过；Go 实际调用 Chromium 通过；从 macOS 应用资源目录读取内置 Node 和 Chromium 后复跑成功。 |
| 8. 固定 SHA、提交幂等 | 平台测试同时覆盖 fork PR 与不重复创建；真实 GitHub API 核验了公开示例仓库的提交。 |
| 9. 普通评审授权 | 测试覆盖禁止自评、非关联用户越权、并发抢评和有资格的评审。 |
| 10. 并发与合并防重复 XP | 测试覆盖同一提交并发、教程奖励重放和游客合并去重。 |
| 11. 提前读取评分 | 通过 API 测试确认收齐前只返回评审者自己的评分。 |
| 12. 收齐、分歧、复核和 null | 多人评分集成测试通过，未评估和未通过有独立状态。 |
| 13. 作品与评分版本更新 | 新 SHA、新任务和新标准的集成用例保留旧轮次独立评价。 |
| 14. 离线和缺少配置 | Go 持久化测试验证离线保留草稿及相同幂等键。GitHub 设备授权在未配置时明确返回状态，授权成功路径使用测试传输覆盖。 |
| 15. 管理员实际发布、桌面增量显示 | 用真实 API、SQLite、管理员网页和 Vue 桌面调试模式完成。另用 `scripts/smoke.mjs` 验证发布、Markdown 增量及文件验收正常/故障。 |

## 已执行命令

- `ALLSTACK_TEST_RUNNER_DIR=../../packages/test-runner go test -count=1 ./...` 与 `go vet ./...`。
- `MACOSX_DEPLOYMENT_TARGET=13.0 ALLSTACK_TEST_RUNNER_DIR=../../packages/test-runner go test -race ./...`。通过。测试二进制链接时出现最低版本提示，交付脚本对编译和链接均指定 13.0。
- `npm --prefix apps/desktop/frontend run build`、`npm --prefix apps/admin run build`。
- `npm --prefix packages/test-runner test`，三项通过。
- `go mod verify`，校验锁定依赖。
- `./scripts/package-macos.sh`，验证 `codesign --verify --strict`。
- `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o bin/allstack-server-linux-amd64 ./apps/server`。
- 在 SQLite WAL 活跃写入时创建在线快照，检查完整性并读取预期数据。

## 配置与平台验证范围

- 正式 GitHub Device Flow 需要启用设备流程的 OAuth 应用 Client ID。真实身份和正式评级浏览器流程待凭据接入后验收。公开提交的匿名元数据核验已实测。私有仓库授权暂未提供。
- 视频、附件和应用下载地址需提供真实外链。没有填写视频，Bilibili 嵌入播放本轮未实测。
- macOS 原生启动和中文界面完成观察。原生文件选择器和默认浏览器外跳仍需交互验证，本轮追加验证时系统锁屏。Windows、Linux 原生桌面、较旧 macOS、Developer ID、公证和真实 Linux systemd/Nginx 环境待目标系统验证。Linux amd64 云端只完成了静态交叉构建。
- MySQL 使用官方 Go 驱动并限制练习目标与只读查询，仍需连接真实练习库跑完整用例。

## 教程编辑与学习地图更新

- 视频 iframe 直接写入 Markdown 正文。后台与桌面共用解析器，支持 Bilibili、YouTube 和 Vimeo 的播放器链接，保留已发布记录中的旧视频。用隔离的 Chromium 播放器响应验证了嵌入位置、资源请求、固定沙箱、原站链接和未知来源拦截。外站实际播放待使用具体视频验证。
- 后台规则编辑器提供文件与目录、ZIP、响应式布局、Java 费用计算器、Nginx、Linux 部署记录、借阅记录、网页交互、网页与接口联调、HTTP、SQLite、MySQL 和纯人工示例。验证了复制、空规则插入、字段错误提示、无效草稿提交拦截和真实草稿保存。
- 新学习地图使用分阶段配色、连线关卡、完成节点和阶段终点。通过原生 macOS 界面检查联网与显示，通过 Chromium 验证关卡点选、阶段切换、800 px 布局及发布增量后的验收记录。Go 全量测试与 vet 通过，桌面和后台构建通过。
- 舞台插画由内置 ImageGen 生成，保存在 [trail-robot.png](../apps/desktop/frontend/src/assets/trail-robot.png)。

<details>
<summary>机器人插画生成提示词</summary>

Use case: illustration-story. Asset type: an original game mascot for the header of a Chinese coding learning adventure map. Isolated on actual transparent alpha. Draw one cheerful small lavender robot apprentice, squat raspberry-shaped rounded body with a navy face screen, simple smiling cream eyes, small antenna capped by an amber star, thick flat limbs, indigo-blue boots, and a tangerine neckerchief. It waves with one hand and holds a folded mint map in the other, smiling to the left toward the lesson title. Two tiny warm amber/cream sparkles beside the waving hand may float close to the body. Compact full-body silhouette completely in the frame, tightly composed, use the canvas well, no stage, no floor, no shadows outside the silhouette, no letters, no text, no logo, no existing characters or brand motifs, no white outline. Playful polished 2D game sticker graphic with hand-drawn grain used very lightly, high-contrast chunky shapes, soft thick navy keylines, strong lavender, navy, mint and coral palette. Keep facial features readable at 145 pixels.

</details>

## 学习层级与配置表单更新

- 学习阶段包含关卡，关卡包含课程。管理员在「课程内容」的「学习路线」逐层进入，创建子项时自动填写父级。项目保留独立入口。课堂正文与验收数据分别在课程与关卡中编辑。
- 审核时验证完整的父子关系。旧版 SQLite 通过原子迁移将旧教学正文转入课程，保持已发布数据与待发布草稿隔离，旧提交快照逐条保留。新提交快照随任务版本保存所属课程。
- 项目里程碑与评分标准可直接通过表单编辑。里程碑选择关联关卡并填写可验收交付，评分维度可插入示例并逐项填写等级表现、标准和必达项。
- 14 关 Chromium 测试验证四行路线连续折返、无横向溢出、末行点选和同关课程切换。隔离的管理员浏览器测试验证三级创建、排序、草稿与发布、孤儿引用校验。Go 全量测试、`go vet` 与两端前端构建通过。
