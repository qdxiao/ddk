# ddk

**面向持久 Agent 会话的共享协作上下文与接口层。**

DDK 通过分区内的 MCP 接口，让 Codex 会话发现其他专家、传递选定的任务上下文、委派工作并逐级验收结果；CLI 同时提供 Codex CLI / Claude Code 的会话搜索、整理与恢复。

共享内容包括专家档案、任务目标、上下文引用、预期输出、验收条件、结果和返工意见。完整聊天记录不会因此自动合并。基础会话管理与 Mesh 任务记录的数据范围见下文。

[上下文接口、能力边界与开发时间线](docs/session-mesh.md)：原始本地协作代码和 Skill 已有 2026 年 9 月 25 日记录，早于 DeepSeek 官方 Super-agent 原型的 10 月 31 日提交；DDK 的 GitHub 公开发布为 11 月 28 日。两者是机制对照，不宣称接口兼容或官方关联。

设计长文：[探索 DDK：让不共享全部上下文的 Agent 持续协作](docs/ddk-design-exploration.zh-CN.md)。

## 先试会话管理

[下载 macOS 或 Linux 版 DDK 命令行工具](https://github.com/qdxiao/ddk/releases/tag/v0.1.0)，无需安装 Go。解压后运行 `./ddk --help`。下载包只有 CLI，Session Mesh 需要单独配置。

如果你经常忘记上次在哪个会话改了代码，可以按项目、标题或标签找到它，再回到原工具继续。要管理真实会话，请先安装对应的 Codex CLI 或 Claude Code。以下命令是通过源码安装 DDK 的方式，需要 Go 1.23.7+。

```sh
go install github.com/qdxiao/ddk@latest
ddk sync
ddk list
ddk last
```

## Session Mesh（实验性）

仓库中已经包含 Codex Session Mesh 的基础能力：

- Codex `SessionStart` Hook 自动把真实 Session 注册到 ddk。
- Codex App 自定义 sidebar section 是唯一共享 Partition；DDK 镜像 App 的 section ID、名称和成员关系，不要求用户另建 DDK 分区。
- 未加入自定义 section 的 Session 使用仅自己可见的私有 Partition，避免把默认任务列表中的所有会话意外互通。
- Session 在 App 中移入、移出或跨 section 移动后，后台同步会更新 DDK 归属；section 重命名和删除也会同步。
- 每个 Session 只属于一个 Partition，跨分区查询在存储层直接拒绝。
- SessionStart 为当前 Session 签发短期能力凭证，MCP 调用不能只靠模型声明身份。
- Session 可以发布结构化的专家档案，记录职责、能力证据、项目经历和能力边界。
- Session 只能列出当前 Partition 的其他 Session，并按需读取其详细档案。
- 后台监测通过 Codex App Server 扫描 Session，并读取 Codex Desktop 的自定义 sidebar section 状态，补注册插件安装前创建或 Hook 偶尔漏掉的会话。
- 扫描不会轮换 Hook 签发的能力凭证或覆盖专家档案；只有 Codex App section 成员关系能够改变 Session 所属 Partition。

Codex 插件源码位于 `plugins/ddk-session-mesh`，其中包含 MCP Server 配置、生命周期 Hook 和协作 Skill。当前阶段提供以下 MCP 工具：

```text
ddk_whoami
ddk_publish_profile
ddk_list_peers
ddk_get_profile
ddk_delegate_task
ddk_confirm_delivery
ddk_report_delivery_failure
ddk_inbox
ddk_outbox
ddk_task_status
ddk_submit_task_result
ddk_accept_task_result
ddk_request_task_revision
ddk_reject_task_result
ddk_complete_task
ddk_fail_task
```

委派任务采用点对点投递和逐级验收：`ddk_delegate_task` 先原子写入本地任务邮箱并返回经过分区鉴权的投递包，发起方再通过当前 Codex App 自带的 `send_message_to_thread` 把原始投递包发送给目标 Session，随后用 `ddk_confirm_delivery` 确认送达；传输失败则用 `ddk_report_delivery_failure` 结束任务。DDK 不再启动第二个 App Server 抢占已经由 Codex Desktop 加载的 Session。

目标 Session 必须先用自己的 SessionStart 身份调用 `ddk_task_status` 验证任务。它可以继续完成自己擅长的部分，并使用 `parent_task_id` 把不擅长的部分递归委派给其他同分区专家。必要子任务未被直接委派者验收前，存储层拒绝父任务向上提交。专家使用 `ddk_submit_task_result` 提交待审结果并把返回的消息包发送给直接委派者；委派者按原验收条件调用 `ddk_accept_task_result`，或通过 `ddk_request_task_revision` 附具体反馈退回。结果、返工和失败消息都会唤醒对应 Session。`ddk_complete_task` 仅作为旧版本兼容别名，语义同“提交待验收”，不再代表最终成功。

整个网络没有永久主节点。收到某项复杂任务的 Session 只是该任务的临时责任方；每个 Session 都只验收自己的直接子任务，并在必要子任务全部 `accepted` 后向自己的上游或用户整合交付。任务链支持有限深度、循环检测和最大返工次数。

日常交互设计为由 Codex App/CLI 自然语言触发这些工具，不要求用户另外打开终端操作 ddk。CLI 中的 `ddk hook session-start` 和 `ddk mcp-server` 是插件及诊断入口，不是日常用户界面。

### 试一次委派、返工和验收

从源码仓库根目录运行下面的测试。它用临时数据调用本地 MCP 实现，走一遍任务发出、结果提交、补充验证证据和最终验收。不安装 Hook，也不启动 Codex App。

```sh
go test ./internal/mcp -run '^TestDelegateSubmitReviewAndAcceptThroughMCP$' -v
```

### DDK Desktop（观察端）

`cmd/ddk-desktop` 提供 Material Design 风格的只读桌面观察端。它不会成为 Session Mesh 的主节点，也不参与路由或验收决策：

- 左侧分区直接使用 Codex App 自定义 sidebar section；“全部”只做分区化聚合，不显示跨分区连线。
- 中央拓扑只绘制真实委派任务形成的有向边，节点展示专家角色、运行状态和当前任务。
- 底部提供“实时”和“历史”两个事件视图，支持搜索、分页回溯；点击事件可定位相关 Session 或任务。
- 任务流程日志记录委派者、执行者、任务输入、上下文、期望输出、验收条件、结果、返工意见和失败原因。
- 生命周期 Hook 只记录事件类型、工具名、状态、时间及必要标识，不保存完整用户提示词、工具参数、命令输出或 capability。
- SQLite WAL 中的状态快照与不可变事件在同一事务提交；原 `sessions.json` 继续作为兼容镜像。
- daemon 同时作为单实例 DDK Core Service，通过权限为 `0600` 的 Unix Domain Socket 向桌面端提供快照和事件流。桌面端关闭时仍持续记录，重新打开后按 sequence 补齐。

当前插件会采集 `SessionStart`、`UserPromptSubmit`、`PreToolUse`、`PostToolUse`、`PermissionRequest`、`Stop`、`Interrupt` 和 `SessionEnd` 的隐私安全事件。Hook 更新后需要在 Codex 的 `/hooks` 中重新审核。

`ddk install codex` 目前仅支持 macOS。Linux 仍可使用 CLI 管理会话，但此命令不会在 Linux 上安装 Session Mesh。

在 macOS 上安装 DDK CLI 后，运行一次：

```bash
ddk install codex
```

该命令会把当前 ddk 复制到自身配置目录中的稳定路径，通过 Codex CLI 安装本地 `ddk-session-mesh` 插件，并在 macOS 注册 LaunchAgent。LaunchAgent 会保存安装时的可执行文件搜索路径，因此 npm/pnpm 安装的 Codex 也能找到对应的 Node。安装器还会把插件 Hook 改写为托管 ddk 的绝对路径，避免 Codex App 与终端的 `PATH` 不同导致注册命令找不到。此后 Codex App 和 CLI 新建/恢复对话时由 Hook 即时注册，后台进程每 30 秒同步 Session 与 Codex App 自定义 section 的变化。

Codex 不会因为插件已安装就自动信任插件 Hook。首次安装或 Hook 内容更新后，请在 Codex 中打开 `/hooks`，审核并信任 `ddk-session-mesh` 的 `SessionStart` Hook，然后新建一个对话。未完成此步骤时，MCP 工具虽然能够加载，但会缺少 `session_id` 与 capability。

诊断时可以只执行一次扫描：

```bash
ddk daemon --once
```

## 当前功能

- `ddk create`：交互选择 Codex 或 Claude Code，再创建并启动对应 CLI。
- `ddk list [query]`：按标题、描述、标签、目录或 ID 搜索；终端中可输入编号进入会话。
- `ddk all`：纯列表展示全部会话（包含已归档），不会进入选择器。
- `ddk open [query]`：唯一匹配时直接恢复，多个匹配时要求选择。
- `ddk last`：恢复最近使用的会话。
- `ddk fork [query]`：在原工具内保留历史并创建会话分支。
- `ddk favorite [query]`：收藏会话；Codex 同步 pinned，Claude 由 ddk 本地维护。
- `ddk status`：管理 `todo`、`doing`、`blocked`、`done` 工作流状态。
- `ddk projects`：按照 Git 仓库/项目分组展示会话。
- `ddk edit [query]`：修改标题、描述、优先级、标签和工作目录。
- `ddk sync`：导入和刷新 Codex 与 Claude Code 的已有会话。
- `ddk archive`：归档会话；Codex 同步远端状态，Claude 由 ddk 本地维护。
- `ddk archive --status done --yes`：按状态、项目或优先级批量归档。
- `ddk unarchive`：恢复已归档的 Codex 会话。
- `ddk forget`：只删除 ddk 元数据，不删除 Codex 会话。
- `ddk doctor`：检查 Codex CLI、App Server 和元数据文件。
- `ddk export` / `ddk import`：导出、合并或替换元数据。
- `ddk shell-init`：生成 zsh、bash 或 fish 的别名和补全配置。

## 构建

要求 Go 1.23.7 或更高版本。使用哪种会话，就需要对应的 `codex` 或 `claude` CLI 可在 `PATH` 中找到。

```bash
go test ./...
go build -o ddk .
```

构建 macOS 桌面端（需要 Wails v2、Node.js 和 npm）：

```bash
cd cmd/ddk-desktop
wails build
```

产物位于 `cmd/ddk-desktop/build/bin/DDK Desktop.app`（具体文件名以 Wails 配置为准）。

安装到 Go 的 bin 目录：

```bash
go install .
```

## 快速开始

交互式创建：

```bash
ddk create
```

非交互式创建但暂不打开：

```bash
ddk create \
	--provider claude \
  --name "开发订单退款功能" \
  --description "实现退款申请、审核和相关测试" \
  --priority P1 \
  --status doing \
  --favorite \
  --tags backend,payment \
  --cwd ~/projects/shop \
  --no-open
```

搜索和打开：

```bash
ddk list 退款
ddk open 退款
ddk open --prompt "继续检查失败的测试" 退款
ddk last
ddk fork --name "退款方案 B" 退款
```

纯列表、收藏、状态和项目分组：

```bash
ddk all
ddk all --provider claude
ddk all --group project
ddk list --favorites
ddk list --status blocked --project shop
ddk favorite 退款
ddk favorite --off 退款
ddk status doing 退款
ddk projects
```

脚本输出：

```bash
ddk list --plain
ddk list --provider codex
ddk list --json
ddk list --priority P0,P1 --tag payment
```

导入 Codex 中已有的会话：

```bash
ddk sync                       # 同步两种工具
ddk sync --provider claude
ddk sync --provider codex
ddk sync --archived
```

批量归档已完成会话：

```bash
ddk archive --status done --yes
ddk archive --project shop --priority P2,P3 --yes
ddk archive --status done --dry-run
```

元数据备份与恢复：

```bash
ddk export --output ddk-backup.json
ddk import ddk-backup.json
ddk import --replace --yes ddk-backup.json
```

默认导入采用按 provider 和 session ID 合并，不会删除当前记录。`--replace` 会替换全部本地 ddk 元数据，但不会删除实际会话。

Shell 集成：

```bash
# zsh
eval "$(ddk shell-init zsh)"

# bash
eval "$(ddk shell-init bash)"

# fish
ddk shell-init fish | source
```

提供的快捷别名：`ddl`（纯列表）、`ddo`（打开）、`ddkn`（创建）、`ddkl`（最近会话）。

## 搜索规则

匹配优先级依次为：完整 session ID、标题精确匹配、标题前缀、标题包含、标签、描述、项目目录、模糊子序列。相同匹配分数再按收藏、P0 到 P3 和最近使用时间排序。

标题允许重复。多个会话匹配时会显示工作目录、描述和更新时间供选择。

## 数据位置

默认使用 Go `os.UserConfigDir()` 下的：

```text
ddk/sessions.json
ddk/sessions.events.db
ddk/core.sock
```

macOS 通常是：

```text
~/Library/Application Support/ddk/sessions.json
```

可使用 `DDK_DATA_FILE` 指定其他位置，测试和临时使用尤其方便：

```bash
DDK_DATA_FILE=/tmp/ddk-sessions.json ddk list --plain
```

如果 Codex 不在 `PATH` 中，可以设置：

```bash
DDK_CODEX_BIN=/absolute/path/to/codex ddk doctor
DDK_CLAUDE_BIN=/absolute/path/to/claude ddk doctor
```

## 实现说明

Codex 创建、命名、收藏、分叉和同步通过 App Server 完成，打开时恢复对应 thread。Claude Code 使用 CLI 的 `--session-id`、`--resume`、`--fork-session` 和 `--name`；同步以只读方式扫描 `~/.claude/projects/*/sessions-index.json`。列表的 `TOOL` 列会显示 `codex` 或 `claude`。

Git 仓库根目录、项目名称和当前分支在创建、同步、编辑目录及打开会话时刷新。旧版 v1/v2 数据会自动识别为 Codex 会话，并在下次写入时升级为 v3。

App Server 在当前 Codex CLI 中仍属于实验接口，因此集成被隔离在 `internal/codex` 包中。Codex 升级后如协议不兼容，先运行 `ddk doctor` 查看具体错误。
