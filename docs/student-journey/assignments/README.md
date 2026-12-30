# 作业提交与评分联调

学生端、桌面验收、管理员发布和评审人使用同一个隔离 API 与临时数据库。下方截图来自测试账号。GitHub 接口在端到端用例中使用固定的提交、目录和文件响应，确保缺文件和改内容两类情况可以重复验证。另用公开示例仓库做了一次匿名只读核验。没有上传学生文件，也没有在实际账号提交作业。

## 哪一关开始交作品？

「整理学习工作区」「压缩、传输与解压」「制作个人介绍页」「用 CSS 排列卡片」和「制作交互报名表」是本地实操。打开桌面学习器，选择相应的目录或文件。全部检查通过并同步后，地图会显示“已完成”。断网时保留结果，联网后可以点“同步验收结果”。网页用同一账号刷新即可查看进度。

做完 CSS 卡片后，用卡片的副本练习本地 Git，试着换一次颜色、查看差异、恢复原来的样式。完成交互报名表后，依次学习“登录自己的 GitHub”“准备一份可公开的报名表”“把报名表推送到 GitHub”。第一份在线作品在第二阶段末的“用 GitHub 交报名表”提交。打开这关的“第一次用 GitHub 交作业”，按自己已经做到的步骤继续。工作区、压缩包和个人介绍页都不用补交。

## 在线作品怎么交

1. 进入在线综合关。有自动检查时，选择本关作品目录，通过本地验收。学生网页和桌面端使用同一账号，网页点击「刷新验收结果」。升级前的自测缺少文件摘要，需重验一次。已经获得的经验和已通关记录保留。
2. 将相同版本推送到独立的公开学习仓库，在 GitHub 打开本次提交，复制完整链接。回到「提交与反馈」，粘贴链接，核对预填的作品目录。桌面端也能「从本地 Git 获取」。[单链接提交页](one-link.png)
3. 点击「提交并验收」或「提交评审」。未完成核验时不计分。拒绝后可以直接改正链接。网络中断会保留原请求供重试。首次通过的经验由关卡配置决定，重复通过不会重复发放。
4. 只有人工或混合验收的关卡才需要这一步。登录评审账号，在「评审与评级」中打开固定版本，按项打分，填写反馈并选择「通过」或「要求修改」。系统优先分给通过同一版本的师父，接下来选择通过同一版本且 XP 更高的同学，再找指定的课程评审人。如果都没有，作业交给全站默认评审人。学生在「提交与反馈」查看本次和历史成绩。

## 十四个综合关怎么验收

| 关卡 | 验收内容 | 实测记录 |
| --- | --- | --- |
| 整理学习工作区、压缩与解压、个人介绍页 | 目录、编码、压缩包内外文件、HTML 文档结构和链接 | [本地通关测试](../../../apps/server/local_exercise_test.go) |
| 用 CSS 排列卡片 | 在 1024、641、640、375 像素下测量卡片，按 Tab 检查焦点。把媒体查询中的选择器写错会失败 | [窄屏错误](css-layout-reject.png) |
| 交互报名表 | 读屏提示语义、空白、连续提交、随机姓名和回车，检查页面没有跳转 | [本机](js-form-pass.png) |
| 用 GitHub 交报名表 | 在新关卡验收同一张表，核对公开版本和本机文件，再运行交互检查 | [隔离复验](replay-passed.png) |
| Java 费用计算器 | 重新编译，测试 12 组输入。用 int 乘法处理最大天数时会溢出 | [整数溢出](java-cost-reject.png) · [自动评分](java-cost-submitted.png) |
| SQLite 图书目录、MySQL 借阅统计 | SQLite 重建并执行查询。MySQL 在学生本机只读运行，平台核对提交的 SQL 文件 | [数据库验收范围](../../ISOLATED_REPLAY.md) |
| Vue 查询页、Spring Boot 图书接口 | 构建 Vue，验证真实请求、失败和重试。编译 Spring，检查健康接口、分页、空结果和非法参数 | [页面反馈](vue-catalog-pass.png) · [复验用例](../../../apps/server/replay_test.go) |
| 图书借阅主流程 | 两个读者、重复请求、库存和重启记录。老师结合代码和演示核对事务、联调和持久化 | [脚本入口](library-integration-guide.png) |
| Linux 部署目录 | 检查权限、启停和日志增长。老师复核排错与恢复过程 | [脚本入口](linux-project-guide.png) |
| Nginx 代理 | 对比静态页面、直接引用的本站脚本和样式。运行 nginx -t，利用隔离后端的随机标记验证请求确实经过上游 | [异常站点](nginx-proxy-reject.png) · [自动评分](nginx-proxy-submitted.png) |

