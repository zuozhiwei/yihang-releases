# 一行 · HTTP API

本地根地址为 `http://127.0.0.1:8080`。除学生网页、健康检查、公开课程同步和游客、注册、登录外，请求使用 `Authorization: Bearer <token>`。带请求体的接口使用 UTF-8 JSON。详情中的时间使用 UTC 格式。分页列表返回 `{"items":[]}`，使用 `limit`（默认 30，最大 100）和 `offset`（默认 0）。个人进度、自测摘要、公开课程同步和单条记录的组成数据按各自契约返回。

失败响应包含 `code` 和可显示给学生的中文 `message`。

| HTTP | code | 处理 |
| --- | --- | --- |
| 400 | `INVALID_INPUT` | 修改请求 |
| 400 | `GUEST_SESSION_EXPIRED` | 游客凭证失效。先保留本地草稿，去掉 `guestToken` 后重试注册或登录。此前的游客云端记录无法凭失效令牌认领 |
| 401 | `AUTH_REQUIRED`、`INVALID_CREDENTIALS` | 登录或创建游客身份 |
| 403 | `FORBIDDEN`、`VERIFIED_GITHUB_REQUIRED` | 根据提示申请授权或先绑定 GitHub |
| 404 | `NOT_FOUND` | 检查记录 ID |
| 409 | `MENTOR_XP_REQUIRED` | 师父的云端 XP 必须高于徒弟，刷新候选人或处理待确认请求 |
| 409 | `CONFLICT` | 刷新相关记录并检查状态或幂等键 |
| 409 | `CONTENT_RESYNC_REQUIRED` | 清理公共课程缓存并从版本 0 重取 |
| 409 | `SELF_TEST_OUTDATED` | 新提交引用了过期的自动任务或验收规则。同步后重新进入关卡，运行本地验收并新建提交请求 |
| 409 | `SELF_TEST_FAILED` | 同一账号、同一关卡和规则版本的最新云端摘要显示自测失败。请在桌面端重新验收并同步结果 |
| 410 | `DEVICE_EXPIRED` | 重新发起 GitHub 设备授权 |
| 413 | `PAYLOAD_TOO_LARGE` | 缩小请求。提交摘要最多 24 KiB，课程导入最多 4 MiB |
| 422 | `GITHUB_METADATA_INVALID`、`GITHUB_DIRECTORY_NOT_FOUND`、`GITHUB_PUBLIC_REPO_REQUIRED`、`RATING_QUALIFICATION_REQUIRED` | 按提示检查提交证据或评审资格 |
| 429 | `RATE_LIMITED`、`DEVICE_WAIT` | 按 `Retry-After` 等待 |
| 429 | `REPLAY_BUSY` | 复验队列已满，等已有作业完成后再提交或重试 |
| 503 | `GITHUB_NOT_CONFIGURED`、`GITHUB_VERIFICATION_PENDING` | 查看外部配置或重试 |

## 开班时的请求配额

限流按单个 API 进程的一分钟窗口计算。收到 `429 RATE_LIMITED` 时，按响应头 `Retry-After` 给出的秒数等待。配置 `APP_TRUST_PROXY=1` 且请求来自本机回环地址时，服务端采用代理传入的有效 `X-Real-IP`。

| 计数范围 | 每分钟请求数 |
| --- | --- |
| 同一出口 IP | 游客 120、注册 120、登录 180，各自计数 |
| 同一出口 IP 和用户名（忽略大小写） | 格式有效的注册和登录合计 20，成功请求也计入 |
| 同一用户 ID，跨会话合计 | 作品提交与重试核验共 24，申请师徒与加入组织共 24，GitHub 设备授权与轮询共 30 |
| 同一用户 ID，分别计数 | 搜索师徒候选人 90，合并游客 20，发送留言 30，写入阅读进度 120，上传自测摘要 60 |

## 学生网页、内容与健康状态

| 方法和路径 | 请求和响应 |
| --- | --- |
| `GET /learn/` | 200，学生网页。静态资源位于 `/learn/assets/` |
| `GET /healthz` | 数据库可访问时 200，响应 `{status:"ok"}` |
| `GET /api/content/sync?sinceVersion=0` | 200，返回 `{schemaVersion,fromVersion,toVersion,upserts,deletedIds}` |

在仓库根目录运行 `npm --prefix apps/desktop/frontend run build:student`，再启动 API。服务启动时检查 `APP_STUDENT_DIR` 指向的目录（默认 `apps/desktop/frontend/student-dist`），其中有 `index.html` 才会挂载学生网页。网页通过同源 `/api/` 请求云端。桌面应用的 `/_apprentice` 本机接口仅供桌面学习器使用。

`upserts` 按 `stages`、`courses`、`tasks`、`projects` 分组，值为完整记录数组。各记录以稳定的 `id` 标识，使用 `order` 排序；`deletedIds` 以同样的分组给出 ID 数组。客户端可从任意有效的较旧版本直接读取最新状态。无更新时版本相同，分组映射为空。首次请求返回当前全部公开内容。请求可通过 `Accept-Encoding: gzip` 接收压缩响应。

内容协议 v2 的学习目录为学习阶段 → 关卡 → 课程。关卡使用 `stageId` 隶属阶段，课程使用 `taskId` 隶属关卡，课程的 `stageId` 与所属关卡一致。项目保留独立入口。公开批次分开返回关卡与课程，提交详情的固定关卡快照在 `tutorials` 中保存当时的课程内容。升级前的历史快照仍可含原 `courseId`。

## 桌面安装包

