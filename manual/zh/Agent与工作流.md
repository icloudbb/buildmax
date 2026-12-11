# Agent 与 Workflow

Agent 和 Workflow 是你分派工作的可复用构建块。Agent 是关于*一个 Agent
应如何行事*的已保存定义；Workflow 是由依赖关系连接 Agent 步骤的图。
两者都存在于当前 space 中，并保留一份带编号的历史。

## 创建一个 Agent

在侧栏打开 **Agents** 并创建一个新 Agent。一个 Agent 定义有：

- **Name** 和 **description** —— 它在你分派时的显示方式。
- **Instructions** —— 告诉 Agent 如何工作的常驻提示词。这是定义的核心。
  （在一次后台运行中，来自 **Space → Overview** 的 space 共享 Agent instructions
  会先发送，然后才是这些。）
- **Model** —— 它在部署的哪个模型上运行。
- **Plugins** —— Agent 可以使用的可选 [插件](插件.md)。
- **Sandbox tiers** —— 其 `Bash` 工具的文件系统和网络约束。
  见 [沙箱](沙箱.md)。

保存定义使其可被分派。你在 Issue 的 Overview 标签页中把一个 Agent 设置为
该 Issue 的 **Executor**——见 [对话与 Issue](对话与Issue.md)。
在 Agent 页面，**Run agent** 会启动一个 Task。**Configuration** 标签页提供
**Save changes** 和 **Delete agent**；标签页也支持左右方向键。窄屏时可横向滚动
标签栏以进入后面的区块。

Agents 列表和 Agent 的 Overview 会显示 **Success rate**：在成功或失败的运行中，成功所占的比例。
已停止的运行不计入，因为那是有人主动结束的。没有任何成功或失败运行的 Agent 显示 **—**。

当 Agent 被授予的密钥已被禁用或销毁，或已没有授权所指的条目时，Agent 卡片和它的 Overview 会向所有能运行它的人
提示该授权已无法解析。在 Overview 中，Owner 和 admin 会看到 **Fix in config**；其他成员会被告知请 Space 所有者或管理员修复，
且既看不到密钥的名称，也看不到它的 ID。

### 版本

每次你保存一个 Agent，BuildMax 都会记录一个新的带编号版本以及编写者是谁。
你可以 **Restore** 一个较早的版本，这会记录一个*新*版本，
而不是抹掉此后的那些——因此历史保持完整。一次 Workflow 运行会记下
每个步骤所运行的确切 Agent 版本，因此即使定义后来发生变化，
过去的运行仍然可读。

删除一个 Agent 会将它从 space 中移除，但保留其背后的记录，
因此已经引用它的运行和历史仍然可读。一个仍被某个已发布 Workflow 使用的
Agent，在该 Workflow 被修改或归档之前无法删除。

## 创建一个 Workflow

在侧栏打开 **Workflows** 并选择 **New Workflow**。它会打开一个独立页面，其中是下文
介绍的图编辑器：为 Workflow 命名、安排步骤，然后选择 **Create workflow**。Workflow
会保存为草稿；**Create workflow** 不可用时，旁边的文字会说明还缺少什么。

Workflow 的详情页按标签页组织，与 Agent 页面风格一致：**Overview**（只读地查看
计划）、**Definition**（编辑器与生命周期操作）、**Runs**、**Schedules** 和
**Revisions**。草稿默认打开 Definition 标签页；已发布的 Workflow 默认打开
Overview。**Run Workflow** 位于页头，在 Workflow 发布后可用；在此之前，按钮下方的
文字会说明它为什么还不能运行。

Workflow 是一个可复用的执行计划，你可以手动运行它或将它分派给一个 Issue。
在 **Definition** 标签页使用可视化图编辑器构建它：

- 用 **Add step** 创建 Agent 步骤。步骤按添加顺序命名为 **Step 1**、**Step 2** 等。
  选择节点后，在右侧面板编辑它的 Agent、prompt、Issue 访问模式和输入绑定。Agent
  按名称列出；两个 Agent 重名时，各自还会显示描述。`agent_task` 是目前运行时唯一
  支持的节点类型。
- **Issue access** 决定步骤是否处理发起运行的 Issue：**No Issue access**、
  **Use the run's Issue, if any** 或 **Require an Issue**（此时 Workflow 只能从
  Issue 运行）。字段下方的提示会解释当前选项。
- 每个步骤还有一个生成的 ID，raw JSON 用它引用该步骤，运行页面在每个步骤下以
  **步骤 ID** 列出它；运行的图、步骤和请求与编辑器一样称之为 **第 1 步**、**第 2 步**。
  它位于右侧面板的 **Advanced** 折叠区，你可以在那里把它改成有意义的名字，所有引用
  会随之更新。
