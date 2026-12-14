# BuildMax 路线图

> **英文原文：** [BuildMax Roadmap](../ROADMAP.md)
>
> **读者：** 用户、运维人员与贡献者 · **状态：** 当前有效 — Alpha
> **最近复核：** 2026-12-12
>
> 本文是英文原文的简体中文镜像；如有差异，以英文原文为准。

BuildMax 是面向本地工作与私有 Space 部署的开源 Agent runtime。
CLI/TUI、Desktop 和 Server/Portal 使用同一个 Go Agent Core。
使用本地工具不需要部署 Server。

**下一个里程碑是可靠的私有部署 Beta：** 运维人员能够依照文档完成部署、
执行工作、理解故障并恢复服务。v0.2.0-alpha.22 候选版本已于 2026-10-04 通过这一门槛，
豁免与已接受的限制见 [Beta 就绪记录](deploy/beta-readiness.md)。此后的 v0.2.0-alpha.23 至
v0.2.0-alpha.26 均未经过资格验证。在切出 Beta 版本之前，
发布版本号仍沿用 Alpha；本路线图没有承诺日期，发布准备程度取决于证据，而非已实现功能的数量。

## 一览

| 阶段 | 用户能获得什么 | 当前情况 |
|---|---|---|
| Alpha 已可用 | 在本地或私有 Space 中运行 Agent，使用托管模型、后台与定时工作、共享结果与诊断轨迹。 | 各项能力的限制不同，参见[当前状态评估](current-state.md)与[用户手册](../../manual/introduction.md)。 |
| 下一步：私有部署 Beta | 能够信任 worker 边界、受支持的 Server 拓扑、持久化与恢复流程。 | R0 至 R3 均已关闭：2026-10-04，v0.2.0-alpha.22 候选版本在 DigitalOcean 上通过 Beta 资格验证，证据已发布在 Release 上。尚未切出 Beta 版本，此后直到 2026-12-07 的 v0.2.0-alpha.26 的各发布版本均未经过资格验证。 |
| 后续：依据证据扩展 | 更丰富的 Workflow、集成与本地体验，解决已得到验证的用户问题。 | 候选方向，不是发布承诺。 |

路线图负责优先级、顺序与发布门槛。实现证据放在[当前状态](current-state.md)，
设计理由放在[设计记录](design/设计文档索引.md)，发布验证放在
[Beta 就绪记录](deploy/beta-readiness.md)。已通过的工作拆分成的可独立执行单元
放在 [backlog](../backlog/README.md)。“已实现”不等于通过真实部署验证。
旧设计中的 P0–P4 是历史能力分组；当前工作以以下 R0–R6 优先项为准。

## 当前优先顺序

R0 已关闭受支持的 worker 契约，R1 已关闭持久状态正确性，R2 已关闭长期运行与恢复闭环。
R3 已于 2026-10-04 依据文档中的运维流程验证了一个不可变候选版本 v0.2.0-alpha.22。
R4–R5 是 Beta 之后、由证据驱动的工作，不是藏在发布路径中的前置条件。
R6 于 2026-10-05 开启，原因是 Portal 与 Desktop 的体验尚未经过实现者以外的验证，
已于 2026-12-12 关闭。Beta 现在等待重新验证一个包含它的候选版本。
这些是优先级，不代表每项都已有负责人正在开发。

下面每个优先项都以机器可读的 `**Status:**` 行开头——取值为 `open`、
`in-progress`、`candidate-proof-remains` 或 `done`——供 `./make board` 报告，
并由架构测试强制。它只是一词定位；随后的正文仍承载真正的细节与 `完成标准`。

### R0. 关闭受支持的 worker 契约

**Status:** done

**已完成。** 官方 worker 镜像选择并探测 worker 沙箱基线；Bash 隔离、进程限制、
hook 传输策略、worker API 隔离、轨迹边界展示和已解析 Plugin 展示均已实现。受支持
的无人值守 worker 配置失败关闭地禁用 stdio MCP：解析到的 stdio server 在装配期、
在命令运行之前让运行失败，该处理在 TaskRun 诊断信息中于运行边界旁清晰可见。每项
控制都在[信任保障](design/信任保障.md) §6.1 映射到其证据：Bash 隔离与 worker API
隔离经真实部署 worker 路径证明（部署冒烟的 `assertWorkerSandboxConfines` 与 kind
的 worker-API 边界检查），stdio MCP、进程限制与 hook 控制则在各自执行的层面、于同
一已证明为真实的 worker 配置上证明。

