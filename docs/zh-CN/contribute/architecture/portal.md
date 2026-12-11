# Portal

> **翻译说明：** 本文是[英文原文](../../../contribute/architecture/portal.md)的简体中文派生翻译。若中英文存在语义冲突，以英文原文为准。
> **受众：** 贡献者 · **状态：** 当前有效

## 用途

Portal 是 `portal/` 下的 Space 协作界面。它是一个 React 19、Vite 和 TypeScript 应用，通过 HTTP 和 WebSocket 与 Go 服务器通信。

Portal 负责云端/Space 使用场景：

- 登录/注册
- 确认或拒绝 CLI 或 Desktop 登录
- Space、Space 切换与设置
- Conversation
- Issue
- Workflow 与 Workflow 运行
- 运行诊断：TaskRun 使用了什么、接触了什么、花费多少、为何结束，以及受到何种约束
- 停止正在进行的运行：Issue 详情为仍处于 pending 或 running 的 Task 提供 Stop Run；按钮保留到服务器响应，因为已启动的运行只有在 Worker 确认后才进入 `canceled`
- 重复已结束的运行：无论以何种状态结束，同一行都会在运行结束后提供 Retry Run；服务器拒绝时显示其给出的理由
- 面向所有者的 Space 审计记录
- Agent
- Space 级 Agent 指令：每次后台 Agent 运行都会继承，并在 Worker 领取时确定修订版本；不影响 Tier 1 协调器
- Artifact：Space 的持久文件，通过自身不透明地址列出和打开，而非经由产生它的运行访问
- Space 文件
- 用量与 webhook key

## 当前结构

- 路由位于 `portal/src/router.ts`。少数无需登录或 Space 的独立页面，在
  `portal/src/main.tsx` 中按真实路径匹配，并仅包裹 `ThemeProvider` 与根部的 `LocaleProvider` 和 `ToastProvider` 渲染：公共分享
  链接 `/shared/artifacts/<token>` 与组件样张 `/specimen`。
- `portal/src/App.tsx` 依次设关：会话恢复、登录（未登录时任何路由都渲染登录页，并保留地址）、`#/sign-in[/<code>]` 原生登录确认页，然后是 Space 关卡与 Space 外壳。确认页位于 Space 关卡之前，使没有可用 Space 的账号也能确认；其状态是 `portal/src/features/nativeSignIn/model.ts` 中的纯函数。SSO 按钮把当前 hash 路由作为 `return_to` 传入，使 OIDC 回调回到该路由。
  会话恢复调用 `POST /api/auth/portal/session`；没有刷新 cookie 时它返回 204，因此
  未登录的页面加载不会记录 401。
- 页面位于 `portal/src/pages/*`。
- `portal/src/layout/` 中的外壳只说明一次范围。侧边栏的各个目的地是指向其 hash 路由的
  链接，因此可以在新标签页打开、可以复制地址，当前项带有 `aria-current="page"`。会话的
  `system_roles` 包含 `system_admin` 时才显示 Administration：会话路由在登录、加载和
  每次刷新时返回它，因此 Portal 不再为此请求对几乎所有人都拒绝的 `GET /api/admin/me`。
  面包屑是返回页面上级的路径，不包含页面本身，因为页面通过 gui 的 `PageHeader` 或
  `DetailHeader` 在唯一的 H1 中说明自己；Account、Space 设置和 Administration 仍把当前
  打开的分区作为最后一项。详情页头不再在面包屑旁另放“返回”链接，窄屏紧凑页头只显示
  Space 和菜单按钮。
- 裸 `#/` 与登录后的第一个页面解析到全局的 `needsMe` 路由 **等待你处理**
  （`features/needsMe/`），侧边栏把它列在 Space 切换器之上。它把
  `GET /api/needs-me` 呈现为跨调用者各 Space 合并的四组；每一项都注明其 Space，
  并链接到它在该 Space 中的解决之处：Issue、Task 页面，或承载该请求的 Workflow
  运行。`internal/service/needsme` 决定哪些内容计入以及如何合并；Portal 只负责
  呈现，加载中绝不显示为没有待处理的工作。Issues 是默认的 Space 目的地：从落地页
  切换 Space、未找到页面的返回入口以及 Administration 返回 Space 的入口都解析到它。
