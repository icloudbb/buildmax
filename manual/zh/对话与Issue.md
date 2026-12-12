# 对话与 Issue

对话是你在 Portal 中与 BuildMax 交流的方式；Issue 是工作被跟踪并交给
Agent 的方式。本页会介绍两者。

## 开始一段对话

在侧边栏打开 **Chat** 来开始一段对话。在编辑框中输入你想完成的工作——例如
*"Help me analyze last month's sales data"*——然后发送（Enter 发送，
Shift+Enter 换行）。一段对话可以直接回答你，或者，当工作规模更大时，
启动后台工作并在结果就绪时展示给你。

最近的对话会列在 Chat 上，方便你重新接续。来自 Portal 之外的对话会标出来源，
例如[聊天应用](聊天应用.md)中的对话标记为 **Telegram**。助手在当前 Space 中工作，
也能列出你的所有 Space；要在别的 Space 工作，请在侧边栏切换。
**Recent Conversations** 与 **Files** 标签页分别展示对话列表和 Space 工作文件的入口；
键盘焦点位于标签时，可用左右方向键切换。在 Files 中，当前打开的文件夹是页面地址的一部分，
所以刷新、后退或复制的链接都会回到同一个文件夹。对话启动的后台 Task 会在对话中显示状态与输出；
运行时可用 **Stop**，结束后可用 **Run again**，**Run details** 用于查看轨迹。
操作失败时，错误会留在对应卡片上；Task 列表无法加载时，Chat 会显示提示与
**Retry tasks**，但仍保留对话内容。

