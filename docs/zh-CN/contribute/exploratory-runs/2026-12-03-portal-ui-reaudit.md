# Portal UI 复审（阶段 5）

> **翻译说明：** 本文是[英文原文](../../../contribute/exploratory-runs/2026-12-03-portal-ui-reaudit.md)的简体中文派生翻译。若中英文存在语义冲突，以英文原文为准。
> **受众：** Portal 与 `@buildmax/gui` 贡献者、维护者 · **状态：** 待分诊 —— N1 已于 2026-12-10 修复；N2–N9 仍未解决

本文是 [UI 体验专项](../../design/UI体验专项.md)阶段 5 复审的 Portal 部分。它在阶段 3 的所有改造任务合并后重新运行阶段 0 的旅程，并与 [2026-10-06 Portal 基线](https://github.com/icloudbb/buildmax/blob/718a6ab3969d35bdba7f66013d8ccfefe7549af8/docs/contribute/exploratory-runs/2026-10-06-portal-ui-journey-audit.md)对比（问题编号 P1–P27 均指该报告）。Desktop 部分见 [2026-12-03-desktop-ui-reaudit.md](2026-12-03-desktop-ui-reaudit.md)。

**操作者是一个了解仓库的 Agent，而不是新用户。** 它知道路由、fixture 数据以及每个基线问题由哪个任务承接。每一步都按屏幕上能看到的内容判断，代码只用于解释结果。本次复审是关于产品的证据，不是“非作者操作者旅程”（Q7）。

## 章程

| 字段 | 值 |
|---|---|
| 旅程 | 基线的七条：首次登录并认识 Space；创建 Issue 并运行到出结果；从 Issue 与 Administration 诊断失败的运行；编写并运行 Workflow；设置 Schedule；找到共享的 Artifact 或 File；邀请成员并修改其角色。 |
| 原因 | 当每个基线 Blocker 与 Major 都已解决或被接受，且复审没有发现新的 Blocker 或 Major 时，专项即完成。 |
| 角色与初始数据 | `nora@buildmax.local`：只有个人 Space 的新账号。`alice@buildmax.local`：“BuildMax QA”的所有者兼系统管理员，带有 `./make kind fixtures --runs` 的数据。 |
| 成功标准 | 每条旅程都能通过可见的控件完成，每一步都说明工作处于什么状态、下一步做什么。 |
| 截图 | 关键页面在 390、768、1280 px 下的浅色与深色主题，以及 1280 px 下的简体中文一遍。 |
| 范围与改动 | 只使用自有的临时集群。在其中创建了：一个 Agent、三个 Issue、一个 Workflow 及其一次运行、一个 Schedule；一次已撤回的角色变更；一次被拒绝的邀请。 |
| 模型 | 只用集群内的 mock 模型（免费、确定性）。 |
| 预算 | 约 50 分钟操作。 |

## 环境

- **源码：** `main` 的 `c9ca3ac4`，阶段 3 的最后几个任务（48、50）与修复不稳定测试的改动已合并；工作区干净。
- **部署：** 临时 kind 集群 `buildmax-eph-ee6518fa`，由该提交用 `BUILDMAX_KIND_EPHEMERAL=1 ./make kind up` 创建，因此镜像即该源码。Portal 位于 `http://localhost:52509`。种子数据来自 `./make kind fixtures --runs`。
- **浏览器：** 仓库 Playwright 安装中的无头 Chromium，由 [Portal 驱动](../../../../.buildmax/skills/drive-portal/SKILL.md)的一个副本逐条命令驱动；该副本扩展了截取原始视口以及设置宽度、主题、语言和系统配色方案的能力。点击是 Playwright 定位器点击，因此会做命中测试。
- **准备而非旅程：** 与基线一样，用 `./make kind login <email>` 生成登录码。
- **日期：** 2026-12-03，19:09–19:40（UTC+8）。

## 探索内容

1. **首次登录。** Nora 落在 **Issues**，列表上方是“Waiting on you”：没有等待她的事项，并提供 **Create an Issue**。侧边栏项是带 `aria-current` 的链接。登录前后都没有控制台错误，任何宽度下都没有溢出。
2. **从 Issue 到结果。** New Issue 表单说明当前没有可以运行它的执行者，并提供 **Create an Agent**。从表单创建 Agent 后，表单回来时已选中该 Agent，标题与描述都保留。**Run agent** 留在 Issue 上并显示运行中，然后显示“Latest run: Succeeded”和 Agent 的回复。Overview、Results 与 Runs 一致。Task 以 Issue 命名，刷新前后都是。
3. **失败的运行。** “Unblock the QA endpoint report”（fixture，执行者 QA Blocked Agent）在 Issue、Task、其 Details 与 Run details 上都显示：“This Agent's Secret grant is disabled”、是哪个 Secret，以及作为主操作的 **Open the Agent to fix its Secret grant**。运行前，失效的授权就在 **Run agent** 旁标出。Run details 解释了为何没有 trace，也没有记录 404。Administration 列出原因与下一步，使用人类可读的标签，原始值作为次要文本。
4. **Workflow。** **New Workflow** 打开整页。步骤叫“Step 1”，Agent 按名称列出，Issue 访问权限用文字表达。草稿显示“Publish this Workflow to run it.”。**Publish** 之后，运行成功。运行页说明该 Workflow 没有声明整体结果，并把步骤的 **Output** 标在其输入之上。
5. **Schedule。** 表单的时区默认取浏览器的时区。无效的 cron 与无效的时区会同时以文字报告。有效输入会预览“Next runs (Asia/Shanghai)”。行上提供 **Edit**、**Pause**、**Delete**，页头只有 **Pause all**。
6. **共享的 Artifact 或 File。** Files 打开于“All files”，打开的文件夹在刷新后仍在 URL 中。Artifacts 标出共享的那一个（“Public link · expires …”），并提供 **Shared only** 和按名称搜索。
7. **成员。** 待处理的邀请显示 `dave@buildmax.local`。未知邮箱会以用户能理解的措辞被拒绝。角色变更会请求确认、显示“Saved”并持久保存；之后已撤回。在 390 px 下八个设置标签会换行。
8. **中文一遍。** 落地页、失败的 Issue、有结果的 Issue、Workflow 运行、Schedules、Files、Chat、Space 设置、角色确认以及 Administration 都在 1280 px 下以简体中文阅读过，没有页面溢出。
9. **多 Space 成员的落地页。** Alice 的第一个页面是她的个人 Space，显示没有等待她的事项。见 N1。

## 基线问题

| 基线 | 等级 | 现状 |
|---|---|---|
| P1 Issue 结果有五种说法 | Major | 已解决：只有一个 **Latest run** 答案，与 Results、Runs 一致；Workflow 运行说明为何没有整体结果。 |
| P2 原始错误与徒劳的重试 | Major | 已解决：用用户的话说明原因与修复，修复在前；已知失效的授权在运行前就被标出。 |
| P3 从 Issue 无路可到执行者 | Major | 已解决：表单会说明并创建 Agent，保留草稿。 |
| P4 邀请只有不透明 ID | Major | 已解决：显示受邀者的邮箱。 |
| P5 Administration 中的原始标识符 | Minor | Administration 中已解决。残留：Space 设置的 Overview 在两种语言下仍显示原始配额等级 `pro`，而 Administration 显示“Pro”。 |
| P6 已取消的运行计为失败 | Minor | 代码中已解决：`successRate` 只统计成功与失败。用 mock 无法在屏幕上观察到。 |
| P7 Files 根目录为“home”，文件夹不在 URL 中 | Minor | 已解决。 |
| P8 Task 命名不稳定 | Minor | 已解决：Task 按来源命名，生成的标题作为次要信息。 |
| P9 运行会离开 Issue | Minor | 已解决。Issue 的状态仍不会自动变化，任务 24 有意把它留给人来改。 |
| P10 Workflow 编写拥挤且满是开发者术语 | Minor | 编辑器中已解决。残留：运行页的图与步骤标题仍以机器 ID（`step_7739633c`）命名步骤。 |
| P11 步骤输出无标签 | Minor | 已解决。 |
| P12 Schedule 表单薄弱 | Minor | 已解决。列表中的时间见 N3。 |
| P13 面向运维的邀请错误 | Minor | 已解决。 |
| P14 角色变更无确认 | Minor | 已解决：浏览器确认，然后显示“Saved”。390 px 下见 N2。 |
| P15 Agent 文案与范围矛盾 | Minor | 已解决。 |
| P16 侧边栏不是导航 | Minor | 已解决：带 `aria-current="page"` 的链接。 |
| P17 工作视图中的原始 ID | Minor | 已解决，只是 Run details 的第一行仍是原始运行 ID。 |
| P18 原始 Markdown 片段 | Cosmetic | 已解决。 |
| P19 共享的 Artifact 找不到 | Minor | 已解决。 |
| P20 390 px 下设置标签被隐藏 | Minor | 已解决：会换行。 |
| P21 标题重复 | Cosmetic | 已解决。 |
| P22 1.3 MB 未压缩脚本 | Minor | 按专项的决定接受至 R5。重新测量：1,367,907 字节，在 kind 上仍未压缩。 |
| P23 403 与 401 噪声 | Cosmetic | 已解决：登录前后都没有控制台错误。 |
| P24 默认蓝色的管理链接 | Cosmetic | 已解决。 |
| P25 复数语法 | Cosmetic | 已解决。 |
| P27 主题忽略系统设置 | Cosmetic | 已解决：没有保存的选择时，系统深色偏好会以深色启动。 |

## 新发现

| 严重度 | 数量 |
|---|---|
| Blocker | 0 |
| Major | 1 |
| Minor | 4 |
| Cosmetic | 4 |

N4、N5、N8 分别是 P10、P5、P17 的残留，列在这里以便分诊。

### Major

**N1. 多 Space 成员落在没有等待事项的 Space，并被如此告知，而他们的工作在另一个 Space 中等待。** *状态可读性；专项的 D6 目标。*

- 页面：登录后的第一个页面。
- 复现：
  1. 在新的浏览器中以 `alice@buildmax.local` 登录。
- 实际：
  - Portal 打开 Alice 的个人“My Space”的 **Issues**。“Waiting on you”显示“Nothing in this Space is waiting on you.”。
  - 切换到“BuildMax QA”后有六项在等她：一个她负责、运行失败的 Issue，两次失败的运行，一次等待她回答的运行，以及两个 Workflow 请求。
  - Space 切换器没有任何迹象表明另一个 Space 有等待的工作。
- 按[导航记录](../../design/Portal导航与Space上下文.md)的决定 5，该区块限于 Space 范围，文案也写了“in this Space”，因此它是准确的。但 D6 承诺的结果——一个人无需寻找就能看到等待自己的工作——只有落在正确的 Space 时才成立。这正是基线自己的人物设定。读取所有 Space 的 Desktop Home 对同一账号显示了全部六项。
- 预期：第一个页面把成员引到等待他们的工作，无论它在哪里。例如落在有等待工作的 Space，或列出有等待工作的其他 Space。这会重新审视决定 5，需要维护者决定。
- 证据：`a01-alice-landing-1280-light`、`a02-qa-landing-1280-light`、`a02-qa-landing-zh-1280`。

### Minor

**N2. 在 390 px 下，角色变更的“Saved”消息被布局到屏幕外。**

- 页面：Space 设置 → Members，390 px。
- 复现：修改某个成员的角色并接受确认。
- 实际：“Saved. `carol@buildmax.local` is now admin.”被放在成员行旁边、卡片宽度之外。除非横向滚动面板，否则看不到它，而且它让面板可以横向滚动。
- 证据：`a28-role-saved-390-light`。

**N3. Schedules 列表以浏览器时区显示下次运行时间且不加标注，而表单以 Schedule 的时区预览。**

- 页面：Schedules 列表与 Schedule 表单。
- 表单预览为“Next runs (Asia/Shanghai) · Mon, Dec 7, 2026, 09:00 AM”。行上为“next 12/7/2026, 9:00:00 AM”，由 `useTimestamp()` 以浏览器时区格式化，带秒。
- 当两个时区不同时，同一个 Schedule 会显示两个钟点，只有其中一个注明了时区。Desktop 以 D11 修复了同样的问题。
- 由代码确认。未在屏幕上复现：浏览器时区与 Schedule 的 UTC 偏移相同。

**N4. Workflow 运行页以机器 ID 命名步骤**（P10 的残留）。

- 图节点标题为 `step_7739633c`，步骤标题为“Step 1 step_7739633c”，而编辑器把同一步骤叫“Step 1”。

**N5. Space 设置显示原始配额等级**（P5 的残留）。

- Overview 显示“Quota tier: pro”与“配额等级：pro”；Administration 显示“Pro”。“Your role”已翻译。

### Cosmetic

- **N6.** 在 390 px 下，**New Issue** 紧贴“Waiting on you”卡片。
- **N7.** 在 Workflow 编辑器中，只有一个步骤的画布会放大到节点比画布还大。
- **N8.** Run details 的第一行是原始运行 ID（P17 的残留）。
- **N9.** Files 仍在线条图标中使用 emoji 文件夹与文件图标（📁、📄）以及 ▶/▼ 字符。基线的风格建议点名过它们。

### 中文界面

- **布局：** 1280 px 下没有页面溢出。
- **未翻译文本：** fixture 数据、服务器产生的文本（Task 提示词、Workflow 请求提示词）、N5 中的配额等级，以及作为值的 cron 表达式与 IANA 时区名。
- 角色确认、Administration 的原因与下一步、失败解释以及 Schedule 错误都已翻译。

## 未覆盖或无法观察

- 发送消息的 Chat，以及任何真实模型。所有运行都用 mock，因此生成的标题都是“deployment smoke ok”。
- Okta/OIDC 与密码登录；Desktop 到 Portal 的登录批准。
- File 与 Artifact 上传（原生文件选择器）。
- 回答 Workflow 请求或运行的提问。
- 取消运行（P6 只在代码中检查）。
- 浏览器时区与 Schedule 时区不同的情形（N3 只在代码中检查）。
- 屏幕阅读器、纯键盘操作与 200% 缩放。
- 生产入口的压缩（P22）。

## 清理

- 本报告之后用 `./make kind down` 删除临时集群。
- 驱动浏览器已关闭。截图保留在被 git 忽略的 `.artifacts/ui-reaudit-20261203/` 下。

## 后续

- **N1** 已修复。维护者于 2026-12-10 决定修订导航记录的决定 5：Portal 现在落在一个全局页面，列出该用户所在的每个 Space 中等待其处理的工作，数据读自 `GET /api/needs-me`。
- **N2–N5** 是小而可拆分的修复，可以合成一个 Portal 任务。
- **N6–N9** 属于外观问题，可与 N2–N5 一起修，也可以不修。
