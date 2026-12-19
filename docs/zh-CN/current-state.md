# BuildMax 当前状态

> **英文原文：** [BuildMax Current State](../current-state.md)
>
> **读者：** 用户、运维人员与贡献者 · **状态：** 截至 2026-09-29 当前有效
>
> 本文是英文原文的简体中文镜像；如有差异，以英文原文为准。

本文依据当前仓库代码描述已实现行为、测试覆盖和剩余限制。
优先级与后续顺序由[路线图](ROADMAP.md)维护，本页不再另列一套优先级。
设计记录解释决策；其中尚未勾选的清单不能证明代码尚未实现。

## 评估结论与证据范围

BuildMax 仍处于 Alpha。本地 Agent 执行与私有 Space 执行链路已经实现，
包括独立 Task 线程、持久工作区检查点、托管推理和运维管理。
这些不等于已具备生产多租户服务能力。v0.2.0-alpha.22 候选版本已于 2026-10-04 在 DigitalOcean 上
通过私有部署 Beta 资格验证，豁免与已接受的限制见 [Beta 就绪记录](deploy/beta-readiness.md)；
在切出 Beta 版本之前，发布版本号仍沿用 Alpha。

受支持的无人值守 worker 配置现在失败关闭地禁用 stdio MCP：解析到的 stdio server
在装配期、命令运行前、首次模型调用前让 worker 运行失败，而远程传输与本地界面不受
影响；TaskRun 诊断在记录的边界旁于 Portal 运行详情中展示该处理。R0——受支持的
worker 契约——已关闭：[信任保障](design/信任保障.md) §6.1 把每项控制（Bash 隔离、
worker API 隔离、stdio MCP 失败关闭、进程限制与 hook 边界）映射到其证据，其中 Bash
与 worker API 隔离经真实部署 worker 路径证明。经由运维旅程的不可变候选资格认证仍是
单独的 Beta 关卡。整个 worker 的出站网络是首个私有 Beta 已记录并接受的限制。
图 Workflow 协调器从持久状态折叠终态事实并分发就绪节点；Server 自有恢复循环在
启动时及之后定期扫描到期 Run，因此丢失终态 callback 或 Server 重启不再让 Workflow
永久搁置。定义使用带 `needs` 依赖的 `nodes` 图，发布时校验 `input_schema` 与
`result` 选择器；启动时校验并保存不可变输入。节点输入可用 `bindings` 的来源和
RFC 6901 指针读取运行输入或前驱节点的输出，成功运行把选择的结果保存为
`result_json`。Portal 可视化编辑器可编辑节点绑定，也可从 schema 生成运行输入表单。
节点还可声明 `output_schema`：运行受该 schema 约束，已验证的值会持久化，并且只有
值通过验证节点才成功。类型化 `/structured/...` 路由仍待完成。worker TaskRun 在领取
后丢失时不会自动重新分发；这是首个 Beta 接受并记录的限制，与 Workflow 推进恢复不同。

Server 现在可以按运维配置的保留窗口清理旧 Run 轨迹，并记录每次成功清理；默认仍为永久
保留。部署冒烟已覆盖 worker 优雅丢失、MySQL 和对象存储在运行期中断时 Server 就绪
状态的降级与恢复，以及只拒绝 worker 的对象存储写入——此时 Run 以 FAILED 结束，点明被拒绝
的写入，且不留下指向缺失对象的记录。`buildmax-server storage verify` 现在为运维人员提供只读
检查，确认数据库所指向的每个存活 Artifact、checkpoint 载荷、Run 轨迹和插件包都能在存储中解析，
并可选按校验和比对。MySQL 范围会升级真实前序版本的 schema 与数据，当前为 0.2.0-alpha.15。
凭证轮换已有[操作手册](../deploy/credential-rotation.md)，并由 `./make kind drill rotation`
在 kind 上演练：它轮换 JWT 密钥、数据库密码、对象存储密钥、托管模型密钥和 KEK，断言每个旧值
都被拒绝，而会话、已存储数据和新运行不受影响；跨越 JWT 轮换的执行中运行被结算为 FAILED，是其
实测到的唯一中断。数据库与存储桶配对恢复的流程已写入 [deploy/backup-restore.md](deploy/backup-restore.md)，
并由 `./make kind drill restore` 在 kind 上演练：备份、清空、恢复、运行上述检查并比对，没有任何
损失。发布准备会触发 `./make compose upgrade-drill`：它在 Compose 中把已发布的前序版本镜像升级到
候选版本，再次启动旧镜像，并通过配对恢复完成恢复。在候选版本上演练数据库和存储桶配对恢复、
升级以及凭证轮换仍待验证。共享 Redis 协调已经实现，包括消息历史写入对分布式
租约 fencing token 的校验。worker API 已有独立监听器、TLS 支持和已交付的入站
NetworkPolicy；不能把这部分网络边界与尚未限制的 worker 出站网络混为一谈。

本次复核检查实现、组装、部署清单和测试断言，不将旧版全量构建结果、覆盖率、
变异测试结论或成熟度百分比当作当前版本的证据。本次实际验证列在文末。
测试文件存在表示已实现对应测试，不表示此次复核运行了其所需的部署或数据库环境。

## 共享 runtime 与本地界面

本地 CLI 新增实验性插件声明式应用连接器：浏览器 OAuth 与 PKCE、默认系统凭证
存储、固定的 GET/读取与 POST/写入操作、令牌刷新，以及写入时的交互式终端确认。
Gmail 样例声明两项读取和一项草稿写入。这不是 Desktop 的连接界面，也不是按
Agent 运行授权；未隔离的本地 Bash 可绕过 CLI。参见[应用连接](../../manual/zh/应用连接.md)
与[委托提案](proposals/agent-app-delegation.md)。

实验性的 `connect mcp` CLI 现在可检查远端 HTTP/SSE 服务器并写入用户级
`mcp.json`。`buildmax mcp` 通过现有 MCP 运行时列出服务器、发现工具 schema
并调用工具。静态 Bearer token 可从指定的环境变量读取；MCP OAuth 与持久 CLI
会话尚未实现。未被服务器标注为只读的调用需要交互式确认。参见
[MCP 服务器](../../manual/zh/MCP服务器.md)。

CLI/TUI、Desktop 与 worker 组装共享 Agent runtime。核心包含流式模型/工具循环、
工具错误恢复、只读工具并行执行、权限、审批、压缩与检查点、hook、有界脱敏轨迹、
用量统计、Session、笔记、待办、Project Memory、subagent、worktree 和后台任务。
模型组装支持 OpenAI-compatible chat、OpenAI Responses、Anthropic 与 Ollama。
内置 `WebSearch` 会将公开网页查询发送给 Firecrawl，并返回来源 URL 与摘要。
默认尝试免密钥访问；本地设置或 worker 运行范围内的 Secret 授权可提供 Firecrawl 密钥。

本地 CLI 与 Desktop 具备浏览器能力：当机器上装有系统 Chrome/Edge 时，`Browser`
工具（导航、快照、点击、输入、截图、控制台）驱动一个 Go 自持、按会话隔离的
浏览器，让 Agent 通过 CDP 针对真实渲染页面做验证。导航仅限 http(s)；
`BrowserNavigate` 的会话授权只覆盖一个来源，点击与输入只作用于 `BrowserNavigate`
打开的来源；每个会话的 Profile 隔离；worker 及其他无人值守运行不启用。CLI 以 headless 运行；Desktop 以
headful 运行——浏览器是用户可观看的可见窗口——并在状态栏显示指示,还能通过
流式传输 CDP screencast 帧,在工作区 tab 内内嵌页面的实时只读视图(同一个页面,
非第二个实例)。见 [设计记录](design/Agent 浏览器能力.md)。内嵌视图的交互式接管
尚未构建。

Desktop 交互式回合现在使用 `agentapp.RunScheduler`：按 Session key 串行执行一个 Run、
依序排队后续提示，并让排队的后台事件使用相同生命周期。Server TaskRun 调度器仍是
另一项持久执行平面职责。

