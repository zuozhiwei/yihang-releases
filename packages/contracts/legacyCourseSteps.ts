// Published tutorials and offline caches predate platform blocks. Adapt only
// unchanged, complete lines of the named stock courses for display. Republishing
// them would invalidate the learner's task version, reading progress and checks.
const legacy: Record<string, Record<string, string>> = {
  "file-workspace-lesson": {
    "1. macOS 打开 Finder，Windows 打开文件资源管理器。进入自己有写入权限的“文稿”或“文档”。": ":::macos\n1. 打开“访达”（Finder），按 Shift + Command + O 进入“文稿”。\n:::\n:::windows\n1. 按 Win + E 打开文件资源管理器，进入“文档”。\n:::\n:::other\n1. 打开文件管理器，进入自己有写入权限的练习目录。\n:::",
    "关闭这个窗口，再从“文稿”或“文档”找回 `notes`。向上退一层，能同时看到 `notes` 和 `assets` 就找对了。如果只看到 `file-workspace`，说明还要进入一层。": "关闭这个窗口，重新打开刚才的目录，找回 `notes`。向上退一层，能同时看到 `notes` 和 `assets` 就找对了。如果只看到 `file-workspace`，还要进入一层。"
  },
  "computer-course": {
    "macOS 在 Finder 的“设置 → 高级”中显示所有扩展名。Windows 在文件资源管理器的“查看 → 显示”中显示文件扩展名。文件名最后的 `.txt` 表示它是文本文件。": ":::macos\n打开“访达”（Finder），在菜单栏选“访达 → 设置 → 高级”，勾选“显示所有文件扩展名”。文件名最后的 `.txt` 表示它是文本文件。\n:::\n:::windows\n按 Win + E 打开文件资源管理器，在“查看 → 显示”中勾选“文件扩展名”。文件名最后的 `.txt` 表示它是文本文件。\n:::\n:::other\n在文件管理器的显示选项中开启文件扩展名。文件名最后的 `.txt` 表示它是文本文件。\n:::",
    "1. 打开纯文本编辑器。使用 macOS 文本编辑时，先在“格式”菜单切换为纯文本。Windows 可以用记事本。": ":::macos\n1. 打开“文本编辑”，新建文稿。在“格式”菜单中切换为纯文本，已经是纯文本就跳过。\n:::\n:::windows\n1. 打开“记事本”，新建一个空白文本文件。\n:::\n:::other\n1. 打开纯文本编辑器，新建一个空白文件。\n:::"
  },
  "file-workspace-verify": {
    "如果你正在网页上学习，先注册账号，再在 Mac 桌面学习器登录同一账号，打开这一关。下面的本地验收在桌面学习器里完成。跑完后回到网页，点击“刷新验收结果”即可继续。": "本地验收在桌面学习器中完成。如果正在用网页学习，先注册账号，在桌面学习器登录同一账号并打开本关。验收后回到网页，点击“刷新验收结果”。",
    "看到“本地自测通过”后，记下自己遇到的错误和解决办法。这说明当前电脑上的文件通过了检查。接下来还要推送同一份文件，并把固定版本提交到学徒营。": "本地检查全部通过后，点“去提交”。平台还需要核验你推送的版本。接下来只提交自己练习仓库中的作业文件。"
  },
  "first-github": {
    "先登录自己的 GitHub 账号，进入 [新建仓库](https://github.com/new)，名称填 `computer-lab`，选择公开。保留空仓库，暂不添加 README、许可证或忽略文件。复制页面提供的 HTTPS 仓库地址。公开仓库只放允许公开的练习材料。": "只用自己的 `computer-lab` 练习目录操作，检查里面仅有可以公开的作业。不要在平台源码目录或验收样例目录中初始化仓库。登录自己的 GitHub 账号，进入 [新建仓库](https://github.com/new)，名称填 `computer-lab`，选择公开。暂不添加 README、许可证或忽略文件。复制页面提供的 HTTPS 仓库地址。",
    "安装 [Git](https://git-scm.com/downloads/) 和 [GitHub CLI](https://cli.github.com/)。在编辑器打开 **computer-lab**，再从编辑器打开终端。输入 `git --version` 和 `gh --version`，都能看到版本再继续。输入 `pwd` 核对路径，以 `computer-lab` 结尾即可。": ":::macos\n安装 [Git](https://git-scm.com/downloads/) 和 [GitHub CLI](https://cli.github.com/)。打开“终端”，输入 `cd `（保留空格），从访达把 **computer-lab** 文件夹拖进终端，按回车。输入 `git --version` 和 `gh --version`，看到两个版本再继续。输入 `pwd` 核对路径，以 `computer-lab` 结尾即可。\n:::\n:::windows\n安装 [Git](https://git-scm.com/downloads/) 和 [GitHub CLI](https://cli.github.com/)。在文件资源管理器打开 **computer-lab**，在地址栏输入 `powershell`，按回车。输入 `git --version` 和 `gh --version`，看到两个版本再继续。输入 `pwd` 核对路径，以 `computer-lab` 结尾即可。\n:::\n:::other\n安装 [Git](https://git-scm.com/downloads/) 和 [GitHub CLI](https://cli.github.com/)。在 **computer-lab** 目录打开终端。输入 `git --version` 和 `gh --version`，看到两个版本再继续。输入 `pwd` 核对路径，以 `computer-lab` 结尾即可。\n:::",
    "`commit` 把本次修改保存为一个版本，`push` 把它推送到 GitHub。最后一行输出的 40 位字符是这个版本的完整 SHA。推送失败时，先检查登录和仓库地址，保留本地文件，不要强制覆盖远端。[推送说明](https://docs.github.com/en/migrations/importing-source-code/using-the-command-line-to-import-source-code/adding-locally-hosted-code-to-github)": "`commit` 把修改保存为一个版本，`push` 把它推送到 GitHub。最后用 `git status` 确认没有遗漏的修改。推送失败时，先检查登录和仓库地址，保留本地文件，不要强制覆盖远端。[推送说明](https://docs.github.com/en/migrations/importing-source-code/using-the-command-line-to-import-source-code/adding-locally-hosted-code-to-github)",
    "刷新 GitHub 仓库，确认能打开 `file-workspace/notes/readme.txt`。点开最近一次提交，复制地址栏里包含 `/commit/完整SHA` 的链接。打开“提交与反馈”，粘贴该链接，仓库内目录填 `file-workspace`。也可以使用仓库首页地址加完整 SHA。": "刷新 GitHub，确认本次提交包含 `file-workspace/notes/readme.txt` 和 `assets` 中的资料。在仓库的 Commits 列表点开本次提交，复制地址栏中含 `/commit/` 的完整链接。",
    "在完成说明中写清你改过的错误与复测结果，按实际情况填写 AI 使用说明。提交后看历史记录，核对 SHA。待核验时先确认页面能公开打开，再重试核验。": "在“提交与反馈”粘贴链接，确认目录为 `file-workspace`，点“提交并验收”。桌面学习器也可选“从本地 Git 获取”。本关的两项说明可以留空。核验通过后自动完成，待核验时请稍后重试。",
    "## 4. 根据意见改好再交": "## 4. 修正后提交新版本",
    "先看“提交与反馈”里的评审意见。改完本地文件后重新自测，在同一个终端执行下面三条命令。": "如果核验提示文件缺失或内容不一致，先核对仓库、版本和目录。文件有误时改好后重新验收，在同一终端执行以下三条命令。",
    "复制新提交链接，核对 SHA 已变，写清修改内容后发起新提交。仅网络中断时重试原提交。下一个关卡在 `computer-lab` 里新建同级目录 `archive-exercise`，继续用这个仓库。进入新阶段时再建一个独立仓库。": "复制新提交链接，核对版本已变，发起新提交。网络中断时可重试原提交。下一关在 `computer-lab` 下新建同级目录 `archive-exercise`，继续用这个仓库。进入新阶段时再建独立仓库。"
  },
  "archive-exercise-lesson": {
    "1. 右键单独选中 `exercise.txt`，用系统的压缩功能创建 ZIP。把生成的压缩包改名为 `workshop.zip`，保留原件。": ":::macos\n1. 在访达中只选中 `exercise.txt`，按住 Control 键点按它，选择“压缩”。把压缩包改名为 `workshop.zip`，保留原件。\n:::\n:::windows\n1. 在文件资源管理器中右键点击 `exercise.txt`，压缩为 ZIP 文件，命名为 `workshop.zip`。保留原件。\n:::\n:::other\n1. 只选中 `exercise.txt` 并压缩为 ZIP 文件，命名为 `workshop.zip`。保留原件。\n:::",
    "2. 新建一个空目录 `restored`，选择“解压到”并指定它。如果系统直接解压到当前目录，把压缩包的副本放进 `restored` 后再解压，最后移走副本。": ":::macos\n2. 新建空目录 `restored`，把 `workshop.zip` 的副本放进去，双击副本解压，再移走副本。\n:::\n:::windows\n2. 新建空目录 `restored`。右键点击 `workshop.zip`，选择“全部提取”，把目标设为 `restored`。\n:::\n:::other\n2. 新建空目录 `restored`，将 ZIP 文件解压到这个目录。\n:::",
    "把压缩包、恢复文件和说明一起推送，仓库内目录填 `archive-exercise`。本关由人工评审。收到意见后保留原记录，在新提交中补充修正和复测结果。": "把压缩包、恢复文件和说明一起推送，确认仓库内目录为 `archive-exercise`。在“提交与反馈”粘贴本次提交的链接，点“提交评审”。收到修改意见后用新的提交链接重交。"
  },
  "spring-catalog-lesson": {
    "先确认 `java -version` 能显示 JDK 21。访问 [Spring Initializr](https://start.spring.io/)，选择 Maven、Java、Java 21 和 Spring Web 依赖。把项目名设为 `spring-catalog`，将下载文件解压到本阶段的仓库，确认该目录下能直接看到 `pom.xml` 和 `mvnw`。": "先确认 `java -version` 能显示 JDK 21。访问 [Spring Initializr](https://start.spring.io/)，选择 Maven、Java、Java 21 和 Spring Web 依赖。把项目名设为 `spring-catalog`，将下载文件解压到本阶段的仓库，确认该目录下能直接看到 `pom.xml` 和 Maven 启动脚本。",
    "在项目目录运行 `./mvnw spring-boot:run`，Windows PowerShell 使用 `.\\\\mvnw.cmd spring-boot:run`。首次下载依赖可能需要等待。浏览器打开 `http://127.0.0.1:8091/api/health`，应看到 status 为 ok。": ":::macos\n在项目目录的终端运行 `./mvnw spring-boot:run`。首次下载依赖可能需要等待。浏览器打开 `http://127.0.0.1:8091/api/health`，应看到 status 为 ok。\n:::\n:::windows\n在项目目录的 PowerShell 中运行 `.\\mvnw.cmd spring-boot:run`。首次下载依赖可能需要等待。浏览器打开 `http://127.0.0.1:8091/api/health`，应看到 status 为 ok。\n:::\n:::other\n在项目目录的终端运行 `./mvnw spring-boot:run`。首次下载依赖可能需要等待。浏览器打开 `http://127.0.0.1:8091/api/health`，应看到 status 为 ok。\n:::"
  },
  "workspace-folders-lesson": {
    "在“文稿”或“文档”里新建 `computer-lab`，打开它，建一个 `file-workspace`。进去后，分别建好 `notes` 和 `assets`。缩进相同的两个名字在同一层。": ":::macos\n打开“访达”（Finder），按 Shift + Command + O 进入“文稿”。按 Shift + Command + N 新建 `computer-lab`，打开它，建一个 `file-workspace`。进去后，分别建好 `notes` 和 `assets`。缩进相同的两个名字在同一层。\n:::\n:::windows\n按 Win + E 打开文件资源管理器，进入“文档”。按 Ctrl + Shift + N 新建 `computer-lab`，打开它，建一个 `file-workspace`。进去后，分别建好 `notes` 和 `assets`。缩进相同的两个名字在同一层。\n:::\n:::other\n在文件管理器中选择自己的练习目录。新建 `computer-lab`，打开它，建一个 `file-workspace`。进去后，分别建好 `notes` 和 `assets`。缩进相同的两个名字在同一层。\n:::"
  },
  "first-note-lesson": {
    "在 `file-workspace/notes` 里创建 `readme.txt`。用纯文本编辑器，在第一行只写下面这六个字。": ":::macos\n打开“文本编辑”，新建文稿。在“格式”菜单中切换为纯文本，已经是纯文本就跳过。第一行只写下面这六个字。\n:::\n:::windows\n打开“记事本”，新建一个空白文本文件。第一行只写下面这六个字。\n:::\n:::other\n打开纯文本编辑器，新建一个空白文件。第一行只写下面这六个字。\n:::",
    "选择 **UTF-8** 编码并保存。使用 Mac 的“文本编辑”时，先用“格式”菜单转换成纯文本。": "选择 **UTF-8** 编码，将文件保存为 `file-workspace/notes/readme.txt`。"
  },
  "fix-extension-lesson": {
    "1. 让文件管理器显示所有扩展名。Mac 可在 Finder 的设置中找“高级”，Windows 可在资源管理器的“查看”中找文件扩展名。": ":::macos\n1. 打开“访达”（Finder），在菜单栏选“访达 → 设置 → 高级”，勾选“显示所有文件扩展名”。\n:::\n:::windows\n1. 按 Win + E 打开文件资源管理器，在“查看 → 显示”中勾选“文件扩展名”。\n:::\n:::other\n1. 在文件管理器的显示选项中开启文件扩展名。\n:::"
  },
  "zip-practice-lesson": {
    "1. 只选中这个文件，右键压缩为 ZIP，命名为 `workshop.zip`。保留原文件。": ":::macos\n1. 在访达中只选中 `exercise.txt`，按住 Control 键点按它，选择“压缩”。把压缩包改名为 `workshop.zip`，保留原件。\n:::\n:::windows\n1. 在文件资源管理器中右键点击 `exercise.txt`，压缩为 ZIP 文件，命名为 `workshop.zip`。保留原件。\n:::\n:::other\n1. 只选中 `exercise.txt` 并压缩为 ZIP 文件，命名为 `workshop.zip`。保留原件。\n:::",
    "2. 在原目录外建一个空文件夹，把压缩包的副本放进去，解压一次。": ":::macos\n2. 在原目录外建一个空文件夹，把压缩包的副本放进去，双击副本解压。\n:::\n:::windows\n2. 在原目录外建一个空文件夹，右键点击压缩包，选择“全部提取”，指定这个新文件夹。\n:::\n:::other\n2. 在原目录外建一个空文件夹，把压缩包解压到该文件夹。\n:::"
  }
}

const oldCommitExample = "```sh\ngit commit -m \"整理学习目录并写下第一份笔记\"\ngit remote add origin https://github.com/YOUR-NAME/computer-lab.git\ngit push -u origin main\ngit rev-parse HEAD\n```"

export function adaptLegacyCourse(body: string, id?: string) {
  if (!id || !Object.hasOwn(legacy, id)) return body
  const replacements = legacy[id]
  const adapted = body.split(/\r?\n/).map(line => Object.hasOwn(replacements, line) ? replacements[line] : line).join('\n')
  return id === 'first-github'
    ? adapted.replace(oldCommitExample, oldCommitExample.replace('git rev-parse HEAD', 'git status'))
    : adapted
}