**证据已记录：** 没有 stdio MCP 子进程在受支持 worker 配置所声明的边界之外运行；
必要的强制机制不可用时失败关闭；实际边界与 MCP 处理在 TaskRun 诊断信息中清晰可见；
部署证据以信任保障 §6.1 记录的层级覆盖这些声明。Pod 级目的地控制与外层 runtime
沙箱仍是首个 Beta 明确接受的限制，而非 R0 门槛。经由运维旅程的完整不可变候选资格
认证属于 R3 与 [Beta 就绪记录](deploy/beta-readiness.md)，二者仍未关闭；R0 关闭
worker 契约并不代表已通过它们。

设计：[信任保障](design/信任保障.md)、
[worker API 网络边界](design/Worker API网络边界.md)与
[沙箱边界](design/沙箱边界.md)。

### R1. 关闭持久状态正确性缺口

**Status:** done

**已完成。** Redis 模式提供共享流、连接事件和 Conversation 回合租约，参考清单运行
两个协调后的 Server 副本。Workflow run 与 step-run 转换使用带保护的 compare-and-set
写入，失败步骤的收口也已原子化。消息历史写入已执行租约 fencing，陈旧写入者会被拒绝
而非损坏会话。任务不再因其生成标题所花的 token 而被拒绝，因此在 run 额度之内的 space
不会再因 token 拒绝而留下孤立 Conversation。线性 Workflow 前身已实现持久化协调：一个
由 Server 拥有的恢复循环从持久化状态中扫描到期的 run，因此 callback 丢失或重启不再让
其搁浅，并已用真实 MySQL 验证。

**已记录证据：** 完成标准所要求的部署级候选演练现已存在。由 `./make kind smoke` 对着
两副本 + Redis 的 kind 栈运行的 [`kindCoordinationProbe`](../../tools/mk/coordination_probe.go)
手动驱动两个副本，证明完成标准所指的投递、串行化与恢复：一个任务的 worker 输出能到达
在任一副本上打开的流；一个在某副本上持有会话租约的回合，会让在另一副本上发起的回合
在它释放前无法到达模型；以及在 Redis Pod 重启后两者都能恢复。旧持有者不能提交写入
（fencing），被拒绝的工作不留下孤立记录（标题 token 修复），持久工作在中断后收敛且不会
重复执行（由 Server 拥有的、用真实 MySQL 验证的协调循环）。把失租信号传递给正在运行的
回合以及 Server 滚动更新演练仍属未决，但它们是 R3 部署资格验证的问题，而非持久状态
正确性缺口；R1 关闭并不断言完整的不可变候选资格认证，那仍归属 R3 与
[Beta 就绪记录](deploy/beta-readiness.md)。

设计：[服务器协调](design/服务器协调.md)与
[Workflow runtime](design/Workflow运行时.md)。

### R2. 约束长期运行并完成恢复闭环

**Status:** done