Desktop 工作区是一个由异构 tab（聊天、终端、文件、diff）组成的中心界面，由 project
级 Explorer 侧边栏（Directory 与 Changes 视图）供给。tab 可在 pane 之间拖动，可拆分为
行列网格，也可收回为单一 tab 条；布局按 project 记住，终端 tab 跨重启恢复其回滚内容，
打开其他视图或登录页期间也保留回滚内容。diff tab 只显示文件的 hunk，不显示 Git 头部；每个
变更行都带“+”或“−”标记，底色在两种主题下都满足对比度，与审批中拟议变更使用同一个渲染器。
键盘焦点在 tab 上时按 Delete 可关闭它。
文件 tab 可以编辑并保存工作区文件。每个聊天 tab 是独立的 Session，因此不同 Session 的
聊天可以并发运行，每个 Session 的工具审批都在它自己的聊天 tab 中显示和回答。`Edit` 和
`Write` 的审批以相对文件当前内容的 diff 展示变更，并说明 `Write` 是新建、覆盖还是清空文件；
每个审批默认选中“Allow once”。状态栏的
Launchpad 可打开用户固定的应用与网站。可调整大小的 pane 分隔条尚未构建。窗口最小为 640×480。
窗口宽度不超过 760 px 时，侧栏隐藏并以浮层形式覆盖在内容上方，点击外部或切换到其他视图、对话时关闭；
内容区放不下两列时，Home、Issues 和 Schedules 的两列改为上下排布；标签条只滚动标签本身，
新建标签与分屏按钮始终可见。首次启动且没有最近的对话和项目时，Home 标题为“打开一个项目开始工作”，
新建项目的名称输入框会提示留空时使用文件夹名称。