- `GET /api/releases` 返回 `items`，每个平台至多一个当前版本，包含 `platform`、`version`、`filename`、`size`、`sha256`、`signature`、`notes` 和 `url` 等字段。GitHub 记录的 `github` 为真，链接由固定仓库、标签和平台生成。`localCopy` 为真时另有本站文件。客户端带 `delivery=github`，Beta 另带 `channel=all`。仅传 `channel=all` 时兼容旧版同站更新。
- `POST /api/admin/releases/github/import` 接收 `{"tag":"v26.12.30-beta.1"}`，返回 200 和四个已验签的平台记录（`windows-x64`、`windows-x64-portable`、`macos-arm64`、`macos-x64`）。旧版 `26.12.25-beta.1` 和 `26.12.25-beta.2` 仅含前三项。仅导入，不切换首页。同版本不同文件、签名错误或附件缺失返回 409，读取 GitHub 失败返回 502。
- `POST /api/admin/releases/github/publish` 接收相同参数，复核远端摘要后用一个事务发布该标签包含的全部平台，成功返回 204。也可对单条记录使用 `POST /api/admin/releases/{id}/publish` 或 `unpublish`。下架和删除本站记录都不会移除 GitHub 附件。
- `GET /api/admin/releases` 返回全部记录。`POST /api/admin/releases` 保留本站签名文件上传能力。管理员接口均要求管理员登录。详见[发布与回滚](../../docs/DEPLOYMENT.md#github-releases-发布与回滚)。

## 账号、进度和 GitHub 身份

| 方法和路径 | 请求 | 响应 |
| --- | --- | --- |
| `POST /api/auth/guest` | 空体或 `{}` | 201 `{token,user}` |
| `POST /api/auth/register` | `{username,password,guestToken?}` | 201 `{token,user}` |
| `POST /api/auth/login` | `{username,password,guestToken?}` | 200 `{token,user}` |
| `POST /api/auth/merge` | 注册账号令牌和 `{guestToken}` | 200 与 `/api/me` 同结构 |
| `POST /api/auth/logout` | 无请求体 | 204 |
| `GET /api/me` | — | 200 当前账号、个人进度、已完成任务和能力维度 |
| `POST /api/progress/{taskId}` | `{taskVersion,completed?}` | 200 `{taskId,taskVersion,updatedAt,tutorialCompletedAt}` |
| `GET /api/me/reading/{taskId}` | — | 200 当前公开版本的 `{taskVersion,courseId,read:[...]}` |
| `PUT /api/me/reading/{taskId}` | `{taskVersion,courseId,read:[...]}` | 200 合并后的阅读状态 |
| `GET /api/me/checks` | — | 200 `{items:[{taskId,report,createdAt}]}`，返回本人当前公开版本的全部最新自测摘要，不分页 |
| `PUT /api/me/checks/{taskId}` | `{taskVersion,ruleVersion,status,worktreeDigest?,results:[{caseId,status}]}` | 204，替换本人该任务的自测摘要。本地实操通过后同时记通关 |
| `POST /api/github/device` | 无请求体 | 201 `{id,userCode,verificationUri,expiresIn,interval}` |
| `POST /api/github/device/{id}` | 无请求体 | 202 `{status:"pending",interval}` 或 200 `{status:"verified",githubLogin}` |

`user` 含 `id`、`username`、`role`、`xp`、`githubStatus`、可选的 `githubLogin`。角色为 `guest`、`student`、`mentor`、`admin`。历史值 `mentor` 在界面显示为「教师」，授予管理组织与发布实战任务的权限。个人师徒关系独立维护。身份状态为 `not_configured`、`unverified`、`verified`。访问令牌只在创建、注册和登录响应中返回。游客会话有效期 365 天，注册账号会话有效期 30 天。注册和登录可同时携带 `guestToken` 认领记录。合并时同版本已读课程取并集，同一关卡保留更新时间较新的自测摘要，首读和首通 XP 分别去重。对同一目标账号重复认领可安全重试。

`/api/me` 在账号字段上附加 `completion:[{taskId,taskVersion,completedAt}]`、`progress:[{taskId,taskVersion,updatedAt,tutorialCompletedAt}]` 和 `abilities:[{dimension,level,roundId?,earnedAt?,rubricVersion?,submissionId?,evidence?}]`。教学页面传 `completed:true` 明确标记读完教程，可领取任务配置的首读奖励，自动验收及人工任务通过另有首通奖励。能力未评估时 `level` 为 `null`。

阅读位置按用户、关卡和关卡版本保存。`courseId` 是上次选中的课程，首次读取为空字符串。`read` 是本版本已读课程 ID 数组，写入时仅追加，省略已读项不会取消其状态。书签和已读项必须属于本关，已读项不能重复。完成全部课程后，客户端另向 `/api/progress/{taskId}` 上报整关已读。若当前版本仍有未读课程，服务端返回 `409 CONFLICT`，不发阅读奖励。统计已通过关卡时，对 `completion` 按 `taskId` 去重并与当前公开关卡取交集。

自测摘要同步用例编号、状态、任务和规则版本。含自动用例的普通作业以及含动态用例的专项评级通过后还需提供 `worktreeDigest`，格式为 64 位小写十六进制。上传时至少提供一条有效结果，最多 40 条。服务端校验编号和状态，全部用例齐全且通过才将 `report.status` 记为 `passed`，其余有效摘要记为 `assertion_failed`。完整日志、连接信息和本机路径留在桌面端。本地实操和在线作品的记录方式如下。

- `evaluation=local` 只用于学习关卡，至少一条用例。通过时必须携带有效的 `worktreeDigest`。服务端在一次事务内保存报告、学习进度和当前版本的完成记录，并按任务 ID 发一次首通 XP。重复验收或合并游客进度不会重复计奖。后续失败只更新最近报告。班级任务显示 `completed`，没有作品编号。客户端同步后刷新 `GET /api/me`。此模式信任客户端报告，适合入门练习，不生成百分制成绩、仓库绑定或正式评级证据。
- 在线作业的摘要用于跨端衔接和正式提交核对，仍须通过作品验收才能获得首通奖励。

写入阅读进度或自测摘要时遇到版本不符，返回 `409 CONFLICT`，请先同步课程。

发起 GitHub 设备授权后，展示设备码并引导用户打开 GitHub 页面；按 `interval` 查询，单位为秒。用户授予 GitHub 权限后服务端只保留 GitHub 账号 ID 和名称。生产公共仓库核验另可配置只读服务令牌。没有授权应用配置时公开链接提交仍可用。

## 仓库、作品和普通评审

| 方法和路径 | 请求 | 响应 |
| --- | --- | --- |
| `GET /api/repositories/{scope}/{id}` | `scope` 为 `stage` 或 `project` | 200 `{scope,id,repository,directory}` |
| `PUT /api/repositories/{scope}/{id}` | `{repository,directory?,previousRepository?}` | 200 关联记录。更换时可带原仓库地址，若已变更返回 409。历史提交不变。 |
| `POST /api/submissions` | `{taskId,taskVersion,repository,commitSha?,directory,notes,aiNotes,idempotencyKey,selfTest?}` | 201 新建，200 同项重试，202 待 GitHub 核验或隔离复验 |
| `GET /api/submissions?taskId=` | 可选任务筛选 | 200 本人的提交列表 |
| `GET /api/submissions/{id}` | — | 200 提交详情。本人尚未申请的专项作品在合格评审人不足时带 `ratingBlocked:true`。 |
| `POST /api/submissions/{id}/verify` | 本人操作，无请求体 | 200 当前提交或重新排队的记录，同步核验暂不可用时 503 |
| `GET /api/reviews` | 分页，可传 `focus` 将指定提交排在最前 | 200 当前分配给本人的普通任务提交，指定 ID 不扩大权限 |
| `POST /api/submissions/{id}/review` | `{decision:"passed"\|"changes_requested",feedback,scores:{functionality?,quality,standards,understanding}}` | 200 `{reviewerId,reviewer,decision,feedback,createdAt,grade}` |
| `GET /api/submissions/{id}/comments` | 分页 | 200 留言列表 |
| `POST /api/submissions/{id}/comments` | `{body,idempotencyKey}` | 201 `{id,userId,username,body,createdAt}` |

即时练习和本地实操均不接受 `POST /api/submissions`。在线作品提交的 `repository` 接受 GitHub 公开仓库首页、完整提交链接或 PR 链接。仓库首页需配合完整 40 位 `commitSha`。PR 会解析到头仓库的固定 SHA，并分别保存 PR 来源仓库标识。GitHub 暂时不可访问时，可持久保存具有固定 SHA 的普通链接并返回 `verification_pending`。PR 须先成功确认头版本，再进入平台提交历史。目录为仓库相对路径，空字符串或 `.` 表示项目在仓库根目录。首次成功的提交可以创建仓库关联。后续任务在相同阶段使用同一仓库，任务目录取各自课程配置。

有自动用例的普通作业和含动态用例的专项评级需在 `selfTest` 中提交验收证据 `{taskVersion,ruleVersion,status,worktreeDigest,results:[{caseId,status}]}`。要求当前版本的全部声明用例均为 `passed`。服务器核对仓库、固定提交与指定子目录中的文件，并重跑文件类用例及适用的动态用例。全部核验通过后，普通自动任务为 `passed`，人工任务进入 `pending_review`，专项作品进入 `rating_pending`。人工评审还可生成 `changes_requested`。作品的 `repositoryId`、`repository`、`commitSha`、`directory`、`sourceUrl`、可选的 `prUrl` 和 `prRepositoryId` 记录版本证据。详情中的 `snapshot` 包含历史任务正文、接口契约、规则与评分标准，以及分别锁定的 `taskVersion`、`ruleVersion` 和 `rubricVersion`。普通评审意见在详情的 `review` 中返回。

普通人工及混合评分任务核验完成后按以下优先级分配，`reviewSource` 表示当前分配来源。所有路径都禁止自评，游客和已合并账号不能参与。

1. `mentor` 分给所有已确认且通过该关卡相同 `taskVersion` 的师父。无需保持 XP 领先。
2. `peer` 分给一位通过相同版本、云端 XP 严格更高的同学。已有合格人选时保持原分配。新分配将全站默认评审人留到最后一步，优先选择待评任务较少的人，再按 XP 差距、通关时间和用户 ID 排序。
3. `course` 分给管理员明确授权该关卡的课程评审人。授权按任务 ID 覆盖各版本，允许首份作业在无人通关时得到评审。
4. 前三步均无合适人选时，分给全站默认评审人。此类任务也返回 `course`，适用于所有关卡及其历史和后续版本。默认评审人若为合格师父，仍按第一步处理。没有配置或本人是提交者且无其他人选时，保留待分配提示并通知管理员。

待评列表、人工提交详情、留言和组织中的作品入口都按当前分配判断权限。作者、已完成本次评审的账号和管理员保留相应查阅权限。提交评分时再次核对资格，一份提交只能保存一份评审，重复提交相同结果可安全重试。平台角色和专项评级资格不会直接授予普通作业评分权。

普通作业的列表、详情和评审结果使用 [grade 字段](grades.ts)。自动通过为 `{automatic:100,total:100}`。有自动用例的人工待审作品为 `{automatic:60}`，无自动用例则为 `{automatic:0}`。待核验、专项评级和未启用评分时已经结案的作业省略 `grade`。升级前的待审作品须逐项人工评分。

评审人填写整数分数。功能正确性 `functionality` 在无自动得分时必填，范围 0–60，已获 60 分时禁止填写。代码质量 `quality` 为 0–20，规范与可维护性 `standards` 和独立完成与理解 `understanding` 各为 0–10。两种结论均须完整评分并提供反馈。服务端在 `grade` 中返回各分项和计算后的 `total`。通关取决于评审结论，XP 按首次通过奖励计算。原评审人可原样重试，变更得分、结论或反馈返回 409。

需要自测的作品在初次提交和待核验重试时，服务端检查当前任务版本和最新云端摘要。缺失或不一致返回 `409 SELF_TEST_UNBOUND`，最近失败返回 `409 SELF_TEST_FAILED`，过期返回 `409 SELF_TEST_OUTDATED`。纯文件作业同步核验时，远端文件规则不满足返回 `422 REMOTE_CHECK_FAILED`，目录文件或内容有变化返回 `422 WORKTREE_MISMATCH`，不计分也不发 XP。

`internal/worktree` 将目录中的相对路径、字节数和 Git blob 编号按路径排序，用 SHA-256 计算摘要。未跟踪文件也参与。自动忽略 Git 元数据、依赖目录 `node_modules`、`.idea`、`.vscode`、`__pycache__` 和系统缩略文件。保留 `.gitkeep`，空目录不计入。每个文件至多 20 MiB，作品至多 100 MiB、5000 个文件、32 级目录。拒绝符号链接、子模块和被截断的树。纯文件检查只按固定对象编号读取规则要求的小文件。容器复验会下载该目录中所有计入摘要的文件，额外限制为至多 128 个不同的 Git 文件对象，展开后总计不超过 40 MiB。

有 `browser`、`http` 或 `database` 用例的[动态作业](../../docs/ISOLATED_REPLAY.md)新建成功后返回 HTTP 202，提交对象含 `replay:{state,mode?,message,cases?:[{caseId,status}]}`。每人最多 2 份、全站最多 32 份排队或运行中的作业。可按提交 ID 获取最新结果。

MySQL 关的 `replay.mode` 为 `student_mysql`。桌面端使用本机只读连接，内置借阅关还会检查学生的 `queries.sql`。连接信息和查询结果不随摘要上传。为避免误用旧验收，`worktreeDigest` 使用 SHA-256 对 `student-mysql-readonly-v1`、一个零字节和原目录摘要的小写十六进制字符串依次计算。服务端比对版本、摘要和规则要求的文件并静态核验借阅关脚本，不连接数据库，不生成容器运行用例。此模式下 `passed` 表示自测与提交核验通过，不能据此推断服务器独立执行过 SQL。

| `replay.state` | 提交 `status` | 处理 |
| --- | --- | --- |
| `queued`、`running` | `verification_pending` | 暂不计分。重复核验不创建第二个任务。 |
| `unavailable` | `verification_pending` | 环境恢复后，提交者用原 ID 调用 `/verify`，沿用固定仓库和 SHA。 |
| `failed` | `changes_requested` | 版本差异、远端文件或动态检查未通过。省略 `grade`，修改后需重新提交。 |
| `passed` | 按任务进入 `passed`、`pending_review` 或 `rating_pending` | 按原流程计分或进入评审。后续人工评审可改变提交状态。 |

已保存的历史提交可用相同幂等键和原始请求重试，仍返回原记录。未找到合格评审的人工待审作品在列表和详情返回 `needsReviewer:true`。平台会收到 `review_unassigned` 提醒。通关、XP 变动、师徒关系或评审权限变化时，待评作品会重新匹配，合格者收到 `review_requested` 通知，学生无需重交。

专项作品在创建评级轮次后附加 `ratingId` 与 `ratingStatus`。界面优先展示 `ratingStatus`，只有尚未申请评级时才把 `status:"rating_pending"` 显示为待申请。

## 专项评级

| 方法和路径 | 请求 | 响应 |
| --- | --- | --- |
| `POST /api/ratings` | `{submissionId}` | 201 评级轮次，对同一提交重复调用取得同一轮。新申请按作品快照排除本人后，合格人数不足返回 409 `RATING_NOT_READY`，保留作品。 |
| `GET /api/ratings` | 分页 | 200 本人和分配给本人的评级，管理员可查看全部 |
| `GET /api/ratings/{id}` | — | 200 轮次、固定快照、已公开的评价和结果 |
| `POST /api/ratings/{id}/score` | `{evidence,scores}` | 200 已记录的轮次状态 |
| `POST /api/admin/ratings/{id}/assign` | `{reviewerIds:[...]}` | 200 分配后的轮次 |
| `POST /api/admin/ratings/{id}/resolve` | `{reason,evidence,scores}` | 200 复核后的轮次 |
| `POST /api/admin/ratings/{id}/revoke` | `{dimension,reason}` | 204 |

轮次状态为 `awaiting_assignment`、`collecting`、`needs_review`、`effective`、`not_passed`、`revoked`。响应字段含 `id`、`submissionId`、`taskId`、`userId`、`status`、`requiredCount`、`receivedCount`、`createdAt`、`assigned` 和可选的 `resolution`。详情附上固定课程 `snapshot`，管理员能读取 `reviewerIds`。待分配或收集期间，管理员还可读取 `candidates:[{id,username}]`，仅含具备快照所需全部资格且非申请人的候选者，空列表时可省略。

专项项目要求 `kind` 和 `evaluation` 同为 `rating`，并提供评分标准。收集期间管理员可提交更新后的完整评审名单，保留已评分者，替换尚未评分的人员。每位新评审者须具备项目所有维度的资格。至少一个维度获得有效等级时，轮次显示为 `effective`。判断具体能力需查看每个维度的结论和撤销标记。全部已授等级被撤销后，轮次展示为 `revoked`，仍可查原有证据和评价。

每份意见的 `evidence` 需要说明检出、复跑或答辩，`scores` 逐项填写 `{dimension,level,conclusion,requiredMet,evidence,issues}`。通过使用 `passed`、1 至 5 级建议，并提供必达项与证据。未通过使用 `not_passed`、`level:null` 和改进建议，未覆盖使用 `not_evaluated`、`level:null` 和未覆盖原因。答辩和协作记录用固定提交中的资料路径或可访问证据引用。评审人数默认三名。部署时可以设置 `APP_RATING_REVIEWERS` 为 3 至 9 之间的奇数，新轮次各自固定人数。不同领域的资格通过管理员授权。

全部意见收齐前，详情只返回请求者自己的意见。收齐后，`reviews` 每项包含 `reviewerId`、`scores`、`evidence`、`createdAt`。评分锁定，已评分的评审不能被替换。分差至少两级或结论分歧进入复核，管理员录入复核理由和附加证据。发布后的 `results` 包含 `dimension`、`level`、`conclusion`、`evidence`、`earnedAt`、`revokedAt` 和 `revokedReason`。撤销保留历史，个人能力重新取得仍生效的最高等级。

## 师徒、组织和通知

| 方法和路径 | 请求 | 响应 |
| --- | --- | --- |
| `GET /api/mentors/graduations` | 分页 | 200 `{items:[{id,studentId,mentorId,studentName,mentorName,studentXP,mentorXP,graduatedAt}],hasMore}`，仅本人参与的出师记录 |
| `GET /api/mentors/candidates` | 可传 `q`、`student=true`、`limit`（最多 10）和 `offset` | 200 `{items:[{id,username,xp}],myXP,hasMore}` |
| `GET /api/mentors` | 分页，`active=1` 仅返回待确认和已确认关系 | 200 `{items:[{id,username,xp,studentId,mentorId,requestedBy,status}]}`，前三个字段指对方 |
| `POST /api/mentors` | `{userId,student?}`，兼容旧版的精确 `username` | 201 `{id,username,xp,studentId,mentorId,requestedBy,status}` |
| `PATCH /api/mentors/{id}` | 与另一方用户 ID 配合 `{status:"confirmed"\|"ended"}` | 200 `{status}` |
| `GET /api/organizations` | 分页 | 200 参与的组织，管理员可查看全部 |
| `POST /api/organizations` | `{kind:"class"\|"group",title,projectId?,notes?}` | 201 组织记录 |
| `POST /api/organizations/join` | `{inviteCode}` | 200 组织记录 |
| `GET /api/organizations/{id}` | 分页，可传 `memberOffset`、`assignmentOffset`，管理者可传 `taskId` | 200 组织记录和 `members`、`assignments`、`memberCount`、`assignmentCount`、`canManage` |
| `PUT /api/organizations/{id}/assignments/{taskId}` | 无请求体 | 200 `{taskId,taskVersion}` |
| `PUT /api/organizations/{id}/members/{userId}` | `{role:"member"\|"leader",duty}` | 204 |
| `GET /api/notifications` | 分页 | 200 通知列表 |
| `PATCH /api/notifications/{id}` | 无请求体 | 204 标记已读 |

任意注册用户都可以同时拥有多位师父和多位徒弟。默认搜索 XP 更高的同学拜师，`student=true` 搜索 XP 更低的同学收徒，提交时沿用该方向。空搜索列出符合条件的人选。输入用户名后按字面匹配，不区分大小写，优先精确匹配和前缀匹配，再按 XP 差距排序。排除自己、游客、已合并账号、同分者和双方已有待处理或已确认关系的同学。

发起和确认时分别以云端经验账本为准，师父 XP 必须严格高于徒弟。重复发送同一申请不会重复通知。仅接收方可以确认，发起方可撤回，接收方可拒绝。确认后任一方可解除这一段关系，其他关系与学习记录保留。教师权限变化不会自动解除。徒弟的云端 XP 追平或超过师父，且师父掌握的关卡不再有徒弟尚未掌握的内容时，系统自动出师。按当前在架关卡和普通项目的通关版本检查，同时覆盖徒弟仍在等待人工评审的历史版本。徒弟已通过更新版本可视为掌握旧版本。每次出师单独归档，当前关系转为 `ended`，双方收到 `mentor_graduated` 消息。已解除的双方可根据最新 XP 重新申请。

组织记录含 `id`、`ownerId`、`ownerName`、`kind`、`title`、`role`、可选的 `projectId` 和 `notes`。创建者可查看 `inviteCode`。组织成员含 `userId`、`username`、`role` 和 `duty`。管理员和拥有教师角色的创建者可以管理组织。组长 `leader` 记录分工，管理权限仍由创建者和管理员持有。

详情中的成员和作业使用相同的 `limit`，偏移量分别为 `memberOffset` 和 `assignmentOffset`，缺省沿用 `offset`。管理者可见本人作为师父时的 `mentorStatus`、`requestedBy`。双向关系以 `GET /api/mentors?active=1` 为准。例如 `GET /api/organizations/{id}?taskId=archive-exercise&limit=20&memberOffset=20&assignmentOffset=0` 查看成员第二页、作业第一页和指定作业进度。普通成员查询他人进度会收到 403。

每条 `assignments` 保存 `taskId` 和布置时的 `taskVersion`。查询已布置作业时，成员的 `workStatus` 显示 `not_started`、`in_progress` 或作品、评级状态。按学生与任务匹配布置版本及更新版本，优先显示最高版本的最近提交。已提交时 `workVersion` 为作品版本。对人工任务，管理员、已获分配或已经批改该作业的管理者可在组织详情中看到 `submissionId`。同一份个人作品可计入多个组织的同一任务进度。

通知含 `id`、`kind`、`message`、`readAt`、`createdAt`、可选的 `submissionId`、`taskId` 和 `organizationId`。首次布置或更新任务版本时，已加入的成员收到带任务名称和 ID 的 `assignment` 通知。之后加入的成员会补收仍公开的任务。重复加入和重复布置同一版本均不会重复发通知。

## 小组任务

仅限非游客账号。字段定义和表单示例见 [jobs.ts](jobs.ts)。任务通知为 `kind=job`，可用 `jobId` 打开详情。解除认领后旧通知不再提供跳转。

| 方法和路径 | 请求 | 响应 |
| --- | --- | --- |
| `GET /api/jobs` | 分页，可传 `groupId` 及 `scope`，默认 all | 200 `{items: JobSummary[], total}` |
| `GET /api/jobs/{id}` | 无 | 200 `Job`，含允许的 `actions`、当前成员、历次交付和本轮动态 |
| `POST /api/jobs` | 教师或管理员提交 `JobPublish` | 201 `Job`，初始状态 open |
| `POST /api/jobs/{id}/{action}` | `revision` 与对应 `JobActions[action]` 的字段同级 | 200 更新后的 `Job` |

`scope` 支持 all、open、mine（所在小组）、published（本人发布）、review（本人待验收）、settlement（本人未结清）。公开任务对已登录的非游客可见。认领后，仅小组、发布人和管理员能查看。截止后不能再认领，已认领的仍可交付。预算及每人份额以整数分表示，0 表示练习，不产生资金交易。

| 操作 | 限制和状态 |
| --- | --- |
| `claim` | 指定小组的现任组长认领，发布人不能认领自己的任务。进入 planning。 |
| `plan`、`confirm` | 负责人分配含自己在内的 2 至 30 人，覆盖所有里程碑，份额合计等于预算。成员逐人确认后进入 working。首次交付前重排会重置确认和贡献。 |
| `contribute`、`comment` | 每人维护本人的贡献说明和 HTTPS 链接。认领后可围绕任务留言，结束后只读。 |
| `deliver` | 全员提交贡献后由负责组长交付。核验固定版本后进入 submitted。快照记录仓库 ID、规范地址、完整 SHA、成员分工与证据、交付说明和复跑步骤。 |
| `review` | 仅发布人可对当前待验收版本提交一次结论。须确认复跑、逐项给出布尔值和反馈、填写总评。全部通过进入 accepted，否则进入 changes_requested。修改后用新 SHA 再交。 |
| `takeover`、`release`、`cancel` | 原负责人失去组长身份时，新组长可接管，有过交付时须在原分工名单中。首次交付前发布人或负责人可解除认领，隔离原组讨论与证据。发布人可撤回未认领任务。 |

例如认领时向 `/api/jobs/{id}/claim` 发送 `{"revision":1,"groupId":"小组ID"}`。每次变更均须使用刚读取的 revision。遇到 409 先刷新并核对更新，不自动覆盖分工或验收结果。固定版本不存在时返回 422。GitHub 临时不可用时返回 503 和 `GITHUB_VERIFICATION_PENDING`，保留当前任务状态，稍后重试。核验期间若角色或进度变化，提交前会重新校验。验收与个人 XP、专项评级独立。

## 线下报酬结算

任务状态保持 `accepted`。验收事务按通过版本中的成员及份额生成应付清单。预算为零时不生成清单，份额为零的成员无需确认。旧任务升级时按相同规则生成清单，不推断既往收付款情况。只记录线下全额付款，不发起转账。

- `GET /api/jobs?scope=settlement` 返回本人发布且尚未全员确认的任务，以及本人有正额份额且尚未确认的任务。已确认的成员可从全部任务回看。
- 列表与详情的可选字段 `settlement` 含状态、人数、已登记金额及已确认金额。状态按优先级依次为 `disputed`、`pending`、`recorded`、`settled`。已登记金额包括已确认金额，不包括有异议的登记或历史轮次。
- 详情的 `payouts` 仅向发布人返回全部明细，其他登录成员仅见自己的份额和记录。管理员身份不额外授予查看付款明细的权限。每笔的 `history` 保留历次登记、回应时间和异议原因。付款相关动作仅通知对方，不写入小组公共动态。审计不含付款备注或异议正文。
- 请求仍用 `POST /api/jobs/{id}/{action}`。以下字段与 `revision` 放在同一对象，金额为整数分。所有操作以服务端的状态、角色及最新轮次为准，过期请求需刷新后重新核对。

| 操作 | 请求字段 | 结果 |
| --- | --- | --- |
| `record_payment` | `userId, amountFen, method, paidAt, note?` | 发布人登记或在异议后更正。金额必须等于锁定份额。方式为 bank、wechat、alipay、cash 或 other。时间为不晚于当前时间的 RFC3339，备注最多 200 字。 |
| `confirm_receipt` | `attempt, amountFen` | 收款人核对当前轮次和金额后确认。本笔锁定，全员确认才结清。 |
| `dispute_payment` | `attempt, reason` | 收款人对当前登记提出异议，说明 1 至 500 字。发布人核对后新增一轮登记，旧轮次不可再确认。 |

详见[契约类型](jobs.ts)及[结算演练](../../docs/student-journey/phase3/README.md)。

## 发布前推荐组队

字段与八个能力标识见 [jobMatch.ts](jobMatch.ts)。仅管理员和教师可用，未登录返回 401，其他角色返回 403。

| 方法和路径 | 请求 | 响应 |
| --- | --- | --- |
| `GET /api/job-matching/organizations` | 无 | 200 `{items: JobMatchOrganization[]}`，仅 id、title、kind |
| `POST /api/job-matching` | `JobMatchRequest`，1 至 8 个完整里程碑，标题和描述可为空。可选已发布项目 projectId、候选范围 organizationId 和含组长的 teamSize，默认 3，取值 2 至 30。 | 200 `JobMatch`，包含需求来源、逐项能力缺口、组长、组员、候补及共同可认领小组 |

发布和预览均接受 `milestones[].skills`，非空时覆盖自动识别。未知或重复能力返回 400。正式发布沿用 `POST /api/jobs`，里程碑以外的预览选项和建议名单不应传入。示例预览请求如下。

```json
{
  "title": "图书查询增加库存筛选",
  "description": "核对页面、接口和回归测试",
  "teamSize": 2,
  "milestones": [
    {"title": "筛选页", "criteria": "切换筛选时回到第一页", "skills": ["frontend"]},
    {"title": "接口测试", "criteria": "用例覆盖库存为零和分页边界"}
  ]
}
```

`leader` 可为 null，此时保留一个空席。`milestones` 下标从 0 开始，表示该人至少符合其中一项要求。`requirements[].missingSkills` 按建议名单计算，不计候补。无法识别需求时 source 为 unknown，不能将空数组解释成已覆盖。`readyGroup` 只在组长可认领且所有建议成员在同一小组、至少有一名组员时给出。

管理员可选全部组织。教师可选自己管理的组织，默认范围含这些组织的学生及已确认的徒弟。不可选或未知组织返回 403。教师的匹配不读取个人项目，仅使用可见的团队经历和正式能力等级。预览只读，不保存推荐、不分配、不限制认领。详见[演练与选人依据](../../docs/student-journey/phase5/README.md)。

## 组队邀请

沿用 `POST /api/jobs/{id}/{action}`。所有命令携带 `revision`，成功返回最新的 `Job`。动作以返回的 `actions` 为准。详情字段见 [jobInvites.ts](jobInvites.ts)，完整流程见[第六阶段演练](../../docs/student-journey/phase6/README.md)。

| action | 操作者 | 除 revision 之外的字段 |
| --- | --- | --- |
| invite_start | 原发布人 | groupId 和 newGroupTitle 选其一。picks 由 userId、role 和可选 backup 组成。主选 1 位 leader 加 1 至 29 位 member，候补总数至多 8 人，按数组顺序分角色补位。新组名 1 至 60 字。 |
| invite_accept、invite_decline | 受邀者本人 | inviteId。接受新组邀请代表同意认领时加入。确认名单前可用 decline 退出。 |
| invite_remove | 原发布人 | inviteId。移出主选将触发同角色递补。 |
| invite_add | 原发布人 | userId、role。仅填补空位，不能重新邀请本轮已退出者。 |
| invite_cancel | 原发布人 | 无。关闭本轮并解除认领限制。 |
| invite_confirm | 原发布人 | 无。仅全员接受后可确认。 |
| claim | 已确认组长 | 沿用小组时传其 groupId，新建时传空字符串。建组、入组与认领在同一个事务完成。 |

`GET /api/jobs?scope=invited` 返回本人尚未截止、待认领且邀请为 pending 或 accepted 的任务。组队期间任务仍是 open，`recruiting=true` 暂停公开认领。列表不返回名单，详情按访问者过滤 `recruitment.invites`。状态依次为 inviting、confirmed、claimed。认领后分工必须包含全部且仅包含确认人员，不代替单独的分工确认。

学生回复允许携带本人邀请发出时至当前之间的 revision，以便多人独立答复。服务端同时校验邀请 ID、状态与本人身份。其他变更要求当前 revision，遇 409 应刷新并核对。旧轮次的邀请不能用于新轮次。候补递补时重新校验权限和证据，并向本人发出站内通知，不自动接受。

## 学生成长档案

字段见 [growth.ts](growth.ts)，统计示例见[第四阶段复验](../../docs/student-journey/phase4/README.md)。所有查询均要求非游客身份。

| 方法和路径 | 范围 | 返回 |
| --- | --- | --- |
| `GET /api/growth/me` | 当前学生或其他已登录账号 | 200 GrowthProfile，scope 为 self |
| `GET /api/growth/{id}` | 本人、管理员、已确认的师父或管理该生所在组织的教师 | 200 GrowthProfile，按权限返回 self、admin、peer 或 managed |
| `GET /api/admin/growth` | 仅管理员，q 按用户名子串查询，organizationId 可选 | 200 GrowthList，含学生分页 items、总数 total 和组织选项 organizations |

档案的 limit、offset 只控制小组经历 items。汇总和近六个月数据覆盖权限范围内所有已确认分工的项目。个人项目按项目 ID 去重，列出最近十项的最新提交状态。正式等级复用个人账号的生效评级规则。金额为整数分，异议金额包含在待收内。收入按本人确认收款时间归属自然月，验收按通过时间归属自然月，时区为 UTC+8。

peer 供普通学生查看已确认徒弟的学习进度、XP 和生效的专项等级，不含作品、项目活动、收入或评级证据。项目与月份列表为空。

managed 仅汇总教师发布或所在组的项目，最近活动只取这些项目的本人分工确认、贡献或交付。仅返回相应范围的收入汇总与约定份额，不返回逐笔收款时间和状态、个人作品或正式评级证据正文。成员关系、教师权限或师徒关系变化后，下一次请求重新检查权限。所有档案都排除支付方式、备注、异议正文及队友的个人证据。

## 内容、账号和审计管理

以下路由要求管理员身份。评级管理路由见专项评级。

| 方法和路径 | 请求 | 响应 |
| --- | --- | --- |
| `GET /api/admin/drafts` | — | 200 待发布增量，结构与同步响应相同 |
| `PUT /api/admin/drafts/{group}/{id}` | 完整记录 | 200 已保存草稿 |
| `DELETE /api/admin/drafts/{group}/{id}` | — | 204 保存待发布的下架操作 |
| `DELETE /api/admin/draft-changes/{group}/{id}` | — | 204 丢弃该条草稿操作 |
| `POST /api/admin/content/import` | `content/seed/courses.json` 样式的分组文档 | 200 暂存后的草稿批次 |
| `POST /api/admin/publish` | — | 200 实际发布变化，分配一次全局版本并记审计 |
| `GET /api/admin/overview` | — | 200 工作台汇总 `{students,tasks,projects,drafts,feedback,waiting,ratings,required,fallback,fallbackRole,capacity}`。按近 90 天新反馈、未分配的普通作业、待分配或复核的评级轮次计数。`capacity` 按专项项目返回 `{id,title,dimensions,eligible,draft?}`，人数包含全部合格账号，申请时另排除本人。 |
| `GET /api/admin/project-choices` | — | 200 已发布项目列表 `{items:[{id,title}]}`，不含正文 |
| `GET /api/admin/users` | 分页，可选 `q` 按用户名片段筛选 | 200 账号记录、正式评审资格 `qualifications` 和授权的普通评审任务 ID 列表 `reviewTasks` |
| `GET /api/admin/review-tasks` | 管理员 | 200 `{items:[{id,title,waiting,reviewers}],fallbackReviewer}`，含已发布人工任务、历史积压、已授权任务。waiting 为暂无评审人的数量。全站默认评审人返回 `{id,username}` 或 `null` |
| `PUT /api/admin/review-fallback` | 管理员提交 `{reviewerId,previousId}`，未设置时旧 ID 为空字符串，取消时新 ID 为空字符串 | 204 设置、替换或取消全站默认评审人，同一事务内记录审计并重算待审普通作业。原设置已变化时返回 409 |
| `PUT /api/admin/users/{id}/review-tasks` | 管理员提交 `{taskIds:[...]}`，空数组撤销 | 204 替换本人负责的关卡，记录审计并重新分配待审作业 |
| `GET /api/admin/users/{id}/replays?limit=10` | 仅管理员，按 `limit` 和 `offset` 分页 | 200 `{items:[...]}`，仅含该学生有 `replay` 的提交摘要，含快照标题 `taskTitle`，省略 `snapshot`，按提交时间倒序 |
| `PUT /api/admin/users/{id}/role` | `{role}` | 204 |
| `PUT /api/admin/users/{id}/qualifications` | `{dimensions:[...]}`，替换全部资格 | 204 |
| `POST /api/admin/users/{id}/xp` | `{taskId,amount,reason,idempotencyKey}` | 204 账本调整，可按键重试 |
| `GET /api/admin/audit` | 分页 | 200 `{items:[{id,actorId,actorName?,action,target,detail,createdAt}]}` |

内容管理记录和固定评分标准的字段定义见 [Go 数据模型](../../internal/content/model.go)。发布时将草稿、下架标记、记录版本、课程全局版本和审计写入同一次 SQLite 事务。

GitHub 上游使用官方设备授权、提交对象、拉取请求及代码树 API。[设备流程](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps#device-flow) · [提交对象](https://docs.github.com/en/rest/git/commits#get-a-commit-object) · [拉取请求](https://docs.github.com/en/rest/pulls/pulls#get-a-pull-request) · [Git 树](https://docs.github.com/en/rest/git/trees#get-a-tree)

## 即时练习与打字追捕

以下接口支持游客或已登录账号，教师同步仅管理员可用。见 [micro.ts](micro.ts) 与 [typing.ts](typing.ts)。

| 接口 | 行为 |
| --- | --- |
| `GET /api/admin/content/sync?sinceVersion=0` | 管理员获取带答案、提示和解析的已发布题卡。公共同步仅提供题面和选项 |
| `GET /api/micro/{id}` | 返回当前任务版本、从 0 起的首个未答对题号和完成状态。已完成但复练出错时含首个待复习的 `retryIndex` |
| `POST /api/micro/{id}/answer` | 提交 `{taskVersion,questionIndex,answer}`。答错返回提示，答对返回解析。旧版本或跳题返回 409。全部通过后按稳定任务 ID 发放一次完成奖励 |
| `GET /api/me` | 增加 `practice`，含北京时间当日首次完成关数、连续学习天数、当前版本待复习任务 ID。当天尚未完成时保留截至昨天的连续天数 |
| `GET /api/typing/{deck}` | 返回个人最佳及学生前十。四级 `cet4` 另含 `study`，提供总量、已练、到期数量、最早复习时间（Unix 毫秒）、下一个新词与开局首词预告。编程 `code` 独立计分 |
| `POST /api/typing/{deck}/start` | 四级传 `{study:true}`，编程传 `{}`。201 返回随机局 ID 和本局词序。四级词含原拼写、中文释义、词表序号（从 1 起）和类型 `new/review/practice`。旧客户端传空对象时会收到去除标点的拼写。每账号限一局，新开替换旧局 |
| `POST /api/typing/{deck}/finish` | 提交 `{id,correct,errors,words}`。四级另传 `missed`，包含本局有过错误的词下标，从 0 起，去重，可包含尾词。服务端核对账号、词库、60 秒计时、30 秒提交宽限、词长前缀与总尝试上限 1200，返回分数、是否刷新最佳、进度及榜单。过早、过期或重复结算返回 409 |

服务端保存本局词长、计时、四级出词队列及各词库最佳成绩。四级结算时按账号和完整拼写保存间隔级别、到期及更新时间，未完成的尾词不推进。新词按字母顺序，先复习 1 个到期词再穿插 2 个新词。[复习规则与升级说明](../../docs/student-journey/phase7/README.md)。

每 5 个正确字母折算 1 个标准词，标点和空格不计，速度相同按准确率和达成时间排序。服务器不接收原始按键，无法验证真人输入。打字分数不写入关卡完成记录、学习 XP 或能力评估。