- 从一个节点的右边缘拖到另一个节点的左边缘，让后者依赖前者。一个节点会在所有
  依赖节点成功后运行；互不依赖的节点可以并行运行。**Max parallel** 设置每次运行
  的并行上限，**Run timeout (min)** 会让未能按时结束的运行失败。**Re-layout**
  只重新排布图，不改变执行规则。
- 步骤的 **Attempts**（1 到 5）允许失败的步骤再次运行，**Timeout per attempt
  (min)** 会停止运行过久的单次尝试。两者都留空表示只尝试一次且不设超时。只有
  可以安全重复执行的步骤才应允许多次尝试：一次尝试在失败之前可能已经改动了
  某些东西。
- **Add input step** 添加一个由人而不是 Agent 回答的步骤。写下问题，选择回答是
  **Free text** 还是 **Yes or no**，并可选设置 **Expires** 过期时间。来自前面步骤的
  输入会与问题一起展示给回答者，回答就是该步骤的输出，后续步骤可以绑定它。
- **Edit raw JSON** 展示同一份定义，供精确检查或编辑可视化界面尚未提供的字段，
  包括 `input_schema`、`result` 和节点的 `output_schema`。**Visual editor** 返回
  图视图。保存时两种视图使用同一套校验规则。

在手机等窄屏上，编辑器会按顺序列出步骤而不是绘制依赖图：选择一个步骤即可编辑。
连接步骤需要更宽的窗口。Overview 标签页在窄屏上也以同样的列表显示计划。

### 草稿、发布、归档

一个 Workflow 有一个状态：

- **Draft** —— 仍在编辑中。
- **Published** —— 可供使用。一个 Workflow 必须先发布，你才能手动运行它
  或把它分派给一个 Issue。
- **Archived** —— 已停用。

在 **Definition** 标签页设置状态，其操作各自命名所到达的状态：**Publish**
（主要操作）使 Workflow 可运行，**Save as draft** 保留改动但不发布，**Archive**
将其停用，**Discard changes** 丢弃未保存的改动。编辑一个已发布的 Workflow 并
保存会写入一个新修订。**Revisions** 标签页保存旧版本。编辑器中的删除步骤与删除
输入使用危险操作样式。

### 运行一个 Workflow

Workflow 一经发布，就可用 **Run Workflow** 运行它。你会被带到运行的详情视图，
每个步骤在执行时都会显示自己的状态。你也可以把 Workflow 分派给一个 Issue，
使其作为该 Issue 的工作来运行——见
[对话与 Issue](对话与Issue.md)。

步骤按运行顺序编号。步骤的 Task 以 Workflow 名称和该序号命名，例如
**Release review · 第 2 步**，在其 Task 页面和 Agent 的运行列表中都是如此。每个步骤还会显示它的
id 以及其 Task 和运行的 ID，并附有 **复制** 按钮。

运行成功后，运行的 **Result** 会显示 Workflow 声明的 `result`。没有声明结果的 Workflow
会说明这一点并指向各个步骤：每个步骤在 **Output** 下显示它的产出，位于该步骤收到的、
默认折叠的输入之上。

和 Agent 一样，Workflow 也保留一份带编号的历史，一次运行会记录它所展开的
Workflow 版本，从而使过去运行的记录保持准确。

某个步骤失败后，运行会显示 **Stopping after failure**，并要求其他执行中的
步骤停止。取消某个步骤的 Task 后，Workflow 同样会进入 **Canceling**。
尚未启动的步骤会被阻止。所有已创建的 TaskRun 都结束后，运行才会变成
**Failed** 或 **Canceled**；已有输出仍可在步骤和 Task 中查看。详情页在
等待期间会继续刷新。Server 重启后会继续收尾；失联 worker 由现有的
TaskRun 恢复机制处理。

仍有剩余尝试次数的步骤在失败、超时或失去 worker 时不会让运行停止。它会显示
**Waiting to retry** 及下一次尝试的时间，下一次尝试会在一小段退避（30 秒，
每次翻倍，最长 10 分钟）后在同一个 Task 上运行。步骤会显示当前是第几次尝试，
Task 会保留每一次尝试的运行。取消步骤的 Task 永远不会被重试。运行超过
**Run timeout** 后不再启动新的步骤，并在正在运行的步骤停止后以 **Failed**
结束。

### 回答运行正在等待的内容

当某个步骤需要人时，运行会在该步骤上显示 **Waiting for input**：可能是一个输入步骤，
也可能是某个 Agent 步骤的 Agent 提出了它无法自行决定的问题。等待期间运行不占用 worker。
Workflows 页面上的 **Waiting for input** 列表会显示本 Space 中所有此类请求；打开其中一项
即可进入对应运行，问题与回答控件位于页面顶部。任何可以运行本 Space Workflow 的人都可以
回答，以第一个回答为准。对 Agent 问题的回答会继续该步骤的 Task。**Decline** 会以你给出的
原因让该步骤失败并停止运行，请求过期也是如此。

