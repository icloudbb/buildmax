# BuildMax

[English](README.md) | **简体中文**

[![CI](https://github.com/icloudbb/buildmax/actions/workflows/ci.yml/badge.svg)](https://github.com/icloudbb/buildmax/actions/workflows/ci.yml)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

> **📣 招募维护者。** BuildMax 目前只有一位维护者，已经没有足够的时间独自维护。
> 如果你不只想提交补丁，还愿意一起把这个开源 Agent 运行时做下去，请看
> [招募维护者](#招募维护者)。

**一个开源的 Agent 运行时，既能在本地使用，也能为 Space 私有化部署。**

你可以通过 CLI/TUI 或 Desktop 在本地运行 BuildMax，使用自己的模型端点；也可以为一个
Space 部署它，获得集中管理的模型、后台 worker、共享结果和治理能力。两种方式使用同一套
Go Agent Core，从个人使用走向组织使用时，不需要换一个 Agent。

> **同一个 Agent Core，从一位开发者到整个组织。**

- **[在本地试用](#在本地试用-buildmax)** —— 一个用户、一个目录，不需要 BuildMax Server
- **[为 Space 运行](#为-space-运行-buildmax)** —— 私有化部署、共享工作、集中管理的模型和后台执行
- **[参与共建](#参与共建-buildmax)** —— 为运行时、本地体验、企业平台或信任边界做贡献

> **状态：Alpha。** 在稳定版发布之前，接口、部署指引和运行时行为都可能快速变化。目前已支持
> 密码登录、由运维人员协助的账户恢复以及 Portal OIDC 登录，但登录没有速率限制，没有第二
> 因素认证，OIDC 也尚未完成真实身份提供商的资格验证。对外开放 Server 之前，请阅读
> [认证文档](docs/zh-CN/deploy/authentication.md)；参与贡献之前，请阅读
> [CONTRIBUTING.md](CONTRIBUTING.md)。

## 为什么选择 BuildMax

- **本地使用不需要控制平面。** CLI/TUI 和 Desktop 可以直接调用你自己的模型提供商、兼容网关或
  本地推理端点。BuildMax Server、账户和 Space 都是可选的。
- **企业使用不需要第二个 Agent。** 私有化部署在本地所用的同一个运行时之外，增加了 Space
  身份、集中批准的模型别名、worker、共享结果、用量统计和审计。
- **天生可移植。** 核心使用 Go 编写，CLI 是单个二进制文件，模型不绑定任何一家厂商，工具可以
  通过 MCP、技能、子 Agent、Hook 和插件扩展。

面向用户的几个界面各有分工：

| 界面 | 用途 |
|---|---|
| **CLI/TUI** | 在终端中快速进行本地执行，包括会话和脚本 |
| **Desktop** | 管理工作区、会话和结果的本地个人工作台 |
| **Portal** | Space 工作、Workflow、后台运行、共享产出和治理 |

## 在本地试用 BuildMax

从 [Releases](https://github.com/icloudbb/buildmax/releases) 下载二进制文件，或者运行：

```bash
go install github.com/icloudbb/buildmax/cmd/buildmax@latest
```

配置模型，这会写入 `~/.buildmax/settings.yaml`：

```bash
buildmax init --api-key sk-your-key-here
buildmax doctor
```

上面的命令会通过 OpenRouter 配置 `openai/gpt-4o-mini`。任何兼容 OpenAI 的端点都可以使用；
例如 `buildmax init --model llama3.1 --api-url http://localhost:11434/v1` 会改为指向本地端点。
省略 `--api-key` 可以稍后再填写密钥。`buildmax doctor` 只检查本地配置，不会联系模型提供商。

然后在一个目录中运行它：

```bash
buildmax -p "Summarize what this project does"   # 执行一条提示并打印回答
buildmax                                         # 交互式 TUI
```

当前目录就是 Agent 的工作区：它会在这里真实地读取、搜索、编辑文件并运行 shell 命令。请从一个
可以回退的 git 目录开始，或者使用 [`sample-data/`](sample-data/README.md)，其中有十五组可随时
丢弃的数据集，专门用来让你指给 Agent 看它如何工作。

完整教程：**[快速上手](manual/zh/快速上手.md)**。

## 为 Space 运行 BuildMax

Space 部署在同一个 Agent Core 之外增加了 Server、Portal 和 worker。最快的完整路径是
Docker Compose：

```bash
git clone https://github.com/icloudbb/buildmax.git
cd buildmax
./make compose smoke
```

这个冒烟测试使用确定性模型，不需要提供商密钥，会完整验证一次对话、一次后台 TaskRun 和一次
Artifact 往返。Compose 适合单机评估和贡献者使用。如果要进行交互式部署或部署到私有集群，请从
[Compose 快速入门](docs/zh-CN/deploy/compose.md)、[部署概览](docs/zh-CN/deploy/overview.md)和
[`deployment/production/`](deployment/production/README.md) 下可直接阅读的 Kubernetes 参考配置
开始。[支持矩阵](manual/zh/支持与状态.md)说明了当前 Alpha/Beta 的边界；在阅读
[认证](docs/zh-CN/deploy/authentication.md)和[沙箱](manual/zh/沙箱.md)指引之前，不要对外开放部署。

## 文档

**[docs/zh-CN/](docs/zh-CN/README.md)** 是按任务组织的中文文档入口。

| | |
|---|---|
| [安装](manual/zh/安装.md) · [快速上手](manual/zh/快速上手.md) · [支持矩阵](manual/zh/支持与状态.md) · [核心概念](manual/zh/核心概念.md) | 入门 |
| [Hook](manual/zh/钩子.md) · [沙箱](manual/zh/沙箱.md) | 控制 Agent 可以做什么 |
| [Compose 快速入门](docs/zh-CN/deploy/compose.md) · [本地 kind](docs/zh-CN/deploy/local-kind.md) · [部署](docs/zh-CN/deploy/overview.md) · [认证](docs/zh-CN/deploy/authentication.md) | 为 Space 运行 |
| [配置](docs/zh-CN/reference/configuration.md) · [CLI](manual/zh/命令行.md) · [Webhook](docs/zh-CN/reference/webhook.md) | 参考资料 |
| [路线图](docs/zh-CN/ROADMAP.md) · [设计文档](docs/zh-CN/design/设计文档索引.md) | 发展方向及其原因 |
| [参与贡献](CONTRIBUTING.md) · [支持](.github/SUPPORT.md) · [更新日志](CHANGELOG.md) | 项目参与和版本发布 |

## 招募维护者

BuildMax 正在寻找愿意把它继续做下去的开发者。目前只有一位维护者，能投入的时间很少，所以项目的
未来取决于那些真正想参与决定方向的人。你可以负责一个领域，也可以一起主导整个项目。

最需要熟悉以下任一方向的人：

- **Go** —— Agent Core、CLI/TUI、Server 和 worker
- **React 和 TypeScript** —— Portal、Desktop 及其共享组件
- **Kubernetes 和安全** —— 部署、沙箱和凭据
- **项目日常维护** —— Issue 分类、评审、测试、文档和版本发布

你将加入的是：

- 一个能实际运行、定期发布的 Alpha 项目，而不是空仓库
- 说明系统如何工作、为何如此设计的[架构文档](docs/zh-CN/contribute/architecture/README.md)和
  [设计文档](docs/zh-CN/design/设计文档索引.md)
- 不需要模型 API 密钥就能在本地运行的测试和检查
- Apache 2.0 许可证，以及欢迎 Agent 辅助贡献的
  [AI 优先工作流](CONTRIBUTING.md#ai-first-development-and-accountability)

**想加入的话，** 请发起一个
[Discussion](https://github.com/icloudbb/buildmax/discussions/new?category=general)，中文或英文都可以，
说明你对哪个领域感兴趣、做过什么，以及大致能投入多少时间。你也可以直接从拉取请求开始：如
[MAINTAINERS.md](.github/MAINTAINERS.md) 所述，新增维护者会考虑持续的贡献、评审质量和可靠性。
我们会尽力回复，但不保证响应时间。

## 参与共建 BuildMax

BuildMax 仍处于早期，许多重要的运行时和产品决策还在公开讨论和制定中。

**目前最迫切的需求是测试。** 代码库变化很快，因此为现有但未经测试的行为补充回归覆盖，与新增功能
同样有价值，而且不需要先进行设计讨论：参见[测试](docs/zh-CN/contribute/areas.md#测试)。

也欢迎在以下四个主要领域做贡献：

- **Agent 运行时** —— 工具调用、上下文持久性、模型、MCP、技能、子 Agent 和轨迹
- **本地体验** —— CLI/TUI、Desktop、工作区、会话和结果
- **企业平台** —— Portal、worker、集中管理的模型、部署和 Space 治理
- **信任与安全** —— 沙箱、权限、凭据、Hook、审计和可观测的执行边界

先阅读[贡献领域](docs/zh-CN/contribute/areas.md)，然后选择一个
[`good first issue`](https://github.com/icloudbb/buildmax/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22)、
[`help wanted`](https://github.com/icloudbb/buildmax/issues?q=is%3Aissue+is%3Aopen+label%3A%22help+wanted%22)
或
[`agent-ready`](https://github.com/icloudbb/buildmax/issues?q=is%3Aissue+is%3Aopen+label%3A%22agent-ready%22)
任务。最后一个标签表示该 Issue 有明确的范围、验收标准和验证命令，并不要求使用 AI Agent。

完成首次贡献的整个流程大约需要十五分钟，不需要模型 API 密钥：
[你的第一个拉取请求](docs/zh-CN/contribute/first-pr.md)。

## 从源码构建

```bash
./make doctor     # 检查贡献者工具版本，不做任何更改
./make build cli  # 只构建 CLI，只需要 Go
./make test       # 在 ./testing-sandbox 下运行 go test ./...
./make check go   # 拉取请求检查中的 Go 部分
./make check ci   # 拉取请求运行的全部检查
./make build      # 构建全部内容，包括三个前端：还需要 Node
./make run server # 运行已构建的 buildmax-server
./make run portal # Portal 开发服务器
```

有 `go.mod` 中指定版本的 Go 和 git，就可以运行 `./make doctor`、`./make build cli`、
`./make test` 和 `./make check go`，这已经是完整的 Go 贡献流程。凡是需要构建前端的命令，还需要
`.node-version` 中指定版本的 Node：`./make build`、`./make check ci` 和 `./make run portal`。
在 Windows 上使用 `make.bat`，命令相同，两者都会转发到 `tools/mk` 中的 Go 任务运行器。
`./make help` 按用途分组列出所有命令，并在下方给出贡献者路径；`./make help <command>` 或
`<command> --help` 显示单个命令的参数和示例。构建、测试、检查和 lint 都不需要模型 API 密钥。

仓库中有两个目录是测试数据，而不是产品代码：[`sample-data/`](sample-data/README.md) 存放上文提到的
数据集，可以上传到 Space 工作区，让全新的 Portal 部署有内容可处理，也可以让 CLI 指向其中一组；
`evaluation/suite/` 存放评测任务，每个任务都包含试验的初始状态和用于评判的评分器。使用
`./make eval` 运行 CLI 任务；使用 `./make eval --surface worker` 明确选择 worker 任务，或使用
`--surface all` 同时运行两者。

第一次参与？**[你的第一个拉取请求](docs/zh-CN/contribute/first-pr.md)**涵盖从克隆到提交拉取请求的
完整流程。仓库目录结构见[仓库布局](docs/zh-CN/contribute/repo-layout.md)。

## 安全

BuildMax 会调用由模型选择的工具和 shell 命令。请把每一份运行时配置都视为一道执行边界：使用专用凭据、
最小权限的工作区访问和明确的网络策略。[Bash 沙箱](manual/zh/沙箱.md)和
[运行时 Hook](manual/zh/钩子.md)可以收紧这道边界，但不能代替对部署可访问范围的审查。切勿提交凭据。

请私下报告漏洞：[SECURITY.md](SECURITY.md)。

## 社区

安装配置问题、早期产品想法、部署经验和作品展示，请使用
[GitHub Discussions](https://github.com/icloudbb/buildmax/discussions)。已确认的缺陷和可供贡献者
接手的工作请提交到 [Issues](https://github.com/icloudbb/buildmax/issues)。

开发检查、架构边界和拉取请求指引见 [CONTRIBUTING.md](CONTRIBUTING.md)。社区参与遵循
[行为准则](.github/CODE_OF_CONDUCT.md)；支持渠道和项目决策规则见
[SUPPORT.md](.github/SUPPORT.md) 和 [GOVERNANCE.md](.github/GOVERNANCE.md)。

## 许可证与名称

本项目采用 [Apache License 2.0](LICENSE) 许可。该许可证不授予 BuildMax 名称和标志的使用权，参见
[TRADEMARKS.md](.github/TRADEMARKS.md)。

> **翻译说明：** 本文是[英文原文](README.md)的简体中文派生翻译。若中英文存在语义冲突，以英文原文为准。