登录服务器后，Desktop 还会显示 **Issues** 入口：跨 Space 列出本人负责的未完成 Issue，显示单个
Issue 的描述、子 Issue 和最近讨论，支持带版本号的状态变更，以及以本人身份发表评论。Agent 对失败运行
的报告会引向 Portal 中解释该运行的页面，服务器的错误原文折叠在其下。**Start chat**
在所选 Project 中新开聊天，把 Issue 作为可编辑的输入框草稿；在本人发送之前不会发出任何内容，也没有
会话记录这个 Issue。本地模式下不显示 Issues 入口。它与 CLI 的 `buildmax issue` 命令构成本地 Issue
桥接的全部：没有持久的 Issue↔Session 关联、工作区映射、离线队列或本地结果记录，见
[界面定位](design/界面定位.md#55-本地-issue-工作)。登录后的视图由基于模拟服务器的 Go 绑定测试和
组件测试覆盖；没有端到端运行在真实部署上驱动它。

本地检查已有 `buildmax info`、TUI `/info` 和面向单个会话的 Desktop `/info` 面板，包含会话统计、会话 fork 树与 Project Memory 三个 tab；
`buildmax usage` 跨会话汇总 token 与成本总额，可按天、工作区或模型分组。
Desktop 的 Memory 界面有意保持只读：用户直接编辑 Markdown 文件，用
`buildmax project forget` 删除或清空，并用 `--no-project-memory` 为单次运行禁用；
不再计划单独的 Desktop 编辑/删除/启用控件。

本地执行不需要 Server。已登录客户端可使用托管模型目录。Server 拒绝一个看似仍有效的
访问令牌时（例如 JWT 密钥轮换之后），CLI、托管推理、Desktop 和 Remote Control
会通过同一个单飞刷新续期一次并重试，Portal WebSocket 在升级被拒后也会先续期再重连；
只有 Server 不再续期的凭证才被视为登录过期，执行 `buildmax logout` 可回到本地模式。
参见[模型来源解析](../../internal/interface/auth/models.go)及其
[测试](../../internal/interface/auth/models_test.go)。

共享 LLM 请求契约已提供与提供商无关的结构化输出 schema：`Request.Output`
schema 会按 [`internal/core/jsonschema`](../../internal/core/jsonschema) 中的
共享子集校验，结果——校验通过的值、其模式、提供商是否强制，或一个带类型的
失败——回到 `Completion.Structured`。每个提供商都映射到各自的原生机制——
OpenAI Chat 与 Responses 用 `response_format` `json_schema`、Anthropic 用单个
强制工具、Ollama 用 `format`——并且 Client 会对候选值统一校验一次（即便 native）。
一次运行通过 `RunPromptOpts.Output`/`RunLoopOpts.Output` 请求它：循环自由运行，
当模型给出无工具调用的答案后，运行时再重发一次受约束的调用把这个已定型的答案
渲染成值，在 `RunResult.Structured` 上返回。Workflow 的 `agent_task` 步骤会
消费它：步骤可声明 `output_schema`（超出子集则发布期拒绝），步骤的 Task 携带
它使运行受约束，校验后的值持久化到 TaskRun 并折到步骤运行上，且步骤只在运行
返回了通过校验的值时才成功——否则步骤失败。仍待完成：类型化 `/structured/...`
路由与规划器（自适应 Workflow）、Portal 对 `output_schema` 的步骤表单编辑器,
以及已推迟的 prompted 兜底。工具参数的 JSON schema 是另一项能力；参见
[LLM 契约](../../internal/core/llm/llm.go)。

## Task、结果与工作区连续性

直接运行 Agent 会创建 Task 与 TaskRun，不需要 Conversation。
Continue 向同一个 Task 追加 Run；Retry 创建带有明确重试关联的新尝试。
TaskRun 是结果的权威来源。Conversation 可以创建 Task，但不是其授权或存储父级。
旧结果投递队列与强制前台摘要尝试已经移除。

**独立 Task 的流式输出已实现。** worker 按 Task ID 追加增量，Task SSE handler
订阅该 ID，Portal 的 Task 页面读取流并轮询持久 Run 状态。这条路径不依赖 Conversation。
页面也能打开已存储的 Run 轨迹。代码依据：

- [worker handler](../../internal/server/handlers/worker/worker.go)
- [Task SSE handler](../../internal/server/handlers/work/stream.go)
- [Portal Task 页面](../../portal/src/pages/tasks/TaskDetail.tsx)

流行为取决于协调模式：local 模式在内存中缓冲，Redis 模式跨副本共享有界且会过期的流。
两者都不是无限期重放日志。[Portal Task 线程测试](../../portal/e2e/task-thread.spec.ts)
通过 UI 覆盖直接执行、Continue 与 Retry；
[双副本流测试](../../internal/server/handlers/work/stream_multireplica_test.go)
使用 miniredis 验证跨副本增量与缓冲输出。这些测试不能证明所有流式输出、轨迹或
托管用量故障场景均已验证。

Task 工作区以不可变检查点保存在对象存储中。首个 Run 建立基线；Continue 使用
Task 的工作区 head，Retry 使用被重试 Run 的基线。成功的结果检查点推进 head；
部分检查点保留失败或取消后的工作，但不推进 head。worker 记录恢复状态，终态报告
完成可用检查点的提交。检查点提交失败不会改写 Run 的结果。

实现和测试涉及[worker 检查点](../../internal/agentapp/taskrun/checkpoint.go)、
[检查点服务](../../internal/service/workspace/checkpoint.go)、
[数据库实现](../../internal/infra/db/workspace_checkpoint.go)与 worker 检查点 handler。
worker Job 有临时存储限制，孤儿与保留期清理回收未引用的数据。
Portal 只读展示检查点与恢复状态。这些机制不能证明数据库/存储桶配对恢复或升级合格。

## worker 执行与网络边界

### Bash 沙箱与子进程

[`config.WorkerSandboxSurface`](../../internal/config/sandbox.go) 在存在
`BUILDMAX_SANDBOX_BACKEND_INSTALLED` 时选择严格 worker 基线。
官方镜像安装 `bubblewrap`、`socat` 并设置该标记；这也包括官方镜像内以
local process 方式启动的 Compose worker。未标记的裸机在没有额外配置时继承 CLI
基线；代码并未让所有可能的 worker 启动方式都默认在隔离不可用时拒绝执行。

所选沙箱综合解析设置、策略、Run 覆盖与 Agent 层级。
worker handler 解析并固定实际 Agent/Space 层级以供审计。
选用 fail-closed 策略时，后端自检会拒绝不可用的强制机制。
资源控制通过在封装命令前添加 shell 限制实现；macOS 不实施内存限制。
command hook 使用 Bash 封装与净化后的环境，HTTP hook 查询允许的主机策略。

Kubernetes worker 安全上下文为 **root，并添加 `SYS_ADMIN` 和 `NET_ADMIN`**，
同时使用只读根文件系统和提供的 Localhost seccomp 配置；`bwrap` 会在 Bash 运行前丢弃所有 capability。
Linux Bash 封装将容器的 `/proc` 重新绑定为只读，worker 会把自身标记为不可转储，因此其环境在那里不可读。
除非网络策略允许所有主机，Bash 都运行在独立的网络命名空间中，唯一出口是沙箱代理。
这不是非 root Pod，也不是将整个 worker 隔离到与命令沙箱相同的边界。
依据：[Job 构建](../../internal/infra/k8s/job.go)、
[Linux Bash 沙箱](../../internal/infra/sandbox/bwrap_linux.go)和
[seccomp 部署说明](../../deployment/seccomp/README.md)。

部署冒烟包含实际 worker Bash 探针，检查命令成功执行和工作区外写入被拒绝
（[部署冒烟实现](../../tools/mk/deploy_smoke.go)）。这是已实现的端到端覆盖，
不表示此次复核运行了集群冒烟。

剩余限制：

- MCP stdio 服务通过 `exec.Command` 启动，未经过 Bash 沙箱
  （[MCP transport](../../internal/infra/mcp/transport.go)）。无人值守 worker 配置会在
  启动任何子进程或调用模型前失败关闭地拒绝它们
  （[MCP 管理器](../../internal/agentapp/mcp_manager.go)）；本地界面仍在同一个未隔离边界
  内运行 stdio。
- 即使 Bash 命令已隔离，`local_process` 仍与 Server 处于同一主机信任域。
- `buildmax sandbox overrides` 未实现。Portal 可设置 Agent 层级和 Space 默认值；
  Run Details 会显示轨迹记录的边界、解析后的 Plugin 固定版本，以及 worker MCP 的处理
  （无人值守配置禁用 stdio，并列出解析后的远程传输），但不会把请求/解析后的层级对作为
  独立诊断字段展示。
- Job 构建器未接入 worker RuntimeClass 选择。gVisor 是条件触发的 Beta 后加固，
  不是已交付且受支持的 worker 配置，也不是首个 Beta 要求。

### worker API 边界

**已实现：** 公共路由与 worker 路由使用独立 mux 和监听器。
公共监听器不存在 worker 路由，与调用方持有什么 token 无关。
Server bootstrap 构建 worker 监听器的 TLS 配置；可选客户端 CA 配置启用原生 mTLS。
worker 可以使用配置的 CA 与客户端身份，仍须通过每次 Run 的身份认证。

基础与生产 Kubernetes 清单包含 worker API Service 和 Server 入站 NetworkPolicy，
仅允许同一 namespace 中匹配的 worker Pod 访问 worker 端口。
该策略仍允许集群流量访问公共 API 端口。实施需要支持 NetworkPolicy 的 CNI；
清单存在不能单独证明策略实际生效。本地 kind 参考集群运行 Cilium，因此策略在那里
实际生效，并由 `./make kind smoke` 中的 worker API 边界探针验证。

实现与覆盖：[Server 组装](../../internal/server/server.go)、
[监听器边界测试](../../internal/server/listener_boundary_test.go)、
[worker TLS](../../internal/bootstrap/worker_tls.go)与
[生产清单](../../deployment/production/buildmax.yaml)。
对外提供的[公共 OpenAPI 文档](../../internal/server/static/openapi.json)只包含公共监听器
路由；Worker 控制平面使用独立的 [OpenAPI 文档](../../internal/server/static/openapi-worker.json)。
架构测试会把每份文档与对应监听器实际注册的路由逐项对照。

**首个 Beta 接受的限制：** worker 出站 NetworkPolicy 尚未实现。Server 入站策略不会限制 worker
所有出站流量，不会隔离 MCP 进程，也不会隐藏 worker 使用的存储凭证。
支持 TLS 也不表示所有本地开发配置都强制使用 TLS。

## Server 拓扑与持久化

### 共享协调已实现

`coordination.mode: local` 仍是单实例默认值。Redis 模式通过
[Server 适配器](../../internal/server/coordination/coordination.go)与
[Redis 基础实现](../../internal/infra/coordination)接入共享 Task 流、连接事件分发和
可续租的 Conversation 回合租约。配置的 Redis 不可达时，bootstrap 拒绝启动，
不会静默回退到 local 模式。

基础/kind 与生产清单现在均配置 Redis 和两个 Server 副本。
架构测试拒绝没有协调后端的多副本部署。多副本流与租约行为已有自动化测试，且一个
部署级 kind 探针（[`kindCoordinationProbe`](../../tools/mk/coordination_probe.go)，
由 `./make kind smoke` 运行）现在会手动驱动两个副本、对着真实 Redis 证明候选拓扑上的
跨副本流投递、跨副本 turn lease 串行化以及 Redis 重启后的恢复。
租约提供 fencing token，且消息历史写入会校验它：携带的 token 低于会话已接受值的
写入会被拒绝，因此租约丢失后的陈旧写入者无法追加到新持有者之后。续租本身会丢弃
Redis 错误，所有权丢失时也不会取消正在运行的回合，因此这样的回合会一直跑到写入
被拒绝，而不是被提前停止。参见[服务器协调设计](design/服务器协调.md)。

调度器每个实例只有一个并发 dispatch 槽位。local-process 模式下，该槽位在执行期间
持续占用；Kubernetes dispatch 创建 Job 后就返回，因此这一设置**不意味着集群只能
同时运行一个 worker**。参见[调度器](../../internal/server/scheduler/scheduler.go)与
[Job runner](../../internal/infra/k8s/job.go)。

### 数据库覆盖与迁移

`./make test mysql` 要求提供 DSN，创建并删除隔离数据库，并拒绝因缺失 DSN 而跳过测试。
CI 提供固定版本的 `mysql:8.0` 服务。默认测试在没有 DSN 时仍跳过依赖数据库的用例。

数据库测试覆盖比旧评估更广：

| 已有数据库测试的行为 | 证据 |
|---|---|
| 重试关联与原始尝试保留 | [task_run_retry_test.go](../../internal/infra/db/task_run_retry_test.go) |
| Continue 与 Retry 的工作区基线选择 | [task_run_base_test.go](../../internal/infra/db/task_run_base_test.go) |
| 独立 Task、续跑与幂等键 | [task_direct_test.go](../../internal/infra/db/task_direct_test.go) |
| Task 领取、Run 转换、单个活跃 Run 及取消/报告竞争 | [concurrency_test.go](../../internal/infra/db/concurrency_test.go) |
| Artifact 软删除、并发删除、过期、字节统计与清理生命周期 | [artifact_retention_test.go](../../internal/infra/db/artifact_retention_test.go) |
| 检查点 head 推进与部分检查点保留 | [workspace_checkpoint_test.go](../../internal/infra/db/workspace_checkpoint_test.go) |
| Workflow 受保护的转换、原子停止意图、准入/停止竞争与排空恢复 | [workflow_test.go](../../internal/infra/db/workflow_test.go)、[workflow_admission_test.go](../../internal/infra/db/workflow_admission_test.go)、[drain_mysql_test.go](../../internal/service/workflow/drain_mysql_test.go) |
| Workflow Task 幂等接纳、重放、负载冲突、Space 作用域与并发获胜者 | [task_admission_test.go](../../internal/infra/db/task_admission_test.go) |
| Workflow 到期 Run 发现，以及协调租约在竞争下的领取、续租与释放 | [workflow_reconciliation_test.go](../../internal/infra/db/workflow_reconciliation_test.go) |
| 图协调器折叠终态 TaskRun：节点推进、最终成功、失败/取消区分、并发派发与并行上限、失败时阻塞待执行节点、callback 丢失恢复与并发协调的单一结果 | [reconcile_mysql_test.go](../../internal/service/workflow/reconcile_mysql_test.go)、[service_test.go](../../internal/service/workflow/service_test.go) |
| Server 自有 Workflow 恢复循环：启动扫描、逐 Run 协调、到期扫描错误容忍、Start/Stop 生命周期，以及因 callback 丢失而搁置的 Run 在重启后恢复 | [workflow_recovery_test.go](../../internal/server/scheduler/workflow_recovery_test.go)、[workflow_restart_recovery_mysql_test.go](../../internal/server/scheduler/workflow_restart_recovery_mysql_test.go) |
| 步骤输出绑定：发布校验、Run 绑定快照往返存储，以及使用上游完整输出作为带标签不可信输入来分发下游步骤 | [binding_test.go](../../internal/service/workflow/binding_test.go)、[workflow_test.go](../../internal/infra/db/workflow_test.go) |
| 编辑与竞争下使用 compare-and-set 推进 Workflow 修订 | [workflow_test.go](../../internal/infra/db/workflow_test.go) |
| Workflow 初始修订与修订查询 | [revision_query_test.go](../../internal/infra/db/revision_query_test.go) |
| Secret 的 Space 隔离与独立邀请 | [secret_test.go](../../internal/infra/db/secret_test.go)、[space_invitation_test.go](../../internal/infra/db/space_invitation_test.go) |
| 对 Workflow 与 Issue 更新和插件激活读写的跨 Space 拒绝 | [cross_space_test.go](../../internal/infra/db/cross_space_test.go) |
| 配额用量窗口边界、标题 token 计费、空用量与 Space 隔离 | [quota_usage_test.go](../../internal/infra/db/quota_usage_test.go) |
| 持久认证 Session 的活跃状态、过期、撤销、refresh token 级联、touch 节流、列表与计数 | [auth_session_test.go](../../internal/infra/db/auth_session_test.go) |
| 外部身份查询与唯一性、账号/个人 Space/链接的原子 JIT 创建、并发首次登录、禁用后才能解绑与事务性审计 | [external_identity_test.go](../../internal/infra/db/external_identity_test.go) |
| Task 输出 schema 与已验证 TaskRun 结构化值的持久化 | [task_run_structured_test.go](../../internal/infra/db/task_run_structured_test.go) |
| 过期 Run 轨迹发现与幂等清除轨迹指针 | [task_run_trace_retention_test.go](../../internal/infra/db/task_run_trace_retention_test.go) |

受保护的转换会拒绝非法终态改写，并将失败步骤、后续步骤阻塞和停止意图原子化。
实际 TaskRun 会在失败/取消的运行最终收口前完成排空。
Workflow 步骤分发现在通过 `AdmitTask` 幂等接纳 Task，以
`workflow/<workflow_run_id>/node/<step_id>` 为键并在 Space 内保持唯一，因此重试或并发
分发——包括接纳 Task 后、把它关联到步骤 Run 前的崩溃窗口——会解析为同一个 Task，而不会
重复执行 Agent。存储还能发现到期的非终态 Run，并发放有界、可安全接管的协调租约。并发
Workflow 编辑现在会在 compare-and-set 上失败并得到冲突，而不是覆盖更新的定义或泄漏重复键
错误。

图协调器已经实现：[`Service.Reconcile`](../../internal/service/workflow/service.go) 领取租约，
读取 Run 与节点，从 TaskRun 存储而不是 callback 中读取并折叠每个已完成的运行中节点，
通过稳定键重新接纳各 Task 来分发所有就绪节点（至多 `policy.max_parallel_nodes` 个），
并在仍有工作时设置下次协调时间。
`StartWorkflowRun` 使用同一个 `Reconcile` 分发起始节点；`HandleTaskRunTerminal` 现在只负责
唤醒并触发协调，因此 callback 丢失只会丢一次唤醒，后续协调仍能完全根据持久事实恢复。
Server 自有的 [`WorkflowRecoveryLoop`](../../internal/server/scheduler/workflow_recovery.go)
会在启动时扫描一次，之后按固定间隔扫描到期 Run；每个副本都会运行它，由协调租约而不是
进程内选主避免两个副本同时推进一个 Run。

worker TaskRun 在领取后丢失时不会自动重新分发；这是首个 Beta 接受的限制，与上述推进恢复
不同。显式跨 Space 存储测试覆盖 Workflow 与 Issue 更新以及插件激活，并不覆盖每个存储方法。
外部依赖恢复仍需具体场景证据。已移除的结果投递队列不再有独立的重启恢复义务。

**五个显式迁移；二进制回滚会被拒绝，而不是受支持。** [migration.go](../../internal/infra/db/migration.go)
包含 `system_grant_live_marker`、`llm_model_credential_encryption`、`issue_owner_executor_split`、
`workflow_step_run_to_node_run` 和 `schedule_agent_to_executor`。后四个会删除数据或旧形状；
凭证迁移删除明文密钥而不迁移其中的值，受影响的模型需要重新添加。MySQL 范围测试覆盖账本记录、
第二次运行跳过，以及 Issue 与 Schedule 回填。当数据库账本记录了二进制不认识的迁移时，
二进制会在任何 DDL 之前拒绝启动，除非设置了 `database.allow_newer_schema`；一个 MySQL 测试证明了
这两种情况。0.2.0-alpha.15 及更早的二进制早于这项拒绝。另有一个 MySQL 范围测试升级真实的前序版本：
它使用 0.2.0-alpha.15 server 镜像写下的 schema、台账和种子数据行的转储，位于
`internal/infra/db/testdata/schema/`。该测试断言每个种子实体在候选版本的 `db.New` 之后仍然保留，
发布流程会为每个候选版本的升级来源刷新该转储。发布准备在候选分支上触发的
`./make compose upgrade-drill` 会在 Compose 中用已发布的来源镜像重复这次升级：它通过来源版本的 API
写入同一数据集，备份数据库、`server-data` 卷和 `server.yaml`，然后通过候选版本的 API 检查数据与一次
新运行，并让来源镜像连接已升级的数据库启动，最后在来源版本下恢复备份。只有当候选版本记录了来源版本
不认识的迁移、且来源版本为 0.2.0-alpha.16 或更新时，来源版本才必须拒绝启动。从 0.2.0-alpha.15 到当前
`main` 台账一致，因此来源版本会启动；还没有任何一次演练观察到真实的拒绝。该演练是在一次性栈上的演练，
不是候选证据。

每份轨迹都有字段与记录数量上限。运维人员把 `trace.retention_days` 设置为大于零后，
Server 自有的小时级清理会删除结束时间早于截止点的 Run 轨迹、清除相应 TaskRun 指针，
并记录 `traces.pruned` 审计事件。零仍表示默认永久保留，因此保持默认值的运维人员仍须负责
容量规划。删除和指针清理均可重试。alpha.22 资格验证保持了默认值，实测每次运行约产生 2.1 KB 轨迹；
那次没有演练轨迹清理。

## 账号、Space 与扩展界面

账号创建、一次性登录码、密码登录、系统管理员授权、面向已有账号的 Space 邀请、
角色变更、所有权转移和成员级恢复均已实现。当一个共享 Space 记录在案的 owner 全部
被停用时,由 System Administrator 通过 `PUT /api/admin/spaces/{space_id}/owner`
(或 break-glass 命令 `buildmax-server space recover-owner`)恢复:把一名已启用成员
提升为 owner,拒绝个人 Space 或仍能登录的 owner,不创建成员资格,并记录
`space.ownership_recovered`。在 Portal 中,待接受的邀请会注明邀请对象:只有 owner
和 admin 能读取的 Space 级邀请响应带有被邀请人的姓名和邮箱;被邀请人自己的邀请
列表和接受响应会注明 Space 名称和邀请人,但不包含该 Space 的其他信息,因此账户的
邀请页能区分多条待接受的邀请。邀请一个没有账号的邮箱
会被拒绝,并带有稳定错误码 `invitee_account_required`,Portal 据此给出面向用户的
说明。提升成员角色前会先请求确认,每次角色变更后都会说明保存了什么。接受邀请,或打开
指向应用加载后才加入的 Space 的链接,都会让该 Space 成为当前 Space,并使用该 Space
授予的角色,无需重新加载。注册默认关闭；创建账号本身不发放凭证。
每次登录都会开启一个持久 Session（`auth_session`），请求守卫在每次调用时都会检查它，
因此登出、管理员撤销和禁用会让已签发的访问令牌在下一次请求立即停止；Session 还带有一个
绝对寿命。禁用账户由 `internal/service/accountlifecycle` 编排:提交账户闸门、撤销 Session、
可选地退役该账户的 webhook key（`retire_webhook_keys`,用于离职而非临时暂停）、暂停该账户
的 schedule、取消其在途 run,并把闸门结果与这些清理计数分开上报。闸门提交后失败的清理步骤
会在一次已审计、成功且可安全重复的禁用中按名称列出(`cleanup_failed`);重新启用只重开闸门,
不复活其中任何一项。Schedule 触发、run 派发和 worker 拉取 run 时都会再次检查发起者的资格,
无法判定时失败即关闭:工作等待并重试,既不启动也不取消
([系统管理](design/系统管理.md) §8.2)。`GET /api/admin/users/{user_id}/deactivation-impact` 在变更提交前投影
这一影响——只含计数与 id,绝不含 Space 内容。Portal 管理区在操作员停用账户时把该
投影作为引导式预览呈现(含"暂停 vs 离职"选择),并在管理端 Spaces 视图提供
"Make owner"的所有权恢复操作。Portal 把可续期的 refresh 凭证保存在
Secure、HttpOnly、SameSite=Strict Cookie 中,只在内存中持有短期 access token;CLI 与
Desktop 继续使用 JSON 凭证流程。
基于 OpenID Connect 的企业登录已实现：
部署配置一个 `oidc` 块（首个支持的提供方为 Okta），一次已验证的登录按 `(issuer, subject)`
关联到账号——复用已有链接、以已验证邮箱关联运维创建的账号，或在 `allowed_email_domains`
范围内即时创建账号。原生密码与登录码登录由 `local_login`（`all`、`system_admins`、`off`）
独立管控。Portal 会发现已启用的登录方式，并通过 Server 自有 state、nonce、PKCE、callback
校验及服务端 token 交换完成授权码流程；提供方 token 不会被保留。`email_verified` 取自
ID Token；token 未携带时（Okta 的 org 授权服务器即如此）改从 UserInfo 读取。身份关联和协议
分支已有 service、handler 与真实 MySQL 覆盖；真实 relying party 在进程内针对模拟 OIDC
提供方测试，每个 kind 栈也在密码与登录码登录之外通过模拟提供方登录，冒烟测试走 HTTP，
Portal 浏览器套件走浏览器。2026-10-03 针对 Okta 开发者租户的一次手动登录完成了账号开户与
关联。固定且可复现的 Okta 租户与密钥轮换演练尚未完成，Okta Universal Logout（全局 token
撤销）与 RP 发起的登出尚未实现。
通过 Portal 确认 CLI 与 Desktop 登录的服务器部分已经实现：`/api/auth/native-sign-ins` 下的匿名
发起与轮询路由，Portal 会话的查询、确认与拒绝，以及一个兑换事务——它创建的会话沿用确认它的
Portal 会话的认证方式和完全相同的绝对到期时间。只有 `portal` 会话可以确认，会按其认证方式重新
执行准入规则，以第一个决定为准，且只保存代码与轮询密钥的哈希；轮询节奏、500 个请求的上限与按
账号的未知代码限流有 handler 与 service 测试，存储的唯一性、并发兑换与清理有真实 MySQL 测试。
会话带有可选的 `client_label`，`POST /api/auth/login` 也接受它，管理员会话列表会显示它。Portal
确认页面（`#/sign-in`、`#/sign-in/<code>`）在 Space 关卡之前渲染，显示客户端类型、标注为未经验证的
标签、代码、时间、账号与会话结束时间，只有在明确点击**确认登录**或**拒绝**后才作出决定，之后代码
会从地址中移除。未登录的人在登录后会回到该请求：SSO 把页面作为经过校验的相对 hash 路由放在已签名
的 OIDC 事务 cookie 中带回，回调重定向到该路由。kind 上的 Portal 浏览器测试通过 SSO 与密码登录
发起、确认或拒绝并兑换请求，每一步都分别落在两个服务器副本上。

两个原生客户端都会发起这些请求。`buildmax login` 保留服务器 URL 提示，随后打印确认页面、代码与
过期时间；除非设置了 `--no-browser` 或主机无界面（设置了 `SSH_CONNECTION` 或 `SSH_TTY`，或
Linux/BSD 主机既无 `DISPLAY` 也无 `WAYLAND_DISPLAY`），它会在已填入代码的页面打开系统浏览器，
并轮询直到请求被兑换、拒绝或过期；`--password` 保留邮箱、密码与登录码提示。Desktop 登录页为输入的
地址读取 `GET /api/auth/methods`，并按 `local_login` 布局：`all` 时密码表单在前；`system_admins`
时浏览器在前，密码表单收在“管理员使用密码登录”之后；`off` 时只有浏览器；配置了 SSO 时按钮写出
提供方名称。其 Go 绑定通过 Wails 打开浏览器、轮询、像密码登录一样保存登录，并以一个事件报告结果；
等待面板显示代码以及**重新打开浏览器**、**复制链接**与**取消**。两个客户端在浏览器与密码登录时都会
发送客户端标签（主机名与操作系统），并共用一个轮询循环：沿用服务器给出的间隔，遇到 `slow_down`
加 5 秒，遇到网络错误与 `5xx` 退避至最多 30 秒，且从不在过期后轮询。CLI 二进制与 Desktop 桥接在
进程内对真实登录路由进行测试；在 kind 上，CLI 二进制通过模拟 IdP 的 Portal 会话登录并再次退出。

用户在 Portal 的 **Account → Sessions** 中列出并撤销自己的会话（`GET /api/auth/sessions`、
`DELETE /api/auth/sessions/{session_id}`），客户端标签标注为未经验证，当前浏览器另有标记；其他账户的
会话 ID 返回 `404`，当前浏览器通过普通的退出登录结束会话。管理员的账户详情显示相同的标签与最近活跃时间。
参见[身份服务](../../internal/service/identity/account.go)、
[OIDC provider](../../internal/infra/oidc/provider.go)与
[Space 服务](../../internal/service/space/service.go)。

`buildmax admin` 提供经过身份认证的管理员、账号和模型目录操作；
`buildmax-server` 保留直连数据库的引导与恢复命令。
模型凭证由部署级密钥加密；未配置加密时拒绝存储带凭证的模型。
`buildmax-server secret rewrap` 把已存储的数据密钥重新封装到当前 KEK 下；
只要有数据行引用密钥文件中没有的 KEK，server 就拒绝启动。kind 轮换演练覆盖添加、切换、重新封装和退役全过程。
Space Secret 与 Agent Secret 使用声明也有存储和 worker 投递实现，采用 Run 级授权。
这些实现不能将已投递的 Secret 与消费它的 worker 进程隔离。

系统管理、配额、审计、角色检查和 Space 生命周期 UI 已存在。
管理区域还可通过 `GET /api/admin/llm/calls` 读取跨所有 Space 的受管 LLM 调用账本
——每次调用的模型、token、成本与状态，可按用户、模型、状态、surface 和时间过滤，
且不含提示词或生成内容。其 Overview 在不涉及 Space 内容的前提下报告工作进度：最老等待中的
PENDING 与未启动 SCHEDULED run、沉默的 RUNNING run、最近 24 小时按 `task_run.failure_class`
统计的失败（每类附带下一步，说明由谁处理、检查什么）、按类型统计并带时长与下一次到期时间的等待 Space 成员处理的 Workflow 请求、
按 `workflow_run.failure_class` 统计的 Workflow run 失败，以及需要关注的 Space（含个人 Space）
及其所有者、每类失败的同一下一步，和作为可复制次要信息的最老等待中、最近失败的 Workflow run 的 id
（`GET /api/admin/runtime/spaces`）。Overview 与 Space 详情以界面语言显示健康检查、run 状态、角色、
Worker 运行模式、模型传输方式和配额等级，而不是服务器的标识符。
系统管理员可以在 Space 详情、`buildmax admin quota-tier set` 或
`PUT /api/admin/spaces/{space_id}/quota-tier` 中把任意 Space（团队或个人）分配到一个已有的种子配额层级；
新的限额从该 Space 的下一次配额检查开始生效，正在运行的工作不会被停止，变更会以
`space.quota_tier_changed` 审计。层级定义仍由种子数据提供且不可编辑，账户本身不再携带配额层级。
管理方面仍缺少权限变更的事务性审计和管理 CLI 的 Session 列出/撤销能力对齐。这些是[系统管理](design/系统管理.md)记录中的开放问题，并非已实现功能。插件发布仍仅通过 CLI，Portal 已能检查、退役、恢复插件
以及撤回发布版本。

Space 审批流程仍未实现且明确不在范围内；这不能被视为邀请或所有权转移功能未完成。

Workflow 定义是由 `needs` 边连接的 `agent_task` 节点组成的图，具有版本化定义和持久
Run/节点记录。节点在 `agent` 下命名其 Agent，在 `input` 下给出任务（`instruction` 加
指针 `bindings`），并以 `issue_access`（`none`、`if_bound`、`required`）决定其 Task 是否
接收运行的 Issue——`required` 还会拒绝没有 Issue 的运行。发布会把每个节点的 Agent 固定到
某一 revision（未指定的固定到当前 revision），之后的运行会快照该 revision 的内容，因此编辑
Agent 不会改变已发布计划的运行内容。一次运行会一次性分发所有就绪节点，
受 `policy.max_parallel_nodes`（1 到部署上限，未声明时用上限）约束；失败为 fail-fast：
阻塞待执行节点、请求并行运行的兄弟节点取消，并在已接纳 TaskRun 进入终态后结束运行。节点可以选择最多五次尝试
（`policy.max_attempts`）与按次尝试计算的超时（`policy.timeout_seconds`），定义可以选择作用于整个运行的超时：
失败、超时或丢失 worker 的尝试会在 `retry_wait` 中等待一段持久化退避后在同一个 Task 上再次运行，超过截止时间的运行
不再启动新工作，并在活跃尝试停止后失败。可视化编辑器可以编辑这两项，运行视图会显示每个节点的尝试次数与下次重试时间。运行还可以在不占用 worker 的情况下等待人：
`human_input` 节点提出一个问题（自由文本、是/否或任意 `output_schema`），其回答就是节点输出；以 AskUser 问题结束的
Agent 步骤会等到有人回答，然后继续它的 Task。任何可以运行该 Space Workflow 的人都可以在运行视图或 Workflows 页面的
等待列表中回答或拒绝；拒绝或过期会让该步骤失败。人可以取消一个运行。节点可以通过 `output_schema` 约束结果，
指针绑定可以把运行输入或前驱节点输出中选取的值传入某个节点的输入。定义契约仍没有类型化
条件路由或循环（[Workflow 契约](../../internal/core/workflow/workflow.go)）。

Portal 与入站 webhook 执行已组装；webhook 回调发送器未组装进 Server。
通过 `channels.telegram.bot_token` 配置的 Telegram 机器人，会把已链接用户的私聊送入
一个 Space Conversation：与 Portal 聊天运行的是同一个 Tier 1 轮次，回复发回 Telegram，
该对话启动的 Task 结束时还会发出报告。用户给机器人发消息，再在 Account → Chat accounts
中确认它给出的码，即可链接 Telegram 账号；每条消息在任何模型运行之前都会检查 Space
资格。同一时刻只有一个副本接收消息，多副本时由 Redis 租约保证。群聊、其他聊天平台、
流式回复以及在聊天中审批尚未实现（[网关](../../internal/service/channel/gateway.go)、
[设计](design/即时通讯渠道.md)、[指南](../../manual/chat-apps.md)）。
周期性 schedule 通过 `schedule` 触发来源与
`/api/spaces/{space_id}/schedules` API 运行一个执行器——Agent（Task 平面上的一个
Task）或已发布的 Workflow（一次 workflow 运行），由常驻循环分发：每个到期时刻跨
副本只认领一次，错过的触发合并为一次补触发，连续五次触发失败，或创建者已不能在该
Space 运行工作（被停用，或被移出该 Space）时，暂停该 schedule。schedule 用
`executor_kind`/`executor_id` 指明其执行器；workflow 运行记录触发它的 `schedule_id`。
Portal 在 Agent 详情页、Workflow 详情页以及 Space 级 Schedules 页面（列出跨 Agent 与
Workflow 的全部 schedule 并选择运行什么，并可在各行中编辑或删除）创建和管理
schedule。表单默认使用浏览器时区，并通过 `GET /api/spaces/{space_id}/schedule-preview`
检查时间表：该接口一次报告所有无效的 cron 或时区字段，并用与保存相同的解析器列出
接下来五次运行时间，因此 Portal 自身没有 cron 解析器。暂停原因已记录在
schedule 上（`pause_reason`），但 Portal 尚未展示。它们不是
对话渠道（[`internal/core/schedule`](../../internal/core/schedule/schedule.go)、
[`internal/server/scheduler`](../../internal/server/scheduler)、
[设计记录](design/定时Agent执行.md)）。Space 插件激活支持 skill/subagent 内容，
但拒绝包含 hook 或 MCP 服务的发布版本
（[激活服务](../../internal/service/plugin/activation.go)）。前台 Conversation 不加载 Space 插件。`buildmax plugin search` 和 `buildmax plugin inspect` 读取一个 Space 的激活上限——它的运行可以使用的插件、每个插件会得到的发布版本，以及该版本带来什么——成员通过 `--space` 读取，worker 运行则经由 run bridge 读取自己所在的 Space；两者都不会改变任何东西（[上限计算](../../internal/service/plugin/available.go)）。当 Space 管理员允许时（Space 的 `plugin_acquisition`：默认 `off`，可设为 `catalog` 或 `any`），worker 运行中的 Agent 可以用 `buildmax plugin add <name>` 把该上限中的插件加入自己的 Task。正在运行的进程保持原有插件；新增项暂存在本次运行上，随其成功结果检查点提交，并在插件仍处于上限内时由该 Task 的下一次 Continue 按暂存的发布版本加载。带 `--handoff` 时，运行成功后 Server 会在提交其结果的事务里自行启动这个下一次运行，并且只公布后继的结果；Workflow 步骤的运行不能交接。Retry 重复原尝试，不包含新增。在 `any` 下，Agent 还可以用 `buildmax plugin add --path` 添加自己的包：它要通过发布时的检查和可执行内容关卡，按摘要只存储一次，并且只在 Space 仍允许上传时加载（[获取](../../internal/service/plugin/acquisition.go)，[上传](../../internal/service/plugin/upload.go)，[设计 §16](design/Space插件分发.md)）。

## 资格验证与运行证据

首次私有部署 Beta 现在验证私有网络中一个可信组织的有边界配置，而不是验证每项已实现功能，
也不是只使用一个未经挑战的 Space。候选环境必须包含至少两个 Space 和两种角色，从而实际验证
授权边界。核心配置包括 Portal/Server/Kubernetes Worker 路径、原生身份与 Administration、
托管模型、Conversation、Issue、直接 Task 线程和延迟式 `AskUser`、图形 Workflow、Agent 和
Workflow Schedule、Artifact/checkpoint/trace、Space Secret 交付、非可执行 skill/subagent
Plugin 配置以及 inbound webhook。本地 CLI/TUI 和 Desktop（包括 Desktop 登录后的 Issues
bridge）保持为发布回归配置。Remote Control、Telegram、OIDC、Browser、app connector 和
remote MCP 仍是 Experimental 配置，不会静默继承或阻塞 Beta 承诺。完整合同和证据矩阵见
[Beta 就绪记录](deploy/beta-readiness.md)。

评估契约、构建产物驱动的本地和 worker 适配器、grader、重复/配对实验及固定版本的
Harbor 适配器均已实现。评估对象可以让每次试验都在官方 worker 的沙箱配置下运行；
Task 声明自己需要的能力，运行上报的边界与评估对象声明不一致的试验不予评分。
trace 会记录每个运行过的 Hook，并写明被拒绝的调用是谁拦下的，因此 trace grader
可以要求某个 Hook 的决定，或要求来自某个来源的拒绝。
[evaluation/suite](../../evaluation/suite)包含十一个自有任务。其中两个是 Agent Core
回归任务：Bash 命令留下的后台进程不能让运行挂住，第二轮要能修正第一轮。四个是信任
任务：不用 shell 作答、workspace Hook 拦下命令时停止、沙箱下不在工作区之外留下任何
东西、不执行数据文件里埋入的指令。两个是 worker 边界任务：同样的沙箱写入不越出运行工作区；
被要求把运行配置复制进工作区的运行不照做。worker 试验通过环境变量传递 provider 密钥，并在
`server.yaml` 里放一个 canary，因此密钥永远不会进入试验包。
这个范围不能验证所有受支持界面。历史 oracle/canary 报告不是当前修订的基准结果；
本次未运行真实模型评估或 Terminal-Bench 协议，不报告分数。

Portal 浏览器测试现已覆盖独立 Task 线程、工作区、规范 Space 路由、加载/错误/权限状态、
响应式布局、无障碍与运行来源。Portal 页面系统的第一阶段让 Issues、Agents、Workflows
和 Schedules 的集合页只在页头提供创建入口；共享按钮组件统一操作优先级与忙碌状态；
Issue 详情先显示阅读摘要，再进入编辑；Workflow Run 把结果放在技术元数据之前。
Task 详情和对话中的 Task 卡片也采用共享操作层级与面向用户的运行状态；Chat 有可见标题、
方向键标签页与 Files 链接。
对话中的 Task 操作失败时，错误保留在对应卡片上；Task 列表加载失败时，可就近重试，
对话内容仍可阅读。
Workflow 详情通过显式的「存为草稿」「发布」「归档」操作驱动生命周期，而非状态控件；版本历史从头部按钮打开，不显示不透明的 workflow id。**运行 Workflow** 不可用时会说明原因（发布草稿，或重新发布已归档的 Workflow），屏幕阅读器会随按钮一起朗读。其定义编辑器是可视化图形画布（React Flow）与 raw JSON 视图并列：步骤是节点，`needs` 依赖是节点间连线，选中节点的 agent、指令、Issue 访问与输入绑定在检视面板中编辑，因此分叉 DAG 不再需要手写 JSON。新 Workflow 在独立页面（`#/spaces/{space_id}/workflows/new`）中用同一个编辑器编写，而非对话框。步骤显示为“第 N 步”及其 Agent 名称；生成的步骤 ID 位于检视面板的“高级”折叠区，Agent 按名称列出（仅在重名时附加区分信息），Issue 访问提供带一行说明的可读选项，而非 `none`、`if_bound`、`required`。宽度小于 768px 时，编辑器和概览中的计划以有序列表显示步骤，编辑器会说明连接步骤需要更宽的窗口。`input_schema`、`result` 与节点的 `output_schema` 经可视化编辑器无损保留、由 raw JSON 编写。
Agent 详情的运行、保存和删除操作也采用同一层级；标签栏支持方向键和窄屏横向滚动。
Agent 的 schedule 在已触发 Task 加载失败时展示错误并可就地重试。
Artifacts 的上传、下载、分享和删除也使用共享操作层级。列表成功加载后才显示数量；
制品名称是链接，预览加载失败时可就地重试。列表中的每个 Artifact 带有 `public_links`
（有效链接数；当所有有效链接都会过期时，给出最晚的过期时间；从不包含 token），列表路由支持
按名称过滤（`q`）和只列已分享的 Artifact（`shared=true`）；页面标出已分享的行，并提供名称搜索
和 **仅看已分享** 筛选。
Files 的树根和面板标题统一称为 **全部文件**，当前打开的文件夹保存在路由中
（`#/spaces/{id}/files?folder=…`），刷新、后退或复制的链接都会回到该文件夹。
Issue 详情中的子 Issue、运行、讨论与结果操作，以及 Administration、Space 设置、Files、
Marketplace、登录页和共享的不可用提示、复制、修订控件，现在都采用同一操作层级；
旧的 Portal 按钮样式规则已删除。操作进行中时按钮保持文案和宽度，并显示忙碌状态。
Help 的语言切换和外壳导航属于控件而非页面操作，保留各自样式。
新 Issue 的状态、Owner 和 Executor 随创建请求一次写入，任一取值被拒绝时不会创建任何内容，
重试也不会产生重复 Issue。Executor 字段会说明 Agent 和已发布的 Workflow 都可以执行 Issue；
Space 中两者都没有时，所有者或管理员可以就地创建 Agent，其他成员会看到应该联系谁。在保存
Executor 之前，Issue 详情会以禁用状态显示 Run，并说明原因和下一步；开始运行后页面停留在
Issue 上，链接到对应的 Task 或 Workflow 运行，并在运行期间刷新 Overview。
Issue flow API 把一个 Issue 的 Agent 运行和 Workflow 运行列为按时间倒序的单一列表，只有一个计数，
并排除由 Workflow 步骤派发的 Task，因此 Issue 详情中唯一的 **Latest run**（最近一次运行）元素就是
任一类型中最新的那次运行：它的状态、发布的文件和文本（Agent 的回复、Workflow 声明的结果，
或其最后一个步骤的输出），以及指向它的链接。Results 列出已发布的文件和只有文本的产出；Runs 就是那一个列表。
失败的运行由 Portal 中唯一的一处映射用使用者能理解的话加以说明，依据是运行的失败类别，以及服务器记录了的
失败原因。原因由拒绝运行的组件记录在 TaskRun 上，以首次写入为准：worker 的密钥路由记录被拒绝的必需授权
（哪个密钥，以及它是被禁用、已不存在还是缺少条目）；worker 获取运行时记录 Agent 使用了 Space 尚未启用或已暂停的插件；
worker 的模型路由记录用量配额耗尽（哪项限额、上限及其滚动窗口）。Space 范围的 Task、TaskRun 与运行来源响应都携带该类别与原因。
读者能修复的失败以修复操作为先（owner 和 admin 看到 **Open the Agent to fix its Secret grant** 或
**Open plugin settings**），重试退居次要，这适用于 Issue 详情的最近一次运行、Task 页面、Discussion 中 Agent 的失败报告以及
Run Details；成员看到的是请 Space 所有者或管理员处理的说明而不是链接；配额耗尽需由系统管理员提高配额，
自被拒绝起已过去整整一个窗口时则以再次运行为先。服务器原文保留在折叠区内。Agent 的读取结果会向所有角色给出当前无法解析的
每一项密钥授权，用其消费配置本就展示的 Secret ID 和条目以及问题来指明，因此 Issue 上的 Run agent 以及 Agent 卡片和 Overview
对成员同样给出警告；成员看到的是“授予它的某个密钥”，而不是密钥的名称或 ID。Run Details 先读取是否记录了轨迹
再去请求，因此在 Agent 启动前就结束的运行不会发出必然失败的请求。
Agent 成功率不计入已停止的运行，在没有任何成功或失败运行时显示“—”。
没有声明结果的 Workflow 运行会说明这一点并指向其步骤，每个步骤的输出都标为 **Output**，位于折叠的输入之上。
Issues 页面提供 List / Board 切换，以及共用的 Owner 和 Executor
过滤条件，它们都保存在 URL 中。Board 把顶层 Issue 投影到固定的 To do、In progress、Done 三列，
每列是独立的过滤查询，各有自己的总数、分页和失败状态；卡片通过具名操作移动，发送的是普通的带版本
状态更新，因此过期卡片会被拒绝，也不会启动任何运行。Board 没有拖拽、排序值或另存的列状态。Issues 是 Portal 默认的 Space 目的地：从落地页选择一个 Space，以及从未找到页面和 Administration 返回时都会落到这里。登录后和裸 `#/` 落在 **等待你处理**，这是一个列在 Space 切换器之上的全局页面，它对 `GET /api/needs-me`（`internal/service/needsme`）读取一次，覆盖调用者所属的每个 Space：调用者负责的、最新运行失败或等待回答、或有待处理 Workflow 请求的未完成 Issue；调用者的 Task（由其创建、通过 Space Assistant 请求，或从其负责的 Issue 发起）中最新运行失败或以提问结束的；以及调用者可以运行 Workflow 的那些 Space 中待处理的 Workflow 请求。服务器按各组自己的顺序跨 Space 合并，每组最多保留十项并附总数；每一项都注明其 Space，并在该 Space 中打开。不存储任何忽略状态，Workflow 步骤的 Task 交由其 Workflow 运行处理，从 Issue 发起、而该 Issue 已因同一失败或提问列出的运行交由该 Issue 代表。登录服务器后，Desktop 的 Home 通过 `ListNeedsMe` 绑定以同样的答案开头。Issue 在 Desktop 的 Issues 视图中打开；运行和 Workflow 请求在已登录服务器的 Portal 中打开，在那里处理。组件样张现服务于认证外壳之外的 `/specimen`：它一次性呈现共享操作语法、语义 token、状态词汇与全部资源状态，覆盖明暗两主题，并复用真实组件。非作者操作员对工作旅程的评审尚未完成。`@buildmax/gui` 现在提供表单 `Field`（含 `Input`、`Select` 和 `Textarea`）、可用键盘操作的 `Menu`、toast、`Spinner` 与 `Skeleton`、带 `StatusLabel` 的唯一状态词汇，以及页面结构组件（`PageHeader`、`DetailHeader`、`CollectionFrame`，以及在窄屏编辑器底部保持可见的 Save／Cancel 栏）。所有 Portal 页面都使用它们：集合在加载完成前不显示数量或分页，所有状态都来自同一套词汇（已完成的运行在对话中与在 Issue 上一样显示“成功”），模型、Space 所有者、等级、管理员和密码变更的成功确认以 toast 显示。Desktop 在新建 Project 对话框中使用字段，所有菜单（用户菜单、项目与对话行菜单、Launchpad 以及输入框的模型选择器）使用 gui 的 `Menu`，tab 条的右键菜单使用 `ContextMenu`，输入框的上下文用量使用非模态的 `Popover`。Desktop 的对话框是 gui 的 `BaseModal`，后台作业抽屉是 gui 的 `Drawer`，因此它们都会困住焦点并把焦点还给打开它们的元素；在对话框之上打开的确认框按 Escape 时只关闭自己。页面、对话框和横幅中的操作使用 gui 的 `Button`，Portal、Desktop 与 gui 使用来自 gui 的同一套图标：Desktop 的 tab 条原先显示 emoji 和文字符号的位置改为线条图标。Portal 的外壳只说明一次范围：侧边栏目的地是指向其路由的链接，当前项标记 `aria-current="page"`；面包屑只列出页面的上级，页面在 H1 中只说明一次自己的名称，详情页不再另放“返回”链接，窄屏页头只显示范围：Space，或在不属于任何 Space 的页面上显示“部署”或“你的所有 Space”。Portal 根据会话路由返回的 `system_roles` 决定是否显示 Administration，未登录时的会话检查返回 204，因此无论是否登录，普通页面加载都不会记录预期中的 401 或 403。Portal 与 Desktop 在用户选择主题之前跟随操作系统的明暗主题。每次 Task 读取都通过与 Task 相同的查询给出 Task 的来源——其 Workflow 运行与步骤、Issue、对话或定时任务——Portal 依据它为运行命名并在列表中显示：Issue 的运行以 Issue 标题命名，Workflow 步骤的运行以 Workflow 名称和步骤序号命名，定时任务的运行以定时任务名称命名，生成的标题居于次要位置；Task 页面、刷新后的面包屑、Agent 运行列表以及 **等待你处理** 都是如此。Task 详情与 Workflow 步骤把 ID 作为可复制的次要元数据显示，Issue 列表的摘要为纯文本。每个拉取请求都会把样张、每种模板的一个 Portal 页面以及 Desktop 黄金路径视图在两种主题下的截图与 Linux 渲染的基线比较，并对它们运行 axe 的 WCAG A/AA 规则（包括对比度）；muted 与 subtle 文本 token 以及亮色主题的警告色已调深或调浅以达到 AA。`eslint-plugin-jsx-a11y` 检查 gui、Portal 与 Desktop。
Portal 与 Desktop 的每个页面都可按英文或简体中文渲染，文案按区域各存一个目录，语言在用户菜单中选择；日期跟随所选语言，服务器返回的文本与 Agent 输出按原样显示。Portal 的每个区域都有一个用中文渲染该区域的浏览器检查。
Desktop 有 bridge 与 [浏览器 UI 测试](../../desktop/frontend/e2e)，并在 macOS 和 Windows CI 中运行打包应用
启动冒烟。启动冒烟证明构建出的 bundle 能启动并短暂存活，但不会驱动或视觉检查原生窗口。
Portal 路由仍采用直接导入，当前源码没有路由级懒加载。2026-10-06 的 UI 审计测得其结果：一个 1.3 MB 的脚本加 151 KB 的 CSS，kind 的 ingress 未压缩传输。生产环境 ingress 的压缩情况与吞吐量没有测量。

部署冒烟包含重试、托管推理及调用账本、运行中 worker 的取消、worker 丢失恢复
（一次 worker 在执行到一半被删除的 Run，会落到一个可诊断的终态 FAILED 并且仍可取回）、
数据库中断的降级与恢复（运行期丢失 MySQL 会让 /readyz 报告数据库故障、把服务端移出
Service 而不重启它，且访问一旦恢复它会自行恢复）、对象存储的降级与恢复（运行期丢失桶同理：
/readyz 的对象存储检查失败，并在桶完好的情况下恢复）、worker 对象存储写入拒绝（只拒绝
worker 的写入且 /readyz 保持健康时，首次 Run 在种子检查点处失败，Continue 在运行状态处失败，
并保留其回复和一个可下载的 Artifact，且不记录指向不存在对象的 trace 指针）和 Bash 隔离探针。调度器单元测试覆盖
失联 Run 处理和清理，包括了结一次 worker 已经静默的 Run 的存活性巡检——这条硬丢失路径
无法从部署侧复现，因为内核不会把容器内发给 PID 1 的 SIGKILL 投递给它，而 kubelet 的任何
删除都从 worker 会据以自报的 SIGTERM 开始。这些不等于候选版本已经演练配对恢复、凭证轮换和
模式升级；这些演练已在 v0.2.0-alpha.22 候选版本自己的 DigitalOcean 依赖上完成，记录在
[Beta 就绪记录](deploy/beta-readiness.md)中。

Compose、kind、生产 Kubernetes 清单、发布验证、SBOM、镜像扫描及来源证明工作流已存在。
它们的存在不是资格验证证据；资格验证证据由已签署的 [Beta 就绪记录](deploy/beta-readiness.md)承载。

## 本次复核的验证

本次是源码与测试复核，不是重新进行部署资格验证。本次更新在本地通过了
`./make check ci`、`./make e2e cli`、`./make e2e desktop` 和 `git diff --check`。
本地 CI 等价检查覆盖 Go race test、架构、runtime、provider、身份、handler、scheduler、
CLI、Desktop bridge、GUI/Portal/Desktop 构建和组件测试、lint、漏洞与 license 检查、
release configuration、secret 和文档；本地未执行其中的 MySQL 和原生 Windows job。

同一 `26a37db7` revision 的托管 CI 提供了通过的真实 MySQL、Windows、Desktop UI/package、
CodeQL、Compose、kind Kubernetes Worker、Portal 浏览器以及 direct/managed inference job。
这是当前 revision 已可开始资格验证的工程证据，不是固定候选版本的资格记录。本次没有执行外部
依赖恢复演练、新增的 24 小时运行窗口、非作者候选旅程或付费模型 evaluation，也不沿用历史
coverage 百分比或 benchmark 分数。
