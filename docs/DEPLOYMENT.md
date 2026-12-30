# 一行 · 安装、部署与备份

## 正式发布

已有站点更新桌面版请直接参阅 [GitHub Releases 发布与回滚](#github-releases-发布与回滚)。

正式站点为 `https://s.somecoder.cn`。首页、下载、学习地图和后台分别位于 `/`、`/#download`、`/learn/` 和 `/admin/`。首次部署见[服务器安装说明](../deploy/LAUNCH.md)。网站根路径由 API 服务提供，不要指向 SQLite 或安装包存储目录。

准备下文的 macOS 和 Windows 构建依赖、三种架构组合的验收组件，以及 Python 3.9 或更高版本。首次构建当前版本可直接执行下列命令。后续每次准备新版本时，先运行一次 `node scripts/release-version.mjs beta`。发布稳定版用 `node scripts/release-version.mjs stable`。详见[日期版本号和测试流程](BETA.md#版本与发布)。

```sh
npm --prefix apps/admin ci
./scripts/package-release.sh all
./scripts/package-launch.sh
```

第一条打包命令在 Apple 芯片 Mac 上生成四份面向学生的产物。也可单独指定 `windows`、`portable`、`macos-arm64` 或 `macos-x64`。结果在 `bin/release-v<版本号>/`。打包会从 `data/server.db` 中导出已发布的教程与离线判题信息。可用 `ALLSTACK_PACKAGE_CATALOG` 指定来自正式站的 SQLite 一致性备份，并用 `ALLSTACK_RELEASE_OUTPUT` 指定另一目录。更换标志时编辑 `apps/server/home/brand.svg`，执行 `node scripts/build-brand.mjs`，再重新构建。该步骤需要 packages/test-runner 的 Playwright 与 Chromium。

第二条打包命令只用于**新站首发**。它读取同一目录中的正式版应用和下载文件。脚本运行服务端迁移，在全新库中还原已发布内容、当前题目及四份安装包记录，并核对业务表没有私有数据。输出含 Linux x86-64 服务、管理员站、学生站、初始数据、配置和校验清单。后续不要用这份初始数据覆盖已有服务器。

正式构建使用 Go 标签 `official`，启动前固定课程服务器。学生看不到更换地址入口，环境变量、配置文件和旧配置都不能替换目标。桌面端可主动离线或在断网时使用已缓存的内容。用旧判题表无法核对新版题目时需要联网。试用版与正式版分开保存，原本连接其他服务器的离线记录不会自动合并。

### GitHub Releases 发布与回滚

[公开仓库](https://github.com/zuozhiwei/yihang-releases)存放项目源码、产品说明和发布附件。打包机使用已登录的 GitHub CLI、Python 3.9 或更高版本、现有签名密钥和上述构建环境。对外公开的更新说明保存在 UTF-8 文本中，控制在 2000 字以内，内容也会显示在学生的更新弹窗中。先确认课程库为最新的已发布版本。

```sh
# 每个新版本只运行一次。转正式版时用 stable
node scripts/release-version.mjs beta
# 构建并公开 GitHub Release，官网暂不切换
./scripts/publish-github.py --build --notes-file 更新说明.txt
# 仅当已经打好四个包或要重试上传时，省略 --build
# ./scripts/publish-github.py --notes-file 更新说明.txt
```

1. 脚本检查四份签名，暂存英文文件名的副本，上传四份安装包、四份同名 `.sig` 和 `SHA256SUMS`。核对 GitHub 返回的大小、状态与 SHA-256 后才公开草稿。重试时使用原版本、原文件和原说明。发现草稿文件不匹配时检查该草稿，已发布的版本请另发新版本。预发布使用明确标签，例如 `v26.12.25-beta.2`。
2. 在[管理后台](https://s.somecoder.cn/admin/)打开「安装包」，输入标签，点「导入并校验」。服务器读取 GitHub 的版本信息与四个签名，核对签名绑定的平台、版本、大小和 SHA-256。只保存元数据，学生查看首页和检查更新都不消耗 GitHub API 请求。更新说明自动取自 Release 正文。
3. 核对版本记录中的更新说明、文件名和校验值。点「发布全部平台」将四个平台一起切换，或用「仅发布此平台」分批发布。每个平台只有一个首页版本。GitHub 如已更换附件或下架版本，发布校验会失败，原下载保持不变。
4. 回滚时在历史记录重新发布上一版。旧标签 `v26.12.25-beta.1` 和 `v26.12.25-beta.2` 只覆盖原有三个平台，回滚它们时 Intel 版本需单独管理。下架会撤下网站入口并停止对应更新提示。GitHub 上的历史附件仍可公开下载。需要撤回文件时，先在后台下架或回滚，再去 GitHub 处理相应附件。备份发布文件，以便恢复。提交源码前检查文件清单。数据库、私有运维记录、部署包、学生数据和密钥必须留在仓库外。
5. 仍可展开「上传到本站」，按平台上传安装包和对应签名。使用本站带宽，限制为每份 1 GiB，默认保存在数据库旁的 `releases/`，可设置 `APP_RELEASE_DIR`。备份脚本按 `local_copy` 识别需要本地备份的文件。

**过渡更新**　Beta.1 固定请求 `?channel=all`，只接受同站响应。保留三份 `26.12.25-beta.2` 本站副本。等以后发布更高版本时，Beta.1 仍能先更新到 Beta.2，然后通过 GitHub 获取后续版本。下架整个平台会暂停这条路径。官网与新客户端使用当前发布的直链。旧测试链接 `/beta/` 继续跳到首页下载区。

### 学习器自动更新

v0.3.1 起，学习器更名为「一行」，副标题为「从第一行代码开始」。[更新提示](student-journey/update-offer.png)和[下载进度](student-journey/update-download.png)截图取自「一行」的更新演示，版本、大小和更新说明为示例。

1. 按上面的发布步骤使用原有签名密钥。学生手动下载时只需选择 EXE 或 DMG。
2. 发布后，先核对首页和 `GET /api/releases` 中各平台的版本、地址与摘要。
3. 旧版 0.3.1 首次升级到 Beta 需手动下载。安装 Beta 后，客户端可以更新到后续已签名的 Beta 或正式版。其他预发布版只供手动下载。下架或回退只影响官网和之后的更新检查，已经更新的软件不会自动降级。
4. 学生保存当前工作，点「更新并重启」。也可以选「稍后再说」，以后在「账号与设置」中点「检查更新」。下载的是当前平台的完整安装包，下载中可取消。离线练习模式不自动查询。只更新教程时直接走课程发布流程。
5. 在发布机可运行 `ALLSTACK_VERIFY_PUBLISHED=1 go test -count=1 -tags official ./apps/desktop -run '^TestPublishedUpdateChannels$'`，只读核验正式站四个平台的签名、版本及同版不重复提示。运行 `ALLSTACK_VERIFY_GITHUB_DOWNLOAD=all go test -count=1 -tags official ./apps/desktop -run "^TestPublishedGitHubDownload$"` 会将三个安装包完整下载到临时目录并校验，测试结束后清理，不执行安装。

**从 v0.3.0 正式版升级到后续稳定版**，联网启动学习器，点「更新并重启」。便携版 EXE 和 Mac 应用会保留原文件路径。升级后可以在「账号与设置」中查看程序版本。

**从 v0.2.1 或更早版本升级**，先退出学习器，手动升级一次。下载时选择与原来相同的平台和安装方式，Windows 便携版和安装版的本机进度分开保存。

- Windows 安装版直接安装到原目录，无需卸载。
- Windows 便携版把新版 EXE 放进原文件夹，保留旁边的数据文件夹，之后只启动新版。
- Mac 版把 `一行.app` 从 DMG 拖到有写入权限的「应用程序」文件夹，之后从那里启动。若新旧应用并存，打开「一行」并核对学习记录。

**本机数据目录**随安装方式而定。已有用户继续使用原数据目录，无需改名或手动迁移。备份便携版时，连同 EXE 一起复制实际使用的目录。

| 版本 | 新安装 | 旧版升级沿用 |
| --- | --- | --- |
| Windows 安装版 | `%APPDATA%\一行` | `%APPDATA%\全栈学徒营` |
| macOS | `~/Library/Application Support/一行` | `~/Library/Application Support/全栈学徒营` |
| Windows 便携版 | EXE 旁的「一行数据」 | EXE 旁的「全栈学徒营数据」 |

Mac 和 Windows 安装版各自的试用数据目录带有 `-试用版` 后缀，和正式版分开保存。

**签名密钥**保存在打包机的 `~/.config/allstack/update-ed25519.key`，权限为 `0600`。可用 `ALLSTACK_SIGNING_KEY` 指向安全恢复的同一份密钥。请做加密离线备份，勿将私钥放入仓库、安装包或服务器。打包脚本会先核对公钥。密钥丢失时不要直接生成新密钥替换，已安装的客户端只信任当前公钥。更新签名独立于 Windows Authenticode 和 Apple 的开发者签名及公证。

客户端从固定正式站读取公开更新列表。下载只接受本站固定路径，或指定 GitHub 仓库中与平台及版本匹配的 HTTPS 地址。GitHub 跳转仅允许受信的附件存储域名。请求不携带学生账号凭据。签名覆盖平台、版本、文件大小和 SHA-256 摘要。下载完成后再次确认该版本还在发布中，验证文件后才准备替换。安装版只切换受管理的程序和内置资源，便携版保留原文件名。应用标识、个人库、离线答题队列和凭据库均沿用原路径。更新无法启动时会尝试回退。

## 离线试用版

在本机 macOS 上准备下文列出的构建工具和 `bin/test-runner`。从仓库根目录执行以下命令。默认使用 `data/server.db` 中已发布的课程。源数据库可以正在运行，导出过程使用只读事务。

```sh
./scripts/package-trial-macos.sh
open "bin/一行（试用版）.app"
```

输出目录默认是 `bin`，包含应用和带版本、架构标识的 DMG。已有同名产物时，使用 `ALLSTACK_TRIAL_OUTPUT` 指定新目录。可用 `ALLSTACK_PACKAGE_CATALOG` 指向其他服务端 SQLite 数据库，`ALLSTACK_PACKAGE_COMPONENTS` 指向对应架构的网页组件目录。默认 API 为 `http://127.0.0.1:8080`，用 `ALLSTACK_PACKAGE_API` 调整。安装包不含服务器进程。

试用版的应用标识为 `cn.allstack.apprentice.trial`，新安装的本机资料在 `~/Library/Application Support/一行-试用版`。默认开启离线练习，设置保存在本机。可参考[包内使用说明](../deploy/trial-macos.txt)。首次启动时选择「找到学习目录」，点「开始练习」，完成第一题后退出。重开并选择「继续练习」应从第二题接着做。回到「账号与设置」，确认服务器地址后关闭「离线练习」。若服务器暂时不可用，恢复后点「同步课程」。

每次构建独立导出一份 `Contents/Resources/catalog.db`，保留课程、关卡、规则的发布版本，只写入当前发布内容和对应的离线判题表。源库的账号、会话、作业、私人草稿和历史发布记录不进入安装包。**离线判题表可由持有安装包的人读取**。请只打包适合公开的练习，保密测验应放在单独的线上环境中。网页和桌面公共课程接口依旧只提供题面和选项。

## Windows x64 离线安装包

可以在 macOS 上交叉编译。准备 Go 1.27、Node.js 22.23.2、npm、NSIS 3、7-Zip 的 `7zz`、`unzip`、`shasum` 和 `go-winres`。在仓库根目录执行以下命令。

```sh
go install github.com/tc-hib/go-winres@v0.3.3
export PATH="$(go env GOPATH)/bin:$PATH"
npm --prefix packages/test-runner ci
./scripts/package-trial-windows.sh
```

默认从 `data/server.db` 只读导出当前已发布的课程和练习题。安装程序在 `bin` 下，文件名包含版本号和 `Windows-x64.exe`。可以设置 `ALLSTACK_TRIAL_OUTPUT`、`ALLSTACK_PACKAGE_CATALOG` 和 `ALLSTACK_PACKAGE_API`。打包脚本会测试安装包、解包并逐个比对文件。交付前仍需在 Windows 上验证安装、启动、断网答题、网页验收、重开续学和卸载。

首次构建会用 `scripts/bundle-windows-runner.sh` 准备 `bin/test-runner-win-x64`，只下载对应平台的 Node.js 和 Playwright 浏览器。更改验收脚本或依赖后，使用 `ALLSTACK_PACKAGE_COMPONENTS` 指定一个新目录重新生成组件。不要复用 Mac 版验收组件。

安装向导为当前 Windows 用户创建桌面和开始菜单快捷方式。安装时按微软的[运行时检测和离线部署说明](https://learn.microsoft.com/zh-cn/microsoft-edge/webview2/concepts/distribution)检查 WebView2。缺少时提示安装随包的 Microsoft Edge WebView2 Runtime，已有时跳过。构建时可用 `ALLSTACK_WEBVIEW2_INSTALLER` 指向同一版本的本地离线安装文件。更新时从微软官方获取 x64 独立安装程序，验证微软发布者签名，再同步更新脚本中的下载地址和 SHA-256 校验值。应用及安装程序为未签名试用版。

程序装在 `%LOCALAPPDATA%\Programs\AllstackTrial`，新安装的个人学习记录保存在 `%APPDATA%\一行-试用版`。卸载时保留个人记录和系统的 WebView2。详见[Windows 试用说明](../deploy/trial-windows.txt)。

## Windows x64 便携版

把文件名以 `-Portable.exe` 结尾的程序放进一个自己能写入的文件夹，双击打开。建议把练习作品另存到单独的目录，验收时只选择作品目录。学习器无需安装或管理员权限。电脑需要 Microsoft Edge WebView2 运行时，缺少时可使用上面的离线安装包补齐。便携版同样是未签名试用版。

- 首次打开默认离线，完成练习后自动记录进度。新用户的便携版使用 EXE 旁的「一行数据」文件夹，已有用户沿用原数据目录，安装版已有的本地打卡记录不会自动转入。
- 换电脑前先退出学习器，再一起复制 EXE 和旁边的学习数据文件夹。自己创建的练习作品需另行复制，路径变化后重新选择作品目录。登录凭据由 Windows 保存，换位置后可能需要重新登录。
- 升级时退出程序，保留数据文件夹，在原目录换上新版 EXE。分享给其他学员时只发 EXE，每人使用自己的文件夹。
- WebView2 缓存留在本机 `%LOCALAPPDATA%\AllstackPortable`。首次做网页验收时，学习器会将内置的 Node.js 和 Playwright 组件解压到这里，约需 400 MB 磁盘空间。换电脑后可以离线重建。

在 macOS 或 Linux 上准备与安装版相同的 Go、Node.js、npm、go-winres、unzip 和 shasum，再安装 Python 3。便携版构建无需 NSIS、7-Zip 或 WebView2 安装文件。

```sh
./scripts/package-trial-windows.sh --portable
```

输出文件为 `bin/一行-v<版本号>-Windows-x64-Portable.exe`。构建脚本从当前发布库导出课程与离线判题表，检查 Windows 程序架构和浏览器组件，并逐字节核对内置的课程库与组件压缩包。交付前在 Windows 上断网启动，完成一道题并退出。把程序和数据文件夹移到另一个目录，重新打开应能继续下一题。另测一次网页验收，并确认只复制 EXE 到新目录时没有其他人的记录。

## macOS 打包

在 macOS 上准备 Xcode Command Line Tools、Go 1.27、Node.js 22.23.2 和 npm。在仓库根目录生成本地签名的应用。

```sh
./scripts/package-macos.sh
open "bin/一行.app"
```

常规版默认从内置教材生成离线库，设置 `ALLSTACK_PACKAGE_CATALOG` 时导出指定数据库的已发布版本。默认连接同机的 `http://127.0.0.1:8080`，即使 API 未启动也可打开本地课程。设定 `ALLSTACK_PACKAGE_API=https://s.somecoder.cn` 可在应用内置生产地址，Finder 启动时会读取该地址。终端调试也可在启动进程时设置 `ALLSTACK_API` 覆盖。重新打包时用 `ALLSTACK_PACKAGE_OUTPUT` 指定新的 `.app` 路径。

包含网页验收组件的包可供学习者直接运行。以下命令须使用目标架构的官方 Node.js 二进制。

```sh
npm --prefix packages/test-runner ci
npm --prefix packages/test-runner run bundle -- "$PWD/bin/test-runner"
ALLSTACK_PACKAGE_COMPONENTS="$PWD/bin/test-runner" \
  ALLSTACK_PACKAGE_OUTPUT="$PWD/bin/一行（含网页验收）.app" \
  ./scripts/package-macos.sh
```

发布 Intel Mac 版时，请在 Apple 芯片构建机上准备 Rosetta 和已安装依赖的 `packages/test-runner`。运行 `./scripts/package-release.sh macos-x64`，首次会调用 `./scripts/bundle-macos-x64.sh`，校验官方 Node.js x64 并将对应的 Chromium 和 FFmpeg 缓存到独立目录。组件默认放在 `bin/test-runner-mac-x64`，可用 `ALLSTACK_MAC_X64_COMPONENTS` 指向其他已准备的 Intel 目录。更换 Playwright 版本后请重新准备组件。正式打包会核对所有二进制架构，按平台独立签署更新文件。Intel 版应用单独放在发布目录的 `macos-x64/` 下，两种 DMG 都在发布目录顶层。临时签名不能代替 Developer ID 和公证。发版前请在对应架构上验证安装、离线网页验收和更新。

学习者训练 Java、Git、MySQL 或部署时按关卡安装对应工具。网页组件和程序升级均与课程内容同步独立。样例脚本使用本机临时签名。对外分发应另行用自己的 Developer ID 签名、公证和验收，其他系统的原生安装包须在其目标平台构建和验证。

调试版可在学习器的「账号与设置 → 课程服务器」输入老师提供的 HTTPS 根地址。保存后完全退出并重开。不同服务器的身份、缓存和草稿隔离保存。终端显式设置了 `ALLSTACK_API` 时，配置以该值为准。

升级前请备份服务端数据库和客户端数据目录中的 `personal.db`、`content.db`。使用 SQLite 在线备份或完全停机后连同 WAL 一起归档。个人库升级到 v3，回滚到旧学习器时一并恢复升级前的个人库。网页验收有新动作，需同时更新含组件的应用或独立执行器。

## 学生网页

```sh
npm --prefix apps/desktop/frontend ci
npm --prefix apps/desktop/frontend run build:student
```

把生成的 `apps/desktop/frontend/student-dist/` 完整复制到服务器的 `/opt/allstack/student-dist/`。设置 `APP_STUDENT_DIR=/opt/allstack/student-dist`，启动 API 前确保该目录包含 `index.html` 与 `assets/`。该目录应仅含学生站公开文件。没有构建文件时，服务仍可单独提供 API。浏览器直接通过同源 `/api/` 请求课程和登录，不使用桌面调试桥。访问 `https://s.somecoder.cn/learn/` 检查入口，在管理员站确认学生链接指向相同地址。

首次访问学生站会显示登录页。学生可以登录、注册或点「游客试学」。网页和管理后台使用各自的标签页会话，刷新后由服务端核对身份。退出后会返回对应的登录页。桌面端可以直接选择「离线练习」，已有学习记录或已开启离线模式时会优先恢复本机状态。

## Linux 云端单进程

MySQL 作业只在学生电脑上连接练习库，老师端不用安装 MySQL 或为此启动 Docker。开放网页交互、Java、HTTP 接口或 SQLite 作业前，按[隔离复验部署说明](ISOLATED_REPLAY.md#管理员部署)准备 Docker 和课程镜像。运行 `npm --prefix packages/test-runner ci` 和 `./scripts/build-replay.sh`，确认 API 服务账号能访问相同的 Docker 环境。学生端的浏览器组件与服务端的复验镜像需要分别更新。升级前请备份服务端数据库。

在构建机编译与服务器架构一致的二进制，以下命令适用于 Linux x86-64。ARM64 服务器使用 `GOARCH=arm64`。

```sh
mkdir -p bin
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o bin/allstack-server ./apps/server
```

将产物和 `deploy/` 下的配置通过已有的发布流程送到服务器。下面的服务器命令使用独立服务账号和单机磁盘。

```sh
sudo useradd --system --no-create-home --shell /usr/sbin/nologin allstack
sudo install -d -m 0755 /opt/allstack
sudo install -d -m 0700 /etc/allstack
sudo install -m 0755 bin/allstack-server /opt/allstack/allstack-server
sudo install -m 0755 deploy/sqlite-backup.sh /opt/allstack/sqlite-backup.sh
sudo install -m 0600 deploy/server.env.example /etc/allstack/server.env
sudo install -m 0644 deploy/allstack.service /etc/systemd/system/allstack.service
sudoedit /etc/allstack/server.env
```

数据库由 systemd 服务在 `/var/lib/allstack/server.db` 初始化。`APP_RATING_REVIEWERS` 默认 3，支持 3 到 9 的奇数，并在新评审轮次创建时固定。保留 `APP_ADDR=127.0.0.1:8080`，经 Nginx HTTPS 入口对外提供轻量 API。替换 [nginx.conf.example](../deploy/nginx.conf.example) 中的域名和证书路径，加载到 Nginx 的 `http` 配置范围，运行 `sudo nginx -t` 后重载。启用 `APP_TRUST_PROXY=1` 时，代理覆盖 `X-Real-IP`，使限流识别客户端地址。直连开发环境保持默认设置。

同域部署请将管理员网页的 dist 目录复制到 `APP_ADMIN_DIR` 指定的目录，按示例可在 `/admin/` 访问。也可移除该变量，将管理员静态站点在独立域名托管。将它的精确来源填入 `APP_ALLOWED_ORIGINS`，多个来源用逗号分隔。构建后上传 `apps/admin/dist/`。

```sh
npm --prefix apps/admin ci
VITE_ALLSTACK_API=https://s.somecoder.cn npm --prefix apps/admin run build
```

API 保存章节正文和结构化数据。B 站视频只保存标题与链接，播放时需要联网。安装包由管理员上传并保存在 APP_RELEASE_DIR，备份时需要同时保留数据库和安装包目录。服务日志由 journald 收集和轮转，以 `journalctl -u allstack -n 100` 查看。小服务器可用 journald 配置控制系统日志总量，例如将 `SystemMaxUse=128M` 写入本机的 journald 配置覆盖文件，再按该主机的变更流程重载。

## 初始化管理员与 GitHub

在服务首次启动前创建仅 root 可读的初始化文件，填入自行选定的用户名和长密码。

```sh
sudo install -m 0600 /dev/null /etc/allstack/bootstrap.env
sudoedit /etc/allstack/bootstrap.env
```

文件填写 `APP_ADMIN_USERNAME` 和 `APP_ADMIN_PASSWORD` 两个变量。首次启动自动创建管理员，现有管理员不会被该方式重置。启动服务并使用管理员网页成功登录后，删除初始化文件并重启，清除进程中的初始化口令。

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now allstack
curl -fsS http://127.0.0.1:8080/healthz
sudo rm /etc/allstack/bootstrap.env
sudo systemctl restart allstack
```

## GitHub 作品提交与身份绑定

### 学生交普通作业

即时练习直接答题。工作区、压缩包、个人介绍页、卡片布局和交互报名表这五关在桌面学习器做本地实操，同步通过后即完成。网页用同一账号刷新进度。

从「用 GitHub 交报名表」开始，在线作业需要提交链接。在该关进入「本地验收」，选择 `web-lab/js-form/index.html` 并运行。通过后把同一份作业提交并推送到自己的公开 GitHub 仓库。打开「提交与反馈」，选择「提交并验收」或「提交评审」。平台记录版本及验收摘要，学生自行创建仓库、提交文件和推送。请勿推送密码、密钥、个人信息或平台源码。

| 交作业的方式 | 学生操作 |
| --- | --- |
| 桌面端已有本地 Git 工程 | 点「从本地 Git 获取」，确认当前提交和相对目录。如果显示本地还有修改，请保存并重新验收，再推送。 |
| 网页或手动交链接 | 在 GitHub 的 Commits 中点开本次提交，复制含 `/commit/` 和完整 40 位提交编号的地址。普通作业也可用公开 PR 链接。检查预填目录，需要调整时打开「更多选项」。 |
| 只填仓库首页地址 | 录入首页地址会显示提交编号输入框。请补全 40 位 SHA，或直接改贴完整提交链接。 |

检查结果来自旧版学习器且缺少文件摘要时，请升级客户端，在自己的目录重验一次。离线时保留本地记录，恢复网络后重验并同步。若页面提示文件不一致，检查是否选到了整个仓库、误用样例目录、漏交新文件、忽略了应提交的文件或在提交时转换了换行符。请勿为消除差异把本地配置和密钥加入仓库。先把无关文件移出关卡目录，再重新验收。

完成说明按课程要求填写，配置为「鼓励使用 AI」的任务必须填写 AI 使用说明，未使用时可以如实写「未使用 AI」。小组最终交付另需组长提供固定提交链接、交付说明与复跑步骤。

有网页交互、Java、HTTP 接口或数据库用例的作业会进入核验队列。MySQL 只核对版本、文件和内置关卡的 SQL 脚本。请按[课程入口与提交清单](ISOLATED_REPLAY.md#各类课程交什么)准备可在离线环境运行的文件。页面显示「复验待重试」时，可在环境恢复后重试原提交。需要修改代码时，重新自测并提交新的版本。

### 管理员启用正式评级的身份绑定

普通作业可直接核验公开链接。正式评级要求学生先验证 GitHub 身份，管理员为整套服务配置一次即可。

1. 在 [GitHub 开发者设置](https://github.com/settings/developers) 的 **OAuth Apps** 下注册应用。按表单填写应用名称、网站主页及自己控制的回调地址，勾选 **Enable Device Flow**。「一行」通过设备码轮询授权结果，无需另建回调接口。[GitHub 注册说明](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/creating-an-oauth-app) · [设备授权流程](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps#device-flow)
2. 将应用的 **Client ID** 填入 API 进程环境变量 `GITHUB_CLIENT_ID` 并重启该服务。使用本仓库的 systemd 单元时，修改 `/etc/allstack/server.env` 后执行 `sudo systemctl restart allstack`。Mac 用 launchctl 管理 API 时，在原有启动命令的 `/usr/bin/env` 参数中添加 `GITHUB_CLIENT_ID=你的ClientID`，保留原数据库、端口和学生网页目录。若选择从项目根目录手动启动，确认没有旧进程占用端口，再运行 `GITHUB_CLIENT_ID=你的ClientID go run ./apps/server`。
3. 学生登录「一行」，打开「账号与设置 → GitHub 身份 → 获取授权码 → 打开 GitHub 授权」。在 GitHub 确认后回到「一行」，点「我已授权」，检查是否显示自己的 GitHub 用户名。

此流程不需要学生填写 Client Secret 或个人令牌。可选的 `GITHUB_TOKEN` 只供 API 核验公开仓库时提高配额，放在服务器受保护的配置中。身份绑定不会授予客户端代为推送代码的能力。

## SQLite 一致性备份与恢复

服务运行期间使用 SQLite 在线备份 API。脚本用 `.backup` 创建快照，执行完整性检查成功后才发布备份文件。把快照存放在受保护的本地磁盘并按部署策略转存。数据库应只由同一主机上的一个服务实例写入。

```sh
sudo /opt/allstack/sqlite-backup.sh /var/lib/allstack/server.db /var/backups/allstack
```

恢复前先验证待恢复快照，然后停止服务。归档旧数据库及 WAL、SHM 文件后，只安装所选快照，避免旧日志被误用于新数据库。下面以 `/var/backups/allstack/selected.db` 为已选快照，执行时替换该路径。

```sh
sudo sqlite3 -readonly 'file:/var/backups/allstack/selected.db?immutable=1' 'PRAGMA integrity_check;'
sudo systemctl stop allstack
sudo /opt/allstack/sqlite-backup.sh /var/lib/allstack/server.db /var/backups/allstack/pre-restore
sudo sh -eu -c '
  archive=$(mktemp -d /var/lib/allstack/pre-restore.XXXXXX)
  for file in /var/lib/allstack/server.db /var/lib/allstack/server.db-wal /var/lib/allstack/server.db-shm; do
    if [ -f "$file" ]; then mv "$file" "$archive/"; fi
  done
'
sudo install -o allstack -g allstack -m 0600 /var/backups/allstack/selected.db /var/lib/allstack/server.db
sudo systemctl start allstack
curl -fsS http://127.0.0.1:8080/healthz
```

恢复后抽查课程版本、用户进度、待评审和已生效评级。数据库副本含业务数据和会话摘要，备份的访问权限应与源数据库一致。