五关本地验收，七关在线自动通过得 100 分。借阅联调和 Linux 部署两关先核对脚本生成的记录以及提交版本，获得 60 分后等待人工复核。老师评剩下的 40 分并给出是否通过的结论。只有首次通过发放通关 XP。另有 63 个即时练习，不提交 GitHub。普通项目挑战和专项评级仍按各自标准评审。

## 早期在线评分验证记录

下表保留改版前的截图。内置的工作区、压缩包等现在只检查本机文件。老师自行设置的在线作业仍可使用下列服务器核验方式。

| 场景 | 观察结果 | 证据 |
| --- | --- | --- |
| 同名文件有改动 | 笔记首行仍正确，但文件内容和本地检查时不同，返回 422，未通过 | [版本不一致](edited.png) |
| 远端缺笔记 | 返回 422，提示缺失的目录或文件，允许原地改链接 | [文件复查失败](incomplete.png) |
| 自动关 | 三项检查全部通过、GitHub 目录一致，自动获得 100 分，首次通关加 20 XP | [学生端结果](submitted.png) |
| 压缩、传输与解压 | 解压文件改动后被拦下。重新解压后本地通过，服务器从指定提交读取 ZIP，复查目录、正文和解压结果，核对版本后自动给 100 分。无需评审 | [不一致提示](archive-reject.png) · [本地通过](archive-pass.png) · [自动评分](archive-submitted.png) |
| 教师自定义纯人工关 | 第一次 52 分退回，修改重交后 95 分通过，学生保留两次评语和分项 | [退回](score-revise.png) · [教师评分](score-pass.png) · [学生查分](review.png) |
| 教师自定义混合关 | 自定义 CSS 练习 缺文件被拒。补齐后自动获得 60 分并等待评审。另三项 18、9、8 分，最终 95 分。并发确认只发一次 XP | [混合评分联调](../../../apps/server/grades_test.go) |
| 中断与重试 | 暂时读不到提交时保留待核验状态。旧记录遇到最新失败、不同的自测摘要或不匹配版本时均无法过关 | [重试验证](../../../apps/server/assignment_binding_test.go) |
| 设备教程 | 学生端按系统选取对应步骤。后台可预览不同设备。切换预览不会改变课程、学生成绩或进度 | [Mac 学生端](tutorial-desktop.png) · [Mac 预览](tutorial-macos.png) · [Windows 预览](tutorial-windows.png) |

自动验收在所有用例通过且版本核实后一次计分。人工评审的总分和通关结论分开记录，没有另设及格线。评审人给出明确结论并说明依据。历史已结案的作业不倒推分数。

## 复查范围

以上截图记录了文件复查和评分流程。新版服务端还会按固定提交重新运行网页交互、Java、HTTP 和 SQLite 用例。MySQL 在学生端连接本机服务只读验收，平台核对版本与提交文件。动态作业先进入复验队列，通过后才计分或进入人工评审。见[课程提交清单、复验流程与故障重试](../../ISOLATED_REPLAY.md)。

[公开示例提交](https://github.com/octocat/Hello-World/commit/7fd1a60b01f91b314f59955a4e4d4e80d8edf11d)的固定 README 与本地一致时通过，修改本地副本后被拒。测试无需 GitHub 令牌。

## 复验命令

在项目根目录运行，端到端用例使用本地已构建的含网页验收组件的 macOS 应用。重新构建桌面应用时请按[打包说明](../../DEPLOYMENT.md)操作。

```sh
go test -count=1 ./...
go vet ./...
npm --prefix apps/desktop/frontend test
npm --prefix apps/admin run build
npm --prefix apps/desktop/frontend run build:student
ALLSTACK_SMOKE_GITHUB=1 go test -count=1 ./apps/server -run '^TestPublicReferenceWorktree$'
ALLSTACK_SMOKE_REPLAY=1 ALLSTACK_SMOKE_DESKTOP_BIN="$PWD/bin/一行（含网页验收）.app/Contents/MacOS/allstack-desktop" \
  ALLSTACK_SMOKE_OUT="$(mktemp -d)" go test -timeout=8m -count=1 -v ./apps/server -run '^Test(Student|Micro|Team|Classroom|Typing)Journey$'
```

### 复测借阅和部署脚本

借阅测试在临时端口运行测试服务。Linux 测试在无外部网络的容器里创建临时练习目录。两组测试均不使用学生的数据库或练习机。

```sh
node --test scripts/acceptance/check-loans.test.mjs
docker run --rm --pull=never --network none --read-only --cap-drop ALL \
  --security-opt no-new-privileges --tmpfs /tmp:rw,noexec,nosuid,size=16m,mode=1777 \
  --user 10001:10001 -e HOME=/tmp -v "$PWD/scripts/acceptance:/tests:ro" \
  python:3.12-slim python3 -IB /tests/check-linux.test.py -v
go test -count=1 ./apps/server -run TestHybridReportsRequireMatchingSubmission
```