**测试基础设施已实现；生命周期证据待补齐。** MySQL scope 已在修改 Go 代码的 pull request 中运行，
覆盖关键授权、TaskRun 状态、检查点、Artifact 与 Workflow 转换行为。部署冒烟覆盖正常
执行、取消，现在还覆盖 worker 丢失恢复：一次 worker 在执行到一半被删除的 Run，会落到
一个可诊断的终态 FAILED，并且仍可取回。该演练走的是一次滚动更新、驱逐或节点排空所采用
的优雅终止路径；由存活性巡检了结的静默硬丢失路径无法从部署侧复现，改由存储层测试覆盖。
部署冒烟还覆盖数据库中断的降级与恢复：运行期丢失 MySQL 会让 `/readyz` 报告数据库故障、把
服务端移出 Service 而不重启它，且访问一旦恢复它会自行恢复；对象存储同理：运行期丢失桶会让
`/readyz` 的对象存储检查失败，并在桶完好的情况下恢复。它还会在服务端路径保持健康的同时
只拒绝 worker 的对象存储写入：种子或运行状态被存储拒收的 Run 会以 FAILED 结束，原因点明
被拒绝的写入，保留其回复以及经服务端发布的 Artifact，并且不记录指向不存在对象的 trace
指针。服务端现在会按运维设定的窗口过期持久化的运行轨迹，默认永久保留并记录每次清理。
不支持二进制回滚：数据库被更新版本迁移后，二进制会拒绝启动，恢复方式是配对恢复。该
MySQL 作业还会升级真实前序版本的模式与数据，即声明的升级来源的 server 镜像写下的
转储。凭据轮换已有[操作手册](../deploy/credential-rotation.md)和 kind 演练
`./make kind drill rotation`：JWT 密钥、数据库密码、对象存储密钥、托管模型密钥与 KEK
分别通过修改 Secret 并滚动发布完成轮换，旧值均被拒绝，会话通过刷新恢复，已存储数据保持
完好，唯一实测中断是跨越 JWT 轮换的执行中 Run，被结算为 FAILED。配对恢复已有
[操作手册](deploy/backup-restore.md)和 kind 演练 `./make kind drill restore`：静默后先
`mysqldump --single-transaction`、再 `mc mirror` 备份，清空数据库、存储桶与服务端命名空间，
用原始 KEK 恢复，`storage verify --checksums` 无任何发现，API 指纹、行数与对象摘要均未改变，
并实测恢复时间。kind 演练不算候选版本证据。发布准备会触发 Compose 升级演练：它演练前序版本镜像
升级到候选版本，随后让旧镜像连接已升级的数据库启动，并通过恢复升级前的备份完成恢复。这同样只是
演练，不是候选证据。随后 v0.2.0-alpha.22 候选版本在自己的 DigitalOcean 依赖上验证了配对恢复、自身的升级和凭据轮换（R3）。

