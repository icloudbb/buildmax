# Desktop UI 复审（阶段 5）

> **翻译说明：** 本文是[英文原文](../../../contribute/exploratory-runs/2026-12-03-desktop-ui-reaudit.md)的简体中文派生翻译。若中英文存在语义冲突，以英文原文为准。
> **受众：** Desktop 与 `@buildmax/gui` 贡献者、维护者 · **状态：** 待分诊

本文是 [UI 体验专项](../../design/UI体验专项.md)阶段 5 复审的 Desktop 部分。它在阶段 4 的所有改造任务合并后重新运行阶段 0 的旅程，并与 [2026-10-06 Desktop 基线](https://github.com/icloudbb/buildmax/blob/718a6ab3969d35bdba7f66013d8ccfefe7549af8/docs/contribute/exploratory-runs/2026-10-06-desktop-ui-journey-audit.md)对比（问题编号 D1–D20 均指该报告）。Portal 部分见 [2026-12-03-portal-ui-reaudit.md](https://github.com/icloudbb/buildmax/blob/f801f7344e246a098999427623f4a124b20165e5/docs/zh-CN/contribute/exploratory-runs/2026-12-03-portal-ui-reaudit.md)（提交 `f801f734`，其中的问题均已修复）。

**操作者是一个了解仓库的 Agent，而不是新用户。** 每一步都按屏幕上能看到的内容判断，代码只用于解释结果。本次复审是关于产品的证据，不是“非作者操作者旅程”（Q7）。

## 章程

| 字段 | 值 |
|---|---|
| 旅程 | 基线的六条：没有项目时首次启动；打开项目并运行一次编辑文件的对话；查看 diff；使用终端；创建本地 Schedule；登录并进入 Issues 视图。新增：阶段 4 交付的 Home“Waiting on you”。 |
| 原因 | 当每个基线 Blocker 与 Major 都已解决或被接受，且复审没有发现新的 Blocker 或 Major 时，专项即完成。 |
| 初始数据 | 一个新的 `BUILDMAX_HOME`，只含从贡献者 `testing-sandbox` 复制的 `settings.yaml`（四个真实模型），没有项目、会话或登录。一个一次性 Git 仓库 `greeter`，含三个文件和一次提交。 |
| 成功标准 | 每条旅程都能通过可见的控件完成，每一步的状态都清晰可读。 |
| 截图 | 390、768、1280 px 以及原生最小尺寸 640×480，浅色与深色主题，外加 1280 px 下的简体中文。 |
| 模型 | 编辑文件的对话和一次定时运行使用真实模型。 |
| 预算 | 约 40 分钟操作。 |

## 环境

- **源码：** `main` 的 `c9ca3ac4`，工作区干净。
- **Desktop：** 在 macOS 上于 `cmd/buildmax-desktop` 中运行 `wails dev -tags desktop`，`BUILDMAX_HOME` 指向新的 home，并设置 `BUILDMAX_CREDENTIAL_STORE=file`。没有使用 `./make run desktop-dev`，因为它总是使用 `testing-sandbox`。
- **浏览器：** 无头 Chromium 通过与 Portal 部分相同的扩展驱动，驱动位于 `http://localhost:34115` 的 bridge。点击是 Playwright 定位器点击，因此会做命中测试，这一点不同于 Desktop 驱动的 DOM 点击。
- **用于登录的服务器：** Portal 部分的临时集群 `http://localhost:52509`，账号 `alice@buildmax.local`，登录码由 `./make kind login` 生成（准备步骤）。
- **日期：** 2026-12-03，18:57–19:35（UTC+8）。

## 模型

- **GPT-5.6 Luna**（`openai/gpt-5.6-luna`，该 home 的默认模型），使用基线的提示词：

  > Edit src/main.go so main also prints "goodbye" on a second line, and
  > delete the TODO line from NOTES.txt. Keep the change minimal.

  - Trace：3 次 LLM 调用、4 次工具调用（Read、Read、Edit、Edit），耗时 19 秒。
  - Token：提示 15,572（其中 10,251 来自缓存），补全 233。
  - 编辑正确。
- **一次定时运行**，同一模型：提示 3,846、补全 12 个 token。
- **费用：** 未知。两个 trace 都记录了 `cost_incomplete`。

## 探索内容

1. **首次启动。** Home 显示“Open a project to start”，只有一个操作。在 390 与 768 px 下侧边栏折叠，没有溢出；原生窗口的最小尺寸为 640×480。没有保存的主题时，系统深色偏好会以深色启动。
2. **打开项目（辅助）。** 与基线一样，在页面中替换了 `OpenFolderDialog`，使其返回准备好的文件夹。名称自动填为“greeter”。
3. **编辑文件的对话。** 发送的消息立即出现。Edit 审批显示了带“+”标记的行级 diff。选择 **Allow session** 后，模型的第二处修改也是 Edit，因此无需第二次审批（因而没有观察到 D5）。这一轮结束时没有空白气泡。
4. **Diff 查看。** Explorer → **Changes** → `main.go` 打开 diff 标签页：带行号和“+”的 hunk，没有 Git 头部，两种主题下的底色都清晰可见。
5. **终端。** `ls && go run ./src` 输出了文件列表、`hello` 与 `goodbye`。访问 Schedules 后再通过对话行返回，输出仍在。
6. **本地 Schedule。** 在 1280×800 下对话框底部可见。默认值为系统时区、当前打开的项目与“Default (GPT-5.6 Luna)”。空提交会聚焦提示词并给出文字错误。无效的 cron 与无效的时区各自以文字报告，修正对应字段后错误即清除。卡片显示路径末尾、带时区的 cron、Next 或“Paused”，以及“Model: GPT-5.6 Luna on this machine”。19:05 的运行显示“Succeeded”及其模型。之后暂停了该 Schedule，登录后通过确认删除。
7. **登录、Home 与 Issues。** 登录页先询问服务器地址，并带有主题与语言控件。对该服务器它提供了密码、登录码与 Okta。登录后：
   - 已暂停的本地 Schedule 卡片说明，因为提示词现在会发往服务器，它的下次运行会失败，并说明如何修复；
   - Home 跨 Space 显示“Waiting on you: 6 waiting”，并带 Portal 链接；
   - **Issues** 列出了她负责的 Issue；**Start chat** 见下文 D3。
8. **中文一遍。** 首次启动、Schedules 与 Schedule 对话框、带“Waiting on you”的 Home、对话、diff 标签页（“main.go（变更）”）以及 Issues 都以简体中文渲染，没有溢出。

## 基线问题

| 基线 | 等级 | 现状 |
|---|---|---|
| D1 第一轮时发送的消息被隐藏 | Major | 已解决。 |
| D2 审批卡片错误描述修改 | Major | 已解决：行级 diff。 |
| D3 Start chat 不会打开对话 | Major | **应用启动后仍未解决。** 见下文。 |
| D4 登录后静默切换模型 | Major | 已解决：卡片保留其模型，并说明下次运行会失败以及如何修复。 |
| D5 Enter 可能授予更大的权限 | Minor | 代码中已解决，并有测试覆盖（“defaults every approval to allow once”）。未观察到：本次运行只请求了一次。 |
| D6 空白气泡 | Minor | 已解决。 |
| D7 工具卡片隐藏参数 | Minor | 部分解决。见下文。 |
| D8 Diff 难以阅读 | Minor | 已解决。还原与接受操作属于新能力，仍不在范围内。 |
| D9 窄窗口破坏布局 | Minor | 已解决：侧边栏折叠，原生最小尺寸为 640×480。 |
| D10 对话框隐藏按钮 | Minor | 已解决。 |
| D11 Schedule 时间难读 | Minor | 已解决。残留措辞见 N2。 |
| D12 原始且过期的 Schedule 错误 | Minor | 已解决。 |
| D13 Schedules 列表截掉关键信息 | Minor | 已解决；cron 按设计保持原样，旁边是其时区与下次运行时间。 |
| D14 登录页 | Minor | 已解决。 |
| D15 Issues 页头与空状态不一致 | Cosmetic | 已解决；Issue ID 是次要元数据。 |
| D16 终端回滚内容丢失 | Minor | 已解决。 |
| D17 首次启动显示“Continue your work” | Cosmetic | 已解决。 |
| D18 Emoji 标签图标、重复提示 | Cosmetic | 已解决。 |
| D19 “(diff)”未翻译 | Cosmetic | 已解决。 |
| D20 主题忽略系统设置 | Cosmetic | 已解决。 |

### D3（Major，仍未解决）。应用启动后的第一次 Start chat 不会打开对话。

- 页面：Issues → 工作台。
- 复现：
  1. 用一个有已保存标签页的项目登录。
  2. 重启应用（此处为重新加载 bridge 页面）。
  3. 从 Home 的“Waiting on you”或 **Issues** 打开该 Issue。
  4. 在 Project = greeter 时选择 **Start chat**。
- 实际：工作台打开该项目已保存的标签页，选中之前的对话。没有出现新的对话标签页，消息框为空。而提示曾承诺“Starts a new chat with this issue in the message box”。
- 通过两条路径共复现三次。一旦在本次应用运行中进入过该项目，Start chat 就能工作：打开一个“New Chat”标签页，消息框中为“Work on this issue from the "BuildMax QA" space. …”。
- 假设，未验证：项目首次进入时恢复其已保存布局（`useChatStart` 与 `App.jsx` 中的恢复 effect），恢复的布局在新对话加入后替换了工作区，或者 `seedWorkspace` 根本没有看到待处理的启动请求。任务 30 的测试直接注入恢复后的布局，没有经过异步恢复。
- 证据：`d33-issue-start-chat-1280-light`；正常情形见 `d33b-issue-start-chat-sidebar-1280-light`。

### D7（Minor，部分解决）。工具卡片截断参数。

- 卡片现在显示路径末尾（“Read …main.go)”），但宽度仍约 150 px，明明还有空间。“NOTES.txt”显示为“…TES.txt)”，左括号丢失，也没有提示框。
- 证据：`d08-chat-done-1280-light`。