直接运行 Agent 时，Task 页面按轮次展示输入与输出。**Continue** 发送新指令；
**Retry last run** 重复上一轮。**Details** 收纳来源、时间、可复制的 ID 和轨迹；
页头使用 **Done** 等可读状态词。失败的一轮会说明原因；需要由你修复时，页头以修复操作代替
**Retry last run** 作为首要操作（见 [Issue 详情](#issue-详情)）。当 Agent 停下来向你提问时，状态显示为 **Needs your answer**，
问题列在输出末尾；用 **Continue** 以自己的话回答即可。

Task 以它所服务的工作命名。从 Issue 发起的运行以 Issue 标题作为标题并在列表中显示，
Workflow 步骤的运行以 Workflow 名称和步骤序号命名，定时任务的运行以定时任务名称命名，
即使运行在开始前就已失败也是如此；Task 自己生成的标题显示在旁边。无论你从哪里进入该页面，
面包屑都会经由同一个 Issue、Workflow 运行或对话返回。

## 等待你处理

Portal 打开时进入 **等待你处理**：登录后和裸 Portal 地址都会落到这里，它也始终位于
侧边栏顶部、space 切换器之上。它列出你所在的每个 space 中需要你处理的工作，最多分为
四组，每一项都注明它所在的 space：

- **需要你关注的 Issue** —— 你负责的未完成 Issue，其最新运行失败或正在等待回答，
  或其 workflow 正在等待一个请求。
- **等待你回答的运行** —— 停下来向你提问的运行。**回答** 会打开该运行，你在那里
  用 **继续** 回复。
- **需要回答的 Workflow 请求** —— 你的角色可以运行 workflow 的那些 space 中待处理的
  workflow 请求，从旧到新排列。那里任何可以运行 workflow 的人都可以回答，先回答者生效。**响应** 会打开对应的 workflow 运行，
  在那里回答或拒绝该请求。
- **失败的运行** —— 最新一轮失败的运行，并附上原因。**打开运行** 会显示失败原因
  及修复方式。

当一个运行由你发起、由你通过 Space Assistant 请求，或从你负责的 Issue 发起时，
它就算是你的。workflow 步骤的运行不会单独列出：它的提问或失败属于其 workflow
运行。从 Issue 发起的运行，若该 Issue 已因同一失败或提问列出，也不会再单独列出：
由该 Issue 代表它。每组最多显示十项，并显示总数。

这里的内容都不需要手动忽略。工作推进后条目就会离开列表：回答、重试或继续一个
运行，或回答一个请求。把 Issue 标记为 done 也会将其移除。没有待处理的工作时，
页面会说明这一点并提供 **前往 Issue**，新的工作从那里开始。在 space 切换器中选择一个
space 会打开该 space 的 **Issues**，**返回 Space** 也回到那里。

## 创建一个 Issue

**Issue** 是面向用户的工作单元——就是你真正想完成的事情。
在侧栏打开 **Issues** 并选择 **New Issue**。一个 Issue 有：

- **Title** —— 对该工作的简短陈述。
- **Description** —— Agent 处理它所需的细节，使用 Markdown。Issue 列表以纯文本显示其文字，
  不显示 Markdown 语法。
- **Business Status** —— `todo`、`in progress` 或 `done`。由你自己设置；
  它不会因一次运行而自动改变。
- **Owner** —— 对该 Issue 负责的人（见下文）。
- **Executor** —— 被选定来完成这项工作的 Agent 或已发布的 Workflow（见下文）。
  如果 space 中两者都还没有，该字段会明确说明，并提供 **Create an Agent**：
  无需离开弹窗即可创建 Agent，它会成为新 Issue 的 Executor。不能创建 Agent 的成员
  会被提示去联系 space 所有者或管理员。

Issue 可以嵌套：你可以从一个 Issue 添加**子 Issue**来分解工作。
子 Issue 的状态独立跟踪——在子 Issue 仍未关闭时关闭父 Issue 是允许的，
并且绝不会把它们的状态向上汇总。

如果 Issue 已创建，但初始状态、Owner 或 Executor 保存失败，弹窗会明确说明该 Issue
已经存在，并提供 **Open created issue** 继续设置；此时不会再次提供创建按钮。

你可以在 Issue 的评论中讨论它，人和 Agent 都会在那里留下笔记。

## List 与 Board

**Issues** 默认以 **List** 显示顶层 Issue。选择 **Board** 可以在三列中查看同一批 Issue——
**To do**、**In progress** 和 **Done**——每列都有自己的总数，放不下时提供 **Show more** 按钮。
父 Issue 的卡片会显示其子 Issue 已完成多少；子 Issue 本身仍在父 Issue 的详情页中查看。

两种视图都可以按 **Owner**（包括 **Me**）或 **Executor** 过滤。视图和过滤条件是页面地址的
一部分，因此刷新或分享链接会打开相同的视图。

要在看板上改变 Issue 的状态，请使用卡片上的 **Move to**。它与编辑 Issue 时改变状态完全相同：
永远不会启动运行，也不会改变 Owner 或 Executor。如果在看板加载之后有人修改了该 Issue，
这次移动会被拒绝，看板会重新加载，让你重新决定。某一列加载失败时会明确说明并提供 **Retry**——
空列始终表示该列确实没有匹配的 Issue。

## Owner、Executor 与运行工作

Owner 与 Executor 是两个相互独立的选择，可以同时都设置、只设置一个，或都不设置：

- **Owner** —— 负责该 Issue 的人，包括 *Me*。设置 Owner 绝不会启动一次运行，
  它只记录谁对此负责。
- **Executor** —— 实际执行工作的对象，为以下之一：
  - **None** —— 尚未选定。
  - **An agent** —— 一个已保存的 [Agent](Agent与工作流.md) 可以在后台运行该 Issue。
  - **A workflow** —— 一个已发布的 [Workflow](Agent与工作流.md) 可以为该 Issue 运行其步骤。
    只有 space 所有者和管理员可以分配 Workflow。

选择 **Edit issue** 修改字段，再点 **Save changes**。保存只会记录你选择的字段，绝不会启动一次运行，
也不会消耗你 space 的执行配额——在把 Issue 准备好之前，你可以随意更改两者。

一旦 Executor 被保存为某个 Agent 或 Workflow，阅读视图就会显示
**Run agent** 或 **Run workflow** 按钮。只有这个按钮才会在 worker 上启动一次
后台运行：它会物化 space 的文件、运行 Agent、写入任何输出，并汇报结果——
而不会占用你的浏览器。成功发起的 Run 会让你留在该 Issue 上：页面会说明运行已开始，
并链接到它的 Task 或 Workflow 运行，Overview 会持续跟进这次运行直到结束。
开始运行不会改变 Issue 的业务状态。

在保存 Executor 之前，**Run** 会以禁用状态显示，并说明原因和下一步：**Choose executor**
会打开编辑表单并定位到 Executor 字段；如果 space 中还没有 Agent 或已发布的 Workflow，
**Create an Agent** 会就地创建一个 Agent，并把它选为 Executor，等待你保存。

## Issue 详情

打开一个 Issue 查看它的详情视图，其中分为四个标签页：

标题、状态、Owner、Executor 和 **Latest run**（中文界面为“最近一次运行”）先于标签页与编辑表单显示。
需要修改时选择 **Edit issue**。Run 位于阅读视图，未保存的 Executor 更改不会启动错误的工作。

**Latest run** 是这个 Issue 对“它成功了吗、产出了什么”的唯一回答。它是最新的一次运行，
不论是 Agent 运行还是 Workflow 运行，显示其状态、产出以及打开它的链接。产出包括这次运行发布的文件，
以及它的文本：Agent 的回复、Workflow 声明的结果，或者在 Workflow 没有声明结果时，
其最后一个步骤的输出。较长的回复在这里会被截短，**Results** 中有完整内容。
运行进行期间，它会注明仍在运行，并持续更新直到运行结束。
运行按开始的时间排序，因此重试一次较早的运行不会把它移到最前：重试仍留在该运行在 **Runs** 中的位置。

- **Overview** —— Owner 与 Executor、状态、描述和子 Issue。
- **Discussion** —— 评论线程，人和 Agent 都会在那里留下笔记。
- **Results** —— 各次运行的产出：运行发布的每个 [Artifact](Portal概览.md)（可以打开或下载），
  以及只产出了文本的运行的那段文本，并注明只产出了文本。Workflow 声明的结果也列在这里。
- **Runs** —— 该 Issue 上所有运行的单一列表，Agent 运行与 Workflow 运行放在一起，
  按时间倒序排列，只有一个计数。打开某次运行可以查看其步骤、轨迹和诊断信息。

在 **Latest run** 或 Runs 标签页中，一次 Agent 运行会提供：

- **Stop Run** —— 当一次运行处于 pending 或 running 状态时，你可以停止它。
  尚无人接管的运行会立即结束；正在被某个 worker 执行的运行会被请求停止，
  并以 *canceled* 结束，通常在几秒内。无论哪种方式，它都会保留已经产出的内容。
- **Retry Run** —— 一次运行结束后，你可以用相同的指令重复它，
  这样你就能从死掉的 worker 或超时的模型中恢复，而无需重新输入任何内容。
  一次重试会计入你 space 的配额，并保留原始运行的记录不变。
  作为 Workflow 步骤的运行是通过重新运行其 Workflow 来重试的，而不是从这里。

失败的运行会用通俗的话说明原因，并把下一步该做的事放在最前。需要由你修复时，修复操作在前，
**Retry Run** 退居次要，因为重试只会以同样的方式失败。例如，一次因 Agent 被授予的密钥已被禁用而被拒绝的运行
会显示 **This Agent's Secret grant is disabled**，指明是哪个 Agent 和哪个密钥，并提供
**Open the Agent to fix its Secret grant**。Owner 和 admin 能看到密钥的名称；其他成员看到的是
“授予它的某个密钥”，因为只有 owner 和 admin 可以读取密钥详情，并会被告知请 Space 所有者或管理员修复。

因 Agent 使用了 Space 尚未启用、或启用已被暂停的插件而被拒绝的运行，会指明该插件，并向 owner 和 admin
提供 **Open plugin settings**；其他成员会被告知请 Space 所有者或管理员处理。因 Space 的用量配额耗尽而被拒绝的
运行会说明用完的是哪项额度，例如滚动 30 天内 100,000 个 token。只有系统管理员能修改 Space 的配额，
因此说明会建议联系系统管理员，或等该时间窗口内的用量回落到限额以下后再运行。自被拒绝起已过去整整一个窗口时，
则改为以再次运行为先。

不需要由你修复的失败，例如模型超时或 worker 停止响应，则以重试为先。
服务器的原始消息保留在 **Server message** 之下。同样的说明也会出现在 Task 页面、**Task details** 的
**Cause** 一栏、**Run details** 的 **Why it failed** 部分，并在 **Discussion** 中取代 Agent 的失败报告。
在 Agent 启动前就结束的运行没有轨迹，**Run details** 会直接说明这一点。

当 Issue 的 Agent 有无法解析的必需密钥授权时，**Run agent** 会在你启动运行前向所有角色给出警告。
Owner 和 admin 会把修复操作作为首要操作；其他成员会被告知请 Space 所有者或管理员修复，
且既看不到密钥的名称，也看不到它的 ID。

Agent 的最终回复会作为报告贴到 **Discussion**，并附有指向该次运行 Task 的 **Open Task** 链接。
评论按 Markdown 渲染。当 Agent 停下来向你提问时，这次运行显示为 **Needs your answer**，报告里也会说明。
通过 **Answer in Task** 或报告上的 **Open Task** 打开 Task，在那里用 **Continue** 回答——在 Issue 上
发表评论不会传到 Agent。

由 space assistant 升级而来的 Issue 会在描述下方说明来源：哪个 assistant、为谁创建（提问者不是成员时显示为
space 之外的某人）。它的 **Discussion** 在 **Comment** 旁提供 **Reply to requester**：把你写的内容（最多
4000 个字符）通过该 assistant 的 bot 发到对方的聊天中，并作为你的评论记录在 Issue 上。assistant 已暂停、
没有 bot，或不再回答此人时，回复会被拒绝。回复不会传到 assistant 的模型。

## 在本机处理 Issue

你负责的 Issue 也可以在本地处理，那里有你的文件和工具。

- **CLI** —— `buildmax issue list` 显示你未完成的 Issue，`buildmax issue start <id>`
  打开一个由 Agent 限定到该 Issue 的会话；见 [`buildmax issue` 命令](命令行.md#buildmax-issue)。
- **Desktop** —— 登录服务器后，侧边栏会显示 **Issues**：跨 Space 列出你负责的未完成 Issue，以及
  每个 Issue 的描述、子 Issue 和讨论。**开始对话**（Start chat）会切换到你选择的 Project，在其中
  新开聊天，并把 Issue 预先放进输入框，你可以在发送前修改。在同一视图中还可以改变 Issue 的状态并
  发表评论。Agent 对失败运行的报告会说明该运行失败，并提供 **在 Portal 中打开运行**，运行页面会说明
  原因和修复方法；服务器的错误原文收在 **错误详情** 中。Desktop 未登录时不会出现 Issues 入口。

无论哪种方式，交回工作都由你决定：评论说明做了什么，状态变更说明是否完成。规划和指派工作仍在
Portal 中进行。

## 下一步

- 定义你在此处分派的 Agent 和计划：[Agent 与 Workflow](Agent与工作流.md)。
- 熟悉应用的其余部分：[Portal 概览](Portal概览.md)。