**Cancel run** 会停止你不再需要的运行：不再启动新的步骤，未回答的问题会关闭，正在运行的
步骤会被要求停止。

## 定时运行一个 Agent

Agent 可以按时间表运行，无需有人点击 Run。打开 Agent 的详情视图，使用
**Schedules** 区块：给 schedule 起个名字，填写每次要交给 Agent 的输入、
一个五字段的 cron 表达式（例如 `0 9 * * 1-5`），以及解读该表达式所用的
IANA 时区（例如 `Asia/Shanghai`）。时区默认为浏览器所在时区。输入时，表单会按
schedule 自己的时钟列出接下来五次运行时间，并在无法识别的 cron 表达式或时区旁
给出说明；保存时会一次性报告所有需要修正的字段。

每次触发都会为该 Agent 创建一个普通的 Task，因此它会出现在 Task 列表中，
拥有自己的状态、轨迹与 Artifact。该区块按 schedule 自己的时钟、在其时区旁列出每个 schedule 的下次与上次触发
时间和它创建的 Task，并允许你编辑、禁用、重新启用或删除它。**Edit** 会以该
schedule 的现有值打开同一个表单；它运行的 Agent 保持不变。删除 schedule 会移除
它的时间表、输入和发送记录，并保留它已经创建的 Task。
如果已触发 Task 列表加载失败，schedule 卡片会显示错误并提供
**Retry triggered tasks**。

连续五次触发都未能启动 Task，或创建者的账号被禁用时，schedule 会自行暂停；
排除原因后重新启用即可。如果服务器在某个触发时刻处于停机状态，恢复后它会
触发一次，然后回到常规时间表，而不会回放每一个错过的时刻。

## 定时运行一个 Workflow

已发布的 Workflow 也能以同样的方式定时运行。打开该 Workflow 的详情页，
切换到它的 **Schedules** 标签页：Workflow 已经选定，你只需给 schedule 起名、
填写其输入表单要求的运行输入（与手动"运行"对话框相同的表单；没有输入的
Workflow 则无需填写）、cron 表达式与时区。每次触发启动一次 workflow 运行，
在 **Show triggered runs** 下列出并显示状态，运行可像其他运行一样打开。
只有已发布的 Workflow 才能被定时——先发布草稿。保存定时任务时会像运行时一样检查输入：Workflow 无法接受的输入，或某个步骤需要 Issue 的 Workflow，会在保存时被拒绝，而不是每次触发都失败。暂停、连续失败处理与错过
触发的行为，与 Agent schedule 完全一致。

### 通过 assistant 把结果发给某人

Owner 和 admin 可以让一个 schedule 通过某个 [space assistant](Portal概览.md#space-设置)
把每次的结果发给一个人，前提是该 assistant 的名册包含这个 schedule 运行的对象。在
schedule 表单的 **Send results to a person** 下先选 assistant，再选接收人：只列出
给该 assistant 写过消息的人，因为它的 bot 只能给这些人发消息。每次运行结束后，
assistant 名册条目标为可放行的字段会通过其 bot 发到此人的聊天中。schedule 一旦会
发送结果，就只有 owner 和 admin 能编辑它；任何成员仍可暂停它。

此后该 schedule 触发的 task 或运行会显示 **Delivery** 列：已发送、等待运行、无法
发送，或未发送并附原因，例如 assistant 已暂停、此人已不在其受众内、其聊天链接已
失效，或结果中没有 assistant 可分享的字段。失败的运行不会发送任何内容。

侧边栏中的 **Schedules** 入口展示该 Space 中所有 Agent 与 Workflow 的全部
schedule，让你看到设置了哪些无人值守的工作，并可在各行中编辑、暂停或删除其中
任何一个；你也可以在此创建一个并选择它运行什么。只要还有 schedule 在运行，
**Pause all** 就会一键暂停该 Space 中的全部 schedule；全部暂停后它变为
**Resume all**，无需逐行操作即可停止或重启所有无人值守的工作。

## 来自 Marketplace 的插件

顶部栏中的 **Marketplace** 图标列出此部署发布的插件——技能、子 Agent、
MCP 服务器和钩子。它是一个浏览界面：安装发生在 Agent 实际运行的地方，
因此目录交给你的是安装命令，而不是一个按钮。见 [插件](插件.md)。

## 下一步

- 把这些分派到实际工作中：[对话与 Issue](对话与Issue.md)。
- 调整一个 Agent 能运行什么：[沙箱](沙箱.md) 和 [工具权限](工具权限.md)。