**已由 alpha.22 资格验证关闭：** 在候选版本自己的依赖上完成数据库与存储桶配对恢复、从前序版本二进制
出发的升级，以及候选版本上的凭据轮换。轨迹存储已依据实测增长做了容量规划；首个 Beta 期间豁免磁盘和 bucket 监控。
[配额窗口](https://github.com/icloudbb/buildmax/issues/498)与跨 Space 存储层作用域的真实
MySQL 覆盖，以及部署级的 worker 丢失演练、数据库中断演练、对象存储就绪状态中断/恢复演练与
worker 对象存储写入拒绝演练，均已完成。删除针对已移除机制的计划，包括旧结果
投递队列；不要为了检查表重新引入机制。

**完成标准：** 长期运行部署的轨迹存储有边界，或具有明确的容量规划；关键持久化路径
具备真实数据库回归测试；候选版本具有故障、恢复、升级、回滚与轮换的持久证据。

设计：[验证计划](../design/verification-program.md)与
[端到端测试](../design/end-to-end-testing.md)。

### R3. 验证一个私有部署候选版本

**Status:** done

**已通过资格验证：v0.2.0-alpha.22 于 2026-10-04 通过。** 账号引导、登录码恢复、Space 成员管理、
托管模型、直接和 Issue 关联的 Task、包含人工请求和 retry/timeout policy 的图形 Workflow、
Schedule、Secret、受支持的 Plugin
配置、Artifact、轨迹、用量、审计、Compose/kind 和生产参考均已存在。这些都不能替代
使用外部依赖，对拟发布的不可变 Server、worker 与 Portal 制品进行验证。扩展后的就绪
合同可以暴露小型产品缺口；当缺口阻止文档规定的核心旅程或运维诊断时，它就是 R3 工作。

2026-10-02 在 DigitalOcean 上的演练从 v0.2.0-alpha.18 开始，发现的缺陷已在
v0.2.0-alpha.21 之前修复。2026-10-03 在 v0.2.0-alpha.22 上完整重跑，在同一个发布版本上
演练了每个门槛（包括 2026-10-04 结束的 24 小时运行窗口），没有发现产品缺陷，也没有失败的条目。项目负责人豁免了非作者运维人员旅程、数据库密码轮换以及磁盘和 bucket 监控，将其余部分通过的条目作为限制接受，并于 2026-10-04 签署结论；脱敏后的证据包已发布在 Release 上。

**下一步：** R6 已完成，接下来重新验证一个后续候选版本，并从它切出 Beta。门槛验证的是
拟发布的不可变制品，而 v0.2.0-alpha.23 至 v0.2.0-alpha.26 带来了未经验证的 Portal、Desktop、
登录与安全更新。2026-12-03 项目负责人选择这条路，而不是从已验证的 v0.2.0-alpha.22 制品切出
Beta，使首个 Beta 包含这些安全更新与改造。被豁免的监控在首个 Beta 期间仍是开放项。
只修复流程实际暴露的缺口。
2026-09-28 的运维演练表明，诊断流程无法从 Administration 察觉停滞或失败的工作；
运行时运维元数据（[系统管理](design/系统管理.md) §13 M7）现已补上这一缺口。
配额层级分配阻塞了配额拒绝旅程（否则只能在 MySQL 中修改层级），因此现已构建。
事务性权限审计和管理 CLI 的 Session 能力对齐，除非阻塞这一结果，否则仍是该记录中的开放问题。

**完成标准：** Beta 就绪记录的每个必要条目都有持久证据，失败与接受的限制清晰可见，
资格验证运维人员、工程负责人和发布负责人共同签署结论。

设计：[Space 成员生命周期](design/Space成员生命周期.md)与
[Space 治理](../design/space-governance.md)。

### R4. 衡量 Beta 门槛之外的产品质量

**Status:** in-progress

**Beta 之后；框架已实现但覆盖有限。** 四个 BuildMax 自有任务与一次外部单任务
canary 只能证明评估链路成立，不能证明平台整体可靠，也不构成 Terminal-Bench 分数。
公共基准覆盖面不是验证私有部署契约的前置条件。

**下一步：** 根据观察到的失败扩充产品自有的本地、worker、Conversation、信任边界
与部署场景，单独采集性能与长时间运行证据。先运行固定版本的 Harbor canary，再运行
完整基准协议；只有完成协议并披露条件后，才能发布分数。已拆好的切片在 backlog 中：评测 subject 的
[沙箱与能力声明](../backlog/10-eval-subject-sandbox-and-capabilities.md)、trace 中的
[hook 执行与拒绝来源](../backlog/20-trace-hook-execution-and-denial-source.md)，以及
[Agent Core](../backlog/30-eval-core-regression-scenarios.md)、
[信任边界](../backlog/40-eval-trust-scenarios.md)与
[worker 边界](../backlog/50-eval-worker-boundary-scenarios.md)任务。

**完成标准：** 产品改动可以在代表性、可复现的场景中比较，并明确报告不确定性、
失败与限制。

设计：[评估系统](../design/evaluation-system.md)。

### R5. 依据证据深化产品能力

**Status:** open

**后续方向；范围取决于需求与验证结果。** 持久 Workflow 状态协调、图执行和
类型化数据绑定已实现。失败和步骤取消现在会在 Workflow 结束前排空实际 TaskRun，
并具备原子 Task 准入/节点链接以及停止意图的重启恢复。候选工作包括条件路由、更多聊天平台适配器、可执行 Space 插件、
Portal 性能、Desktop 应用内定时任务之外的自动化和吞吐量。第一个真实渠道适配器已交付：按照
[即时通讯渠道](design/即时通讯渠道.md)设计，Telegram 私聊可以进入 Space Conversation；
该设计的后续阶段（飞书与群聊、流式回复、Remote Control 推送、更多平台）仍由需求驱动。
[Space Assistant](design/空间助手.md)已被接受：Space 在自己的 bot 上发布一个服务前门，
以 Space 所属的 service account（服务账号）身份派发由其 Agent 与 Workflow 组成的名册，
并只向 Space 之外的请求者释放契约约定的结果字段。维护者选择在没有具名采纳团队的情况下
构建其验证切片，该切片已构建完成，见[当前状态](current-state.md)。
解决具体问题的 CLI/TUI 与 Desktop 改进仍然受欢迎；Beta 的重点不意味着 Portal 是唯一产品。

[Agent 浏览器能力](design/Agent 浏览器能力.md)作为一项本地能力已被接受并正在
实施：一个 Go 自持的 Chromium over CDP，让 Agent 针对真实渲染页面验证变更，
已在 CLI 上以 headless 交付、在 Desktop 上以可见窗口交付，并可在 Desktop 工作区
tab 中只读实时查看页面；worker 在出口沙箱问题解决前保持关闭。交互式接管与托管浏览器
下载仍待完成。它的证据门是可移植的跨平台交付与该记录中的信任边界，而非需求——
同类产品已发货此工作流。

[Remote Control](design/远程控制.md) 已交付前四个阶段：以 `--remote-control` 启用的
本地 CLI/TUI Session 可以在另一台设备上通过 Portal 按 turn 逐个观察、发送提示、审批并
停止，而执行始终留在本机。带逐设备信任的推送通知以及 Desktop 与 print 模式启用仍待完成。

条件触发的安全加固也属于这里，而不是 Beta 门槛：只有部署证据或更强的威胁模型提出
要求时，才选择 Pod 级目的地策略、专用出口代理或 gVisor 这类外层 runtime。
当支持不互信多租户、不可信仓库，或 worker 持有高价值凭证时重新开启这项工作；
没有这些证据，不把特定 CNI 或代理变成 BuildMax 的无条件依赖。

企业 SSO 不仅已在[企业身份与访问](design/企业身份与访问.md)设计记录中确定方向，
前两个阶段也已经实现：持久可撤销 Session、Portal HttpOnly refresh cookie、OIDC 授权码登录、
外部身份关联、受限 JIT 创建账号，以及独立配置的原生登录姿态。Phase 3 仍是 R5 资格验证切片，
需要固定且可复现的真实 Okta 租户，以及该记录列出的 offboarding、轮换、故障与 break-glass 输入。
针对 Okta 开发者租户的手动登录已经成功，kind 每次运行也会针对模拟提供方走通该流程。
原生 CLI/Desktop 登录已于 2026-10-11 决定：客户端发起一个短期登录请求，由本人在 Portal
中确认（借鉴 RFC 8628 设备授权的形态，不采用回环重定向）。其服务器部分、Portal 确认页面、
CLI 与 Desktop 客户端以及自助会话均已构建。

本地 Issue 工作桥接已按其有限范围决定并交付：CLI 的 `buildmax issue` 命令，以及登录时
Desktop 的 Issues 视图——接收自己负责的工作、从中开始本地聊天，并交回评论和状态变更。
持久的 Issue↔Session 关联、工作区映射、本地结果投影、拆解与治理已决定暂不做，直到使用中
出现需要；见[界面定位](design/界面定位.md#55-本地-issue-工作)。

Beta 门槛通过后，按以下顺序评估并交付此前尚未排期的插件与凭证后续项。每一步仍需
满足其所述证据；在此获得一个有序位置，并不意味着可以跳过提案的接受决策。

1. 在扩展通常需要凭证文件的插件之前，先加入 [Space Secret](design/Space密钥.md)
   的凭证文件交付。
2. 只有在 R0 具备受支持的 hook/MCP 进程与网络边界后，才加入
   [可执行 Space 插件内容](design/Space插件分发.md)；保留版本资格、精确 pin 和
   Run 范围物化机制。
3. Task 范围的插件自主获取已为 Space 目前能加载的插件（不含 hooks 或 MCP 服务器的插件）
   交付：搜索与检视、目录新增、上传的包，以及即时交接。它创建后续 TaskRun，绝不热加载
   正在运行的进程。可执行插件在第 2 项落地后加入。
4. 按短期凭证交换、外部 Secret 提供方、workload identity 的顺序考虑后续能力，
   并且只为具体的提供方和运维流程实施。

共享 runtime 中与提供商无关的结构化输出契约、提供商映射、TaskRun 持久化、
Workflow `output_schema`、图执行和 JSON Pointer 绑定已经实现。类型化条件路由、
规划器、评估器与 Portal Schema 编辑器仍待完成；渠道名称或部分适配代码不能算作
已经交付的集成。

设计：[Workflow runtime](../design/workflow-runtime.md)与
[编排和连续性决策](../design/orchestration-and-continuity-decisions.md)。
以上有序后续项的具体契约以各自链接的记录为准，不在此重复。

### R6. 验证并改造 Portal 与 Desktop 体验

**Status:** done

**2026-12-12 关闭。** 2026-10-05 开启：v0.2.0-alpha.22 的验证证明了
各条流程能跑通，但驱动它们的只有实现者：非作者运维流程被豁免，Desktop UI 套件与打包
启动被接受为部分完成，当时没有任何 Portal 或 Desktop 页面按新用户的预期审视过。前端也缺少
改造所需的基础——约六十处引用未定义的设计 token、硬编码颜色不随暗色主题变化、没有视觉
回归或对比度护栏、Desktop 几乎没有复用 `@buildmax/gui`，界面也只有英文。

**基础与改造均已交付。** 每个 Portal 页面的字段、菜单、toast、加载、状态与页面结构
都由 `@buildmax/gui` 组合而成，Desktop 的对话框、抽屉、按钮与图标也取自它，Portal、Desktop
与 gui 共用一套图标。每个被引用的 token 都为两种主题定义，Stylelint 在三个包中拒绝原始颜色
与未定义的自定义属性。每个修改前端的拉取请求都会把 Portal 与 Desktop 的截图与 Linux 渲染的
基线比较，并运行包含对比度的 axe 检查，`eslint-plugin-jsx-a11y` 检查全部三个包。两端都已
提供完整的英文与简体中文界面，在用户菜单中选择。核心流程审计在两端共发现 0 个 Blocker、
8 个 Major 问题。2026-10-07 维护者决定打磨现有视觉语言而不是替换它，并决定已登录用户落地的
无论是哪个页面，都要展示需要他处理的工作。到 2026-10-21，Portal 改造已交付：落地到 Issues
并在开头展示等待此人处理的工作、真正的侧边栏导航、运行与工作项命名、以人类可读标签展示的
Administration，以及整页的 Workflow 编辑。到 2026-12-03，又交付了 Portal 的定时任务表单与 Files 和
Artifacts 的可发现性，以及 Desktop 的窄窗口、首次启动、diff 与终端标签、定时任务表单，
和跨 Space 展示等待此人处理之工作的 Home。CLI/TUI 不在范围内。

**复审。** 2026-12-03 的复审在最后的改造任务交付后进行，其中的问题已全部修复。基线的 8 个 Major 中有 7 个已解决；第 8 个，即 Desktop 的 Start chat 在应用启动后第一次
不会打开对话（D3），已于 2026-12-05 修复。新增的 1 个 Major，即多 Space 成员在 Portal 中落在
没有等待事项的 Space，而他们的工作在另一个 Space 中等待（N1），已于 2026-12-10 作出决定：Portal
现在落在跨此人所属每个 Space 的待处理工作页面，数据一次读自账户范围的 `GET /api/needs-me`，
Desktop 的 Home 也共用这一读取。Portal 的 Minor 与 Cosmetic 问题（N2–N9）已于 2026-12-11 修复，
Desktop 的问题（D7 与 N1–N3）已于 2026-12-12 修复。2026-12-12 对 v0.2.0-alpha.27 的
确认复审未发现 Blocker，新发现一个 Major，即 Desktop 对话的 Delete 不经确认就删除记录；它与所有
Minor 和 Cosmetic 问题都已于当天修复，Desktop 最后几处手写的菜单与面板也同时改用 gui。
维护者接受在这些修复之后结项，不再进行第三次完整复审。

**完成标准：** 审计中每个 Blocker 与 Major 问题都已解决或带理由接受，复审没有发现新的
此类问题；token、对比度与视觉回归护栏在 CI 中运行；Desktop 不再有手写浮层或独立图标集；
两端都提供完整的英文与简体中文文案目录。

设计：[UI 体验专项](design/UI体验专项.md)；任务见 [backlog](../backlog/README.md)。

## Beta 门槛

首个 Beta 面向**私有网络中的一个可信组织**。资格环境至少使用两个 Space 和两种角色，
以实际验证 Space 授权边界，但不代表已具备公共、不可信多租户服务能力。验证必须使用
与拟发布版本完全相同的不可变 Server、worker 和 Portal 制品，以及与它们一起记录的
精确启用/禁用功能配置。

| 必要证据 | 验收结果 |
|---|---|
| 候选合同 | 固定镜像摘要、渲染配置、启用/禁用功能配置、拓扑、依赖/模型版本、保留/容量范围、RPO/RTO、运维人员与日期。 |
| 身份与 Space 边界 | 演练原生登录和 Session 生命周期、两个用户与两个 Space、角色和跨 Space 拒绝、账户停用、owner recovery、quota 拒绝及 audit。 |
| 核心产品旅程 | 验证 Conversation、包含 Continue/Retry/cancel/AskUser 的直接 Task、Issue 执行、包含人工请求和 retry/timeout policy 的图形 Workflow、Schedule、Artifact/checkpoint、Space Secret、受支持的非可执行 Plugin 配置、inbound webhook 和 Administration 诊断。 |
| 执行边界与拓扑 | 验证受支持的 sandbox、run-token 和 Worker API 隔离、资源限制、Secret 脱敏、hook/MCP/Plugin 处理、双 Server + Redis 行为、优雅 drain 和 Server 滚动恢复。明确记录剩余 Pod 级出站网络与存储凭证限制。 |
| 持久化与故障行为 | 附上通过的关键 MySQL 测试；演练并发、取消、Worker 丢失、MySQL/Redis/存储/provider 故障、Workflow 恢复和 Schedule claim。工作达到文档规定的终态，并保留可用结果与诊断证据。 |
| 恢复与维护 | 跨完整资源模型配对恢复数据库与 bucket；演练 schema 升级、旧 binary 拒绝、配对恢复回退、credential/TLS 轮换、retention 和有边界的运行窗口。记录 RPO、RTO、数据检查、容量和接受的损失。 |
| 产品与发布质量 | 未参与实现的 operator 完成并诊断这些旅程；选定真实模型有记录的产品 evaluation 报告；当前 CI、MySQL、Windows、本地/Desktop 回归、直连和托管 Compose/kind smoke、Portal 浏览器 E2E、archive verification、镜像扫描、SBOM 和 provenance 全部通过。 |

工程上先关闭受支持的 worker 契约，再处理剩余的状态正确性与长期运行恢复缺口。
随后验证外部环境中的候选版本，最后签署就绪记录。更广泛的模型评估与公共基准
不阻塞这一决策。

[Beta 就绪记录](deploy/beta-readiness.md)保存详细步骤、功能配置分层与证据。
单元测试或本地 smoke 不能替代候选版本的产品旅程、故障、恢复、升级、轮换和运行窗口演练。
Remote Control、Telegram、OIDC、Browser、app connector 和 remote MCP 仍是 Experimental
配置，而不是隐藏的 Beta 阻塞项。Desktop 打磨、已资格验证的 SSO、可执行 Space Plugin
内容、更多模型 provider 及通用持久 Session 同步不属于首个 Beta 门槛。

## 如何参与

先阅读[贡献指南](../../CONTRIBUTING.md)与[测试指南](../contribute/testing.md)。
不必承担一整个优先项，也可以做出有用的贡献。

| 你想做什么 | 有用的贡献 |
|---|---|
| 第一次贡献 | 跟随本地安装或运维流程，改进不清楚的文档；浏览 [good first issue](https://github.com/icloudbb/buildmax/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22)。 |
| 提高可靠性 | 复现故障并添加聚焦的回归测试，尤其是 R1–R2 的状态与恢复路径。 |
| 帮助验证私有部署 | 执行文档中的部署流程，报告版本、拓扑、预期与实际行为及脱敏证据。 |
| 参与功能方向讨论 | 在 [Discussions](https://github.com/icloudbb/buildmax/discussions) 描述用户问题、具体例子，以及现有行为为何不足。 |

提交缺陷或实现建议前，先搜索[已有 issue](https://github.com/icloudbb/buildmax/issues)。
较大改动应关联对应 R 优先项与设计记录，并在实现前讨论范围。
路线图条目不表示已有负责人或对应的实现 issue。

维护者应在优先级、完成标准或发布门槛变化时更新本页，并同步中文镜像。
日常实现细节放在关联证据与 issue 中，避免本页再次变成实现清单。