## 新发现

| 严重度 | 数量 |
|---|---|
| Blocker | 0 |
| Major | 0 |
| Minor | 1 |
| Cosmetic | 2 |

**N1（Minor）。Issue 上失败运行的评论是原始 worker 错误。**

- 页面：Issues → 运行失败的 Issue → Discussion。
- 实际：Agent 的评论先是“Run failed.”，然后是 `secret grant unavailable: worker API GET /api/worker/task-runs/<id>/secrets: secret is disabled (409)`。Portal 对同一条评论显示“This Agent's Secret grant is disabled”，指出是哪个 Secret，并提供修复方式。
- Desktop 的 Issue 视图没有其他失败解释或 Portal 链接。Home 中同一 Issue 的条目会打开 Portal。
- 证据：`d32-issue-detail-1280-light`，Portal 的 `a16-issue-discussion-1280-light`。

**Cosmetic。**

- **N2.** Schedule 对话框的标签为“Working directory (optional — defaults to your home)”，而该字段已填好当前打开的项目。
- **N3.** New Project 对话框从末尾截断文件夹路径，隐藏了文件夹名。名称字段会显示它，而 Schedule 卡片已经改为从开头截断。

### 中文界面

- **布局：** 1280 px 下所有截取的视图都没有溢出。
- **未翻译文本：** 模型名、cron 表达式、时区名、fixture 与服务器产生的文本，以及 N1 中的原始 worker 错误。
- 登录页可以原地切换为中文，这是基线无法截取的。

## 未覆盖或无法观察

- **原生窗口行为：** 原生焦点、文件夹选择器（已替换）、打包后的布局与字体、菜单与通知。390 px 截图低于原生最小宽度，只作为布局压力检查。
- **一轮中的第二次审批**（D5 只在代码中检查）。
- **没有模型时的首次启动：** home 预置了模型。
- **从 Issues 视图写入**（**Move to**、发表评论）、取消一轮、fork、rewind、Launchpad 与记忆。
- **浏览器登录：** Okta 与 Portal 批准流程会打开系统浏览器。
- 纯键盘操作、屏幕阅读器与缩放。

## 清理

- 本地 Schedule 已通过确认删除。
- 本报告之后停止 `wails dev` 与驱动浏览器。审查用的 home 与 `greeter` 保留在被 git 忽略的 `.artifacts/ui-reaudit-20261203/` 下。
- 用于登录的集群随 Portal 部分的清理一起删除。

## 后续

- **D3** 需要一个修复任务：先在测试中通过异步布局恢复复现它，再让待处理的启动请求在恢复后保留。
- **D7、N1、N2、N3** 小而可拆分。N1 可以复用 Portal 的失败解释渲染来显示评论中的失败内容。
