# Session Mesh: shared context through explicit interfaces

DDK connects persistent agent sessions through a partition-scoped collaboration interface. The same-session CLI workflow remains available, but Session Mesh goes further: peers can discover expertise, pass selected task context, delegate work, and review results across sessions.

## What is shared today

| Collaboration context | Existing representation / interface |
| --- | --- |
| Who knows what | `AgentProfile`, `ddk_publish_profile`, `ddk_list_peers`, `ddk_get_profile` |
| Task purpose and relevant references | `DelegatedTask.Objective`, `Context`, `ExpectedOutput`, `AcceptanceCriteria` |
| Work relationships | `FromSessionID`, `ToSessionID`, `ParentTaskID`, bounded redelegation |
| Findings and decisions | `Result`, `ReviewFeedback`, submit / accept / revision tools |
| Progress and recovery | Persisted task state, inbox/outbox, delivery confirmation and failure records |

The interface exposed to agents is MCP. `internal/model/mesh.go` and `internal/model/task.go` define the data; `internal/mcp/server.go` defines the callable operations; `internal/store` authenticates callers and enforces task transitions. This is an existing protocol surface, rather than a newly added Go SDK interface.

```mermaid
flowchart LR
  A[Persistent session A] -->|Profile and task context| M[Partition-scoped MCP interfaces]
  M --> S[Durable profiles and task records]
  M -->|Explicit task packet| B[Persistent session B]
  B -->|Result and evidence| M
  M -->|Review or revision| A
```

A session can serve as a specialist for one task and delegate another. There is no permanent master agent. Each delegator reviews its own direct children; required child work must be accepted before the parent can submit its result.

For example, a backend session can send a UI specialist the relevant file paths, API contract and acceptance criteria. The specialist returns an implementation summary and verification evidence. The backend session reviews that result and requests a revision or accepts it. The task record carries the selected context and review history throughout this workflow.

## Boundaries

Partitions control which sessions can discover or communicate with each other. Capabilities authenticate callers. Context does not grant authority to access another partition.

Shared context currently means explicit profiles, task inputs, references, results and review records. It does not mean automatic synchronization of full conversation histories, a shared model KV cache, or a vector memory service. Session Mesh currently integrates with Codex; the basic session-management CLI also supports Claude Code. The observer desktop UI does not become a coordinator.

## Development timeline and the DeepSeek comparison

DDK's original local artifacts have these recorded modification times (Asia/Shanghai):

| Original artifact | Recorded local modification time | Existing design evidence |
| --- | --- | --- |
| `internal/model/task.go` | 2026-09-25 20:49:39 | Explicit context, parent tasks, result submission and review states |
| `internal/store/tasks.go` | 2026-09-25 20:55:49 | Task persistence, partition authentication and child acceptance checks |
| `plugins/ddk-session-mesh/skills/ddk-session-collaboration/SKILL.md` | 2026-09-25 20:56:14 | Peer collaboration, bounded delegation and recursive review workflow |
| `internal/mcp/server.go` | 2026-09-25 22:13:47 | Agent-callable collaboration operations |

DeepSeek's official [dsh-superagent-prototype](https://github.com/deepseek-ai/dsh-superagent-prototype/commit/8c32a9dc5d72c033816c6a8110b37f40cf94fba4) records its prototype commit on 2026-10-31. DDK's public GitHub source release followed on 2026-11-28. The September dates above are local filesystem provenance, not earlier public Git history or an independently timestamped publication claim.

DDK's recorded local implementation therefore predates that public prototype. We describe the architectural parallels as a comparison; this documentation does not present DeepSeek's later public design as the origin of DDK.

DeepSeek's official [domain model](https://github.com/deepseek-ai/dsh-superagent-prototype/blob/main/docs/001-domain.md) organizes incoming events, authorized work and executor assignments. Its [architecture document](https://github.com/deepseek-ai/dsh-superagent-prototype/blob/main/docs/007-architecture.md) describes narrow interfaces around execution and persistence. DDK addresses a related coordination problem through persistent peer sessions, partition-scoped task context and direct-delegator review. These are different domain models, with no claimed protocol compatibility or endorsement.

The associated article is [Exploring Super-agent Design: Towards a More Autonomous Agent System](https://x.com/DeepSeekHarness/article/2116857257245987236). The article page was unavailable during this comparison; statements about DeepSeek's implementation above are grounded in its official prototype documentation, not a claim that every idea in the article is implemented.

## 中文概览

DDK 的核心定位可以概括为：**持久 Agent 会话之间的共享协作上下文与接口层**。共享的是明确提供的任务上下文、专家档案、执行结果和验收记录，并通过分区和 capability 控制边界。

原始本地任务模型、任务存储、MCP 工具和协作 Skill 的记录时间为 2026 年 9 月 25 日，早于 DeepSeek 官方 Super-agent 原型的 10 月 31 日提交。DDK 的 GitHub 公开发布是 11 月 28 日；本地开发时间与公开发布时间应分别表述。DDK 原有机制不是因为本次阅读 DeepSeek 文章才加入的。