- Task 依据每次 Task 读取都携带的 `origin` 命名，存储层随 Task 一起读出它
  （`internal/infra/db/task.go`，优先级见 `internal/core/task/origin.go`）：
  Workflow 步骤优先，其次是 Issue、对话或定时任务。`features/tasks/label.ts`
  是把它转换为标签的唯一位置：Issue、Workflow 步骤（“QA review · 第 2 步”）或
  定时任务为 Task 命名，生成的标题居于次要位置；对话发起的 Task 和直接运行的
  Agent 保留各自的标题。Task 页面的标题与面包屑、Agent 运行列表以及
  **等待你处理** 都使用它，因此刷新后的显示与从来源进入时一致。工作视图中的不透明
  ID 通过 `components/CopyableId` 显示：弱化、等宽、可复制。
- `/specimen` 是设计与评审产物，而非产品页面：它一次性呈现共享操作语法、语义 token、
  状态词汇与全部资源状态，复用真实组件，使评审者在信任已迁移页面之前，能跨主题与宽度
  逐一确认每种角色与状态。`portal/visual/` 中的截图套件把它以及每种模板的一个页面
  对照已提交的基线，并对它们运行包含对比度的 axe 检查（见
  [测试](../testing.md#截图基线)）。
- API 调用位于 `portal/src/features/*/api.ts` 和 `portal/src/lib/api`。
- 共享展示组件来自 `@buildmax/gui`。页面用它组合页面结构：集合页、设置页和
  Administration 使用 `PageHeader`，单个对象的页面使用 `DetailHeader`，集合的列表行
  外层使用 `CollectionFrame`，编辑器的 Save 与 Cancel 使用 `EditorActions`，在窄屏上
  固定在底部。所有表单控件都是 gui 的 `Input`、`Select` 或 `Textarea`，由同时承载提示
  与错误的 `Field` 提供标签；页面 CSS 只负责摆放字段，从不重新定义其样式。菜单（用户
  菜单与面包屑溢出菜单）使用 gui 的 `Menu`。区块加载用 `Spinner`，整个详情页加载用
  `Skeleton`；集合的加载经由 `CollectionFrame`，在得到响应前不显示数量或分页。效果已
  显示在页面上的短暂成功确认（添加模型、更改 Space 的所有者或等级、授予或撤销管理员、
  修改密码）通过 `useToast()` 以 toast 显示；失败以及需要处理的内容留在页面上、附在
  对应对象旁。图标来自 gui 的图标集，与 Desktop 使用同一套；Portal 不再保留自己的 SVG
  文件。
- 颜色、阴影、遮罩层和等宽字体栈来自 `gui/src/theme.css` 中的语义 token，该文件为浅色和
  深色主题分别定义每一个 token。gui 的 `ThemeProvider` 在用户用切换按钮选择主题之前跟随
  操作系统的 `prefers-color-scheme`；只保存用户的选择（键为 `buildmax_theme`），
  `index.html` 在脚本包加载前按同样规则应用主题。Portal CSS 不包含颜色字面量，也不引用任何样式表都未定义的
  自定义属性；两条规则均由 Stylelint 强制执行（见[约定](../conventions.md)）。
- 共享 `Button` 和 `IconButton` 负责操作的外观、点击区域、焦点和忙碌状态。
  Portal 负责位置与权限判断。集合页在页头提供创建入口，空状态说明当前缺少什么。
  Issue 详情默认展示阅读视图，结果与下一步操作先于编辑表单。
  它的 Run 操作会停留在 Issue 上：开始运行的提示行链接到新的 Task 或 Workflow 运行，
  页面会在该运行进行期间持续刷新。没有 Executor 时，Run 以禁用状态显示原因和下一步，
  这一判断与 Executor 字段的提示都由 `features/issues/execution.ts` 决定。
  Issue flow 响应把 Agent 运行和 Workflow 运行列为按时间倒序的单一列表，因此 Overview 的
  **Latest run** 就是其第一项；任一运行产出了什么（文件与文本）由 `features/issues/result.ts`
  为 **Latest run** 和 Results 标签页共同判断，两者因此不会不一致。
  `CreateAgentModal` 自行加载选项并创建 Agent，因此 Agents 页面、New Issue 弹窗和
  Issue 详情打开的是同一个对话框。
  Task 详情和对话 Task 卡片使用相同操作层级；Chat 起始页负责自己的标题与可用键盘操作的标签页。
  Workflow 详情通过显式操作驱动生命周期，而非状态控件：编辑态提供“存为草稿”和“发布”，
  已发布阅读视图提供“运行”，“归档”是独立操作。版本历史从头部按钮打开，不显示不透明的
  workflow id。其定义编辑器以图为先：React Flow 画布占满页面，名称与描述折叠进 Settings
  抽屉；在同一份草稿状态（`useWorkflowSteps`）上有两种模式——可视化画布（节点即步骤、边即
  `needs`、节点检视面板编辑其余字段，含可编辑的节点 id，其重命名会改写所有引用）与 raw JSON
  视图。`steps.ts` 仍是唯一的序列化/解析/校验权威，并原样保留 `input_schema`、`result` 与
  `output_schema`。只读的运行图与计划图继续使用 `WorkflowGraph`；只有编辑器依赖
  `@xyflow/react`。见 [workflow 可视化编辑器](../../design/portal-workflow-visual-editor.md)。
  Agent 详情同样安排运行、配置保存和创建 schedule 的优先级；标签页支持键盘操作，schedule 卡片自身管理重试状态。
  Artifacts 列表以上传为主要操作；详情及分享控件使用共享操作层级，预览在本区块内重试。
  Administration、Space 设置、Files、Marketplace 和登录页使用相同层级。Portal CSS 不再定义
  任何按钮的几何、颜色或焦点规则：页面传给 `Button` 的 class 只用于定位。进行中的操作设置
  `busy`，而不是替换按钮文案。
- 界面文案来自 `portal/src/i18n/`：每个区域一个文件，同时包含英文与简体中文消息，由
  `index.ts` 合并。组件调用 `useT()`；`MessageKey` 为每个键提供类型，`catalog.test.ts`
  会在某个键缺少中文或占位符不一致时失败。`@buildmax/gui` 的 `LocaleProvider` 在
  `main.tsx` 中包裹每个根；语言在用户菜单中选择，按浏览器保存，默认取浏览器语言。
  Help 跟随界面语言，因此手册与界面不会不一致。所有状态标签都来自 gui 的唯一状态词汇——
  `StatusLabel`，或只能放文字时使用 `useStatusLabel()`——无论服务端以何种大小写存储该值；
  `features/conversations/thread.ts` 中的 `taskStatus()` 把等待回答的 Task 表示为
  `needs_answer`。
  服务器返回的文本按原样显示。日期在渲染时通过 `lib/dateFormat.ts`（`useRelativeTime`、
  `useTimestamp`）按界面语言格式化，而不是写进映射字段。每个区域都有一个
  `portal/e2e/locale-*.spec.ts` 浏览器检查，用中文渲染该区域。术语表见
  [UI 体验专项](../../design/UI体验专项.md)。
- 横切状态位于 `portal/src/contexts/`：`AppContext`、`AuthContext`、`SpaceContext`，以及承载 Conversation 流式传输的 `WebSocketContext`。`SpaceContext` 只从为当前 Space 获取的成员列表读取当前角色；路由指向的 Space 若不在其列表中（列表加载后才加入或创建的 Space），它会采用该 Space 并重新列出一次。两条规则都是 `state/spaceSelection.ts` 中的纯函数。
- HTTP 层是 `portal/src/lib/api/`（`client`、`mappers`、`types`，以及用于流式传输的 `sse` 和 `ws`）。`ApiRequestError` 携带状态码，以及少数带稳定 `code` 的拒绝所给出的 `code`；页面据此给出自己的措辞，而不是显示服务端的句子。
- `portal/src/features/conversations/` 绘制对话记录，并在同一线程中为 Conversation 启动的每个后台 Task 显示一张卡片。卡片从 tasks 路由读取，socket 每次报告失效通知时都会重新加载，因此运行产出了什么不依赖 Tier 1 对它撰写的摘要。`thread.ts` 决定顺序。
- `portal/src/features/runs/` 读取 TaskRun 的轨迹摘要、运行来源，以及部署为它服务的托管模型调用；`portal/src/features/audit/` 读取 Space 审计记录。两者都将显示决策放在纯模块中——`summary.ts`、`spend.ts` 和 `describe.ts`——而非组件内部，因为 Portal 没有 DOM 测试环境，而值得固定下来的判断恰恰是否则会缺乏测试的内容：未使用沙箱的运行必须明确说明；未记录的边界不等于没有约束；空的模型调用账本不等于运行没有花费；当前 Portal 不认识的审计动作必须原样显示，不能隐藏。

## 测试

单元测试通过 Vitest 测试纯模块，`vite.config.ts` 将 `e2e/` 排除在外。Portal 没有 DOM 测试环境，因此显示决策放在纯模块中：`features/runs/summary.ts`、`features/runs/spend.ts`、`features/audit/describe.ts`、`features/usage/pressure.ts`、`features/conversations/thread.ts`、`features/runs/origin.ts`、`features/artifacts/display.ts`、`features/issues/execution.ts`、`features/issues/result.ts`，无需 DOM 即可断言。Artifact 模块镜像服务器的授权规则，以决定是否显示删除按钮，因此要固定两个方向的行为：镜像发生偏差时，要么显示会被拒绝的按钮，要么隐藏本可成功操作的按钮。

`portal/e2e/` 存放 Playwright 测试规格，由 `./make e2e` 针对一个部署运行。它们只覆盖浏览器能够展示的内容：发布后的 bundle 能否与真实服务器配合工作。API 级流程属于 `./make kind smoke`，在这里重复只会更慢，不会带来更多信息。

登录码由 `./make e2e` 签发，因为它按设计通过带外渠道送达，浏览器无法获取。Playwright 全局 setup 登录并为每个角色保存会话：部署管理员和不持有任何授权的账户。因此登录不是单独的测试规格：登录故障会在第一个测试开始前使整个套件失败。需要两个账户，是因为某个角色专属的视图只能由不具备该角色的人来证明其边界。

`./make e2e` 默认针对 kind 部署；`./make e2e compose` 针对快速入门栈运行相同规格；`./make e2e local` 启动 Compose 栈、运行测试后再销毁，适合尚无部署运行时使用。两个附着目标都在 `deployment-smoke.yml` 中，因为浏览器能观察到它们的差异。kind 通过同一 ingress 提供 Portal 和服务器，因此 bundle 的 API base 是同源地址；Compose 将它们发布到不同端口，因此 API base 是绝对地址。需要知道这一点的测试规格通过 `BUILDMAX_E2E_API_BASE` 获取信息，不假设任何一种形式；任务运行器传入它刚刚为浏览器指定的目标。每次运行将证据写入 `.artifacts/e2e/portal/`，写入前先清空，避免失败轨迹与旧运行混杂；同时写入说明，列出部署和复现命令。

`run-trace.spec.ts` 是“不预置数据”的例外。运行轨迹视图只能从 Issue 的输出打开，而 API 级冒烟测试创建的是 Conversation Task，没有这种输出，因此该规格先通过 API 创建 Issue 和 Agent 运行，再通过 UI 读取结果。这使纯模块对边界的断言在实际展示位置也得到验证：`summary.ts` 证明措辞，此测试证明真实运行能够到达那里。

## 产品边界

Portal 是云端 Space 工作区。CLI 和 Desktop 负责本地执行。Desktop 将来可能连接 Portal，但 Space 管理、Issue/Workflow 管理、Space 文件、治理和云端结果仍属于 Portal。
