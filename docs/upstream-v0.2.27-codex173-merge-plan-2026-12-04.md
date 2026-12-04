# v0.2.27 / Codex 0.173 合并、适配方案

核查日期：2026-12-04，Asia/Shanghai。本文件是下一轮计划，不代表已合入新版本。

后续状态：本计划及下面的用户修订已在专用分支执行，实际行为与验证结果见 [实施报告](upstream-v0.2.27-codex173-merge-report-2026-12-04.md)。下文“本轮只做分析”等表述保留为批准前的历史记录。

## 已批准的实施修订（2026-12-04）

用户已批准实施，并对下文原方案作出以下覆盖性修改；原分析保留作对照，实际实现以本节为准：

- 不实施安全审查详情脱敏，保留上游返回的详情及本地现有错误转发逻辑，不合入删除 `misalignment` 的行为。
- 客户端生成模板使用生效的 `[sandbox_workspace_write] network_access = true`，不继续保持无效的旧字符串配置。
- 其他本轮新功能遵循上游行为：包括默认启用的前输出 reset 一次重试、thinking budget 对 max_tokens 的补足，以及 Antigravity 中途 system 的兼容处理；不增加原方案建议的默认关闭开关或额外预算改写策略。其重复执行/费用、显式上限及角色映射影响在最终报告中说明。
- 已有 fork 自定义能力、隔离、去广告及客户端原生上下文/压缩保护继续保留；功能重叠处只维护一套实现。仍固定 v0.2.27，不整批合入未发布 main。
- 本次在专用分支实现、测试并提交，暂不合回 main 或 push。
- 实施期间另获用户明确批准：将现有 DOMPurify 升级至 3.5 修复线（最低修复版 3.5.0，实际锁定补丁版 3.5.1），更新覆盖规则/锁文件并重跑前端验证；这属于额外安全修复，不是 v0.2.27 自带更新。

## 1. 本轮已完成的操作

- 原分支 `merge/upstream-v0.2.26-codex172-compat` 的内容已经全部提交，工作区干净，因此没有制造空提交。
- 已 fast-forward 合回 main，并执行 `git push origin main:main`。本地 main、origin/main 和 GitHub 实际 `refs/heads/main` 已核对为 `bb05d0bc6ff92104ecad12e708afe79539ff08a9`，应用版本仍为 0.2.26。
- 只推送自己的 `syx0310/sub2api`，没有创建 PR、推送上游、部署或构建 Docker。
- 已 fetch 上游并拉取 Codex 客户端：`/home/siyixuan/codes/codex` 执行 `pull --ff-only origin main`，从 `ba431841b4b4993ccf63dcaecb8e3eea5492cd2c` 更新至 `9a02cfab4a2dfc574174b9b4ceff7aa2e6943575`，增加 285 个提交，客户端工作区干净。
- 新版本只做了源代码、提交历史、客户端和只读 merge-tree 检查；没有开始 v0.2.27 合并，没有修改应用代码，也没有把上一轮测试成绩当成本轮新版本验证结果。

## 2. 固定版本与范围

| 对象 | 本轮核对结果 | 处理方式 |
|---|---|---|
| sub2api 最新稳定 release | **v0.2.27**，commit `4f41f253f4422753ce7ba16f7ad7ab5d0bdf05e5`；12 月 2 日 16:35:24 北京时间发布 | 下一轮固定合并目标；tag 内 VERSION 已为 0.2.27 |
| sub2api 上游 main | `874e1b337a0d3b2c9c476454909cec1df119e8a7` | release 之后还有 55 个提交，37 个非 merge；不整批混入本轮 |
| Codex 最新稳定 release | **rust-v0.173.0**，commit `fcff6f6317b59220fa4a928b10c8f75cc706960d`；12 月 2 日 10:16:28 北京时间发布 | 默认 UA / Version 从 0.172.0 更新至 0.173.0 |
| Codex 最新预发布 | rust-v0.175.0-alpha.27，commit `03b71bbdd8e8be92d574a8be9499c0a879cf5366` | 只作为前向兼容参考，不作为默认身份 |
| 本轮 Codex main | `9a02cfab4a2dfc574174b9b4ceff7aa2e6943575` | 参考实际请求结构；不能把 main 的能力说成稳定版已支持 |

发布来源：[sub2api v0.2.27](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.27)、[Codex 0.173.0](https://github.com/openai/codex/releases/tag/rust-v0.173.0)、[Codex alpha.27](https://github.com/openai/codex/releases/tag/rust-v0.175.0-alpha.27)。按 openai-docs 技能要求，同时核对了[官方更新日志](https://learn.chatgpt.com/docs/changelog)，再用本地客户端实现和测试判断转发语义。

标识说明：上述是解引用后的 commit；对应 annotated tag 对象分别为 `bf6ede462`、`1920a2494`、`152b4c2e5`。合并祖先校验使用 tag 解引用后的提交，不混淆两类 SHA。

建议新分支：`merge/upstream-v0.2.27-codex173`，从上述自己的 main 创建。批准实施后才创建和合并，本轮不提前操作。

上游 v0.2.26 → v0.2.27 共 **86 个提交、46 个非 merge 提交**，179 个文件，新增 9,946 行、删除 716 行。其中 v0.2.26 的 VERSION 修正已经合入本 fork，因此相对当前 main 真正尚未进入祖先链的是 85 个提交、45 个非 merge 提交。不是只看 release 的功能摘要。

## 3. v0.2.27 更新及合并取舍

| 更新 | 计划 | 需要保留或修正的边界 |
|---|---|---|
| OpenAI 出字前连接 reset 同号重试一次 | 有条件采用机制，新增明确开关且默认关闭 | 没有向客户端输出不等于上游未执行、未计费；详见 4.1 |
| 429 / 全池冷却返回 Retry-After | 采用 | 不覆盖已有真实上游重试提示，不把政策拒绝变为可重试错误 |
| WS → HTTP bridge 重放历史限额 | 采用，包括 release 内三次配套修正 | 单连接 64 MiB、进程保留历史 512 MiB；超额不能删部分历史继续生成 |
| Codex WS `input:string` 规范化 | 采用在上游出站副本上转换的实现 | 仅 Codex 协议路径，不把所有 Responses provider 一律改写 |
| 模型目录 ETag 与 WS metadata 对齐 | 采用弱 ETag 等等价改进；保留本地隔离实现 | 不叠加一个 group-only 映射缓存；保留本地 key/group/version/platform 等隔离 |
| 分组保留隐藏 `codex-auto-*` 模式的开关 | 采用，默认关闭 | 保留上游 hide 状态；不绕过模型允许列表、账号权限和 Guardian 隔离 |
| 原生 browser_tabs / agent 上下文兼容 | 保留本地原生结构方案，补上游用例 | 不采用把原生 ExternalMessage 改成 user 文本的主逻辑 |
| 对外剥离安全审查详情 | 按共享账号隐私边界采用并补齐所有出口 | 会影响 Codex 的审查后手动继续入口，不能称为无损协议变更；详见 4.5 |
| Responses → Anthropic thinking budget 修复 | 适配后采用 | 不允许抬高调用方显式设置的 max_output_tokens；详见 4.2 |
| 内容审计排除账号、同步快路径及 Stop | 采用并补完整生命周期接线 | 排除仅作用于该内容审计；并发槽、计费预占及每轮审计仍须正确释放/归因 |
| 调度器跳过未变化账号缓存写入 | 采用并验证读写成本和并发一致性 | 不能丢 credits 等本地摘要字段；批量编码需要受控内存 |
| API-key Chat 发送隔离 X-Session-ID | 采用显式配置，默认关闭 | 不改变 OAuth 的 device-on/session-off；不跨 Key/账号复用身份 |
| Grok subscription_tier 摘要 | 采用 | 与本地 credits、影子账号等摘要字段并存，不用上游摘要覆盖本地字段集合 |
| Gemini 4 Argon / Carbon 常规价格更新、Antigravity 映射价格同步 | 采用对应模型更新，核对价格来源与优先级 | 不重写旧用量、不改变 GPT-6.x 本地定价；保留本轮 PricingAt 快照 |
| Antigravity 中途 system 保持历史位置 | 不直接接受任意 system → user 的改写 | 本地 system/developer/instructions 策略优先；只考虑可确定的 harness 通知兼容 |
| Vertex 工具参数 Schema 修正 | 采用字段级修正 | 只改 provider 明确不接受的 Schema 包装，不改工具参数正文、结果顺序和 ID |
| 手动 reset 优先消耗最早到期重置卡 | 采用 | 仍是管理员手动动作，不启用自动充值或自动重置，不重开 credits 授权 |
| 账号自动停调阈值 UI、Antigravity refresh-token 导入选项 | 采用，包括关闭弹窗/提交边界修正 | 前后端可写能力一致；保留本地 credits 编辑锁定保护 |
| Tavily Bearer 鉴权、管理页搜索测试错误原因 | 采用 | 保留本地 Hikari/custom endpoint；不同时把 token 放 body 和 header，不泄露鉴权信息 |
| alpha search 的 API-key 400 failover | 采用最终分类修正版本 | 参数错误、policy 等请求级错误不能误换号；不按能力不符惩罚账号 |
| 用量页异步请求绑定、图片费用 Excel 数字列 | 采用 | 保留 Token/s、Ingress Peer、$/min 与 TPM 同行、默认隐藏列等本地展示 |
| Codex 配置模板删除废弃字段 | 采用删除，网络权限单独处理 | 不把原来失效的 network_access 字符串悄悄变成真正启用网络的布尔配置 |
| x/image 0.41.0 → 0.45.0 | 采用并回归 | 重跑依赖检查，不据此声称其他既有漏洞全部修复 |
| release tag / VERSION 一致性校验、Compose 环境透传 | 按 fork CI 和部署配置适配 | 保留 pN 版本比较及本地法务文档构建；一键升级/回滚仍不处理 |
| 赞助商 / 推广更新 | 不恢复 | README 三语和生产前端继续去广告；正常 provider 功能不误删 |

本 release 没有新增生产数据库 migration；前端 package.json / pnpm-lock.yaml 没有变化。后续实施如果产生额外迁移或跨主版本依赖升级，必须单独说明，不能假借解决冲突顺带引入。

## 4. 关键逻辑适配

### 4.1 出字前 reset 重试：可恢复连接，但不提供幂等保证

上游 `cbde784ed` 在普通 `Forward()` 路径的请求发送/流读取失败处，识别 reset、EOF、broken pipe 等故障，在没有客户端语义输出且请求体可重建时同号重发一次。这不是所有 HTTP passthrough、原生 WS 路径都已统一实现的机制。

静态确认的边界：

- 上游注释本身说明服务器可能已收下请求并计费。因此“客户端没收到任何输出”不能证明重发没有重复消费或副作用。
- 目前计数变量属于一次 `Forward()`，不是整个下游请求；经过外层换号后可能再次进入该窗口。
- syscall / EOF 的提前返回与后面的代理、拨号文本排除项需要交叉测试，不能只测简单错误字符串。
- 现有 plugin `RequestSent` 保护不能只在一个分支生效；SSE 失败回路也需要同样检查。

实施方案：

1. 新增明确的前输出 reset 同号重试配置，**默认关闭**。不复用已有“故障冷却/换号”开关暗中开启额外生成。
2. 开启后整个下游请求最多额外重试一次，和已有最大尝试次数共同约束；仅可重建的原始请求，未输出真实文本、工具、usage 或终态。
3. 排除客户端取消、超时、DNS/拨号/代理认证、政策/参数错误、已知 plugin 发送成功等情况。紧接重试前仍执行额度/credits 准入。
4. 释放旧 response body 与资源；保留实际 Retry-After、有效 WS 锚点、同轮 PricingAt；不能删除密文/压缩历史来让重试“成功”。
5. 日志区分“未重试 / 重试后成功 / 重试失败”，只记录必要结构，不记录正文、密文、鉴权或审查详情。不能宣称一定创建了新 TCP 连接或不会重复计费。

### 4.2 thinking budget：区分默认预算与显式上限

上游 `ensureMaxTokensAboveThinkingBudget()` 不仅处理缺省值，也把显式较小上限抬到 `budget + 1000`；其测试明确将显式 8192/10000/10240 提高到 11240。

计划只对**调用方没有提供上限**的情况补足合理默认值。提供上限时保留该值，调整由 reasoning effort 派生的 thinking budget；无法满足目标 provider 的合法最小预算时给出明确参数错误，不偷偷提高可计费输出上限。保留本地 GPT none/minimal → low 和既有模型参数分发，不借此统一注入 prompt。

### 4.3 WS HTTP bridge：限制保留历史，不截断语义

采用 `c5b12503b` 及 `9e63d8b98`、`293428484` 的完整修正：

- 单连接保留历史 64 MiB、进程 512 MiB，每项额外计入 64 字节估算；拷贝需要保留的 item，避免小切片长期挂住大帧。
- 共享的 failover / 会话历史正文去重计入预算；回合结束时的 resize 失败也必须丢弃缓存并标记不可用于增量重放。
- 当前自包含完整请求可继续；下个依赖已丢历史的增量请求应关闭并提示客户端重连、发送完整 input，不能只删 previous_response_id 或摘要继续生成。
- 覆盖成功、取消、裸 error、输出失败、队列 steer、换号、连接关闭，验证所有预留只释放一次。

**512 MiB 只限制该 bridge 保留的重放历史**，不包含所有 ctx_pool 连接、当前请求、解码副本、响应缓冲、审计副本或 Go runtime；不是整个服务 RSS 上限。遵守现有请求体限制，不采用“能收大包就默认把所有路径上限抬到 128 MiB”的推论。

### 4.4 模型目录：保留细粒度隔离和本地 TTL

上游新增 ETag registry 以 groupID + upstream ETag 映射，最多 4096 项、10 分钟。当前 fork 已有更细的最终目录 revision 隔离，不能用它替换本地实现。

- 保留 API Key、group、group 更新时间、客户端版本、platform 维度，以及本地最多 512 项、受目录 freshness 约束的 revision 缓存。
- 只向客户端发最终合并目录的 ETag，不泄露单一账号目录的 revision。未知映射删除提示，而不是透传其他账号的 ETag。
- 采用弱 ETag 和等价的 If-None-Match 处理，避免 Caddy/nginx 压缩改变强 ETag 后出现反复刷新；长 WS 会话按当前隔离维度取可用 revision，不能永远使用握手时的过期提示。
- 保留 OAuth fresh/stale 可配置时间，默认 60 秒直接返回、60～300 秒旧值后台刷新、超过 300 秒同步刷新；保留单份正文及既有容量边界，不重新制造 512 KiB 有效上限。
- 新 hidden-auto 开关和两项 TTL 一并经过 DTO、校验、保存、复制分组和前端回显测试。只保留上游真实提供的隐藏条目，不自行制造可调用模型或放宽 allowlist。
- 保留 Pro/Spark 并集、manual image override 的适用范围、显式 audio 能力证据及 Guardian 的父子线程/分组绑定。

### 4.5 审查详情脱敏：明确牺牲的客户端交互

上游三个修正覆盖 HTTP/SSE、HTTP→WS、ctx_pool、passthrough，删除 `error.misalignment` / `response.error.misalignment`，包括依赖 SSE event 行判断类型的帧。

不能把整个字段都称为无意义调试信息：稳定 0.173 和最新 main 中，`MisalignmentErrorDetails` 明确包含用户可见说明、steer.message、review_target；TUI 用这些字段提供 Review findings 和需显式确认的继续动作。字段缺失不会改变政策错误分类，但会让该继续入口消失。

**本计划建议共享账号场景采用隐私优先的脱敏基线**：移除详情、保留 error code/type/message/param 与合法 Retry-After，仍然终止本轮，绝不替用户确认、伪造 steer/review_target、换号规避拒绝。对全部转发出口使用同一规则，避免一路脱敏另一路又复制回来。

这是相对本地“保留有限公开详情”行为的有意变化，不是完全保持原客户端交互。若以后要恢复该交互，需要先解决详情属于哪个下游用户/线程的可验证归属，仅有字段白名单或同一 OAuth 账号不足以证明隔离安全。

同时不把上游代码注释当成已动态复现跨用户泄漏：本轮仅确认其风险模型及删除字段的客户端影响。实施需补非流式/compact 合成错误、裸 error、event-only SSE、转义键及处理失败路径的测试，确保不能在脱敏失败时又直接回传原详情。

客户端依据：`codex-rs/protocol/src/protocol.rs` 的 `MisalignmentErrorDetails`、`codex-rs/tui/src/chatwidget/misalignment_policy.rs`；本地原有白名单在 `backend/internal/service/openai_response_policy.go`。

### 4.6 内容审计和调度缓存：不能只看吞吐提升

内容审计有排除账号时，要先选账号才能决定是否审计。采用这一功能，但验证：

- 排除仅豁免该审计服务，不豁免认证、Key/分组范围、额度、credits 或其他风控。
- 非排除账号发生 failover 时同一输入可复用已有结果；新 WS 回合和 accepted steer 必须绑定自己的输入，不能继承上一轮的放行结果。
- 共享 clean-result cache / singleflight 只复用引擎判定，不合并不同用户的审计记录、计费或账号状态副作用；配置改变后不能继续命中过时规则。
- 审计拒绝时必须释放并发槽、临时预占等资源。代码中已有 releaseFunc，不能把 release 文案“计数不回滚”误解为允许持有并发槽。
- 新 Stop 还需进入应用 cleanup。tag 中提供了 Stop，但现有构造/退出接线未看到调用；只增加方法及单测不足以保证生产退出生效。
- 延迟审计可能保留完整输入副本，纳入大请求内存验证；不保存密文/敏感正文到新日志。

调度器优化减少 SET，但会先读 full/meta，两份比较仍有网络/编码成本。按批次控制编码和读取，而非一次持有所有账号的新旧正文；保留 read failure 的安全回退及缺失缓存补写，测试 revision 变化、多实例更新和热点运行态。credits 开关/状态/快照、BlockedAt、影子账号及 Grok tier 必须完整进入摘要。

### 4.7 其他不能机械接收的改写

- 原生 ExternalMessage：本地已经支持合法字符串 name、namespace=agent、无 call_id、可带 id 与空 output。保持原样；不能把 id 提升为 call_id，也不把 terminal/browser_tabs/automation 全部包装成 user 文本。
- Antigravity：上游为缓存稳定性把中途 system 包成 `<system-reminder>` user 文本，这会改变角色优先级。保留本地通用指令策略；只有有明确来源证据的 harness 通知才进入专用兼容分支。
- 生成客户端配置：移除 `disable_response_storage`、旧 `network_access` 字符串和 WSL 旧标记；不自动添加 `sandbox_workspace_write.network_access=true`。有意开网络应由客户端/用户配置决定，而不是网关升级顺带授予。
- Tavily：官方入口采用 Bearer；本地 Hikari facade 保留自己的 URL/校验规则。自定义兼容入口若需 legacy body-key，必须是明确的兼容配置，不能用真实搜索请求自动重试试探不同鉴权形态。

## 5. 客户端更新与适配边界

### 5.1 稳定 0.173：本轮默认基线

稳定 0.172 → 0.173 共 88 个提交。与代理最相关的是 WS I/O：发送大帧时继续读上游数据、背压下响应 Ping/Pong、发送失败后尝试取得已经到达的服务器回复。计划用这些行为补互操作回归，而不是把 Rust 客户端的泵代码复制进 Go 网关。

- 分片上传、服务器提前拒绝、读写阻塞、客户端取消及连接关闭不能互相死锁。
- 有可读的政策/参数/体积错误时，不能改成无原因 reconnect 或重复生成；真实输出后禁止重放。
- MCP 共享连接默认值、PreToolUse hook on_failure、MCP OAuth 发现、app-server 排队等主要是客户端内部变化，不因此增加代理权限、自动审批或新的 OAuth 授权端点。
- 默认身份更新到 **codex-tui/0.173.0**，同步 version 字段及 UI 生效版本显示；保留管理员覆盖。device 默认开启、session/full 默认关闭，不折叠 thread/session/turn。

### 5.2 最新 main / alpha：前向兼容，不提前启用功能

以下提交已逐个核对祖先关系：都不在 rust-v0.173.0 中，已在 alpha.27 中。

| 客户端变化 | 本轮拟做 | 不做的事情 |
|---|---|---|
| `f20d485ea2` installation-ID 请求头 | 本地已具备头/body 指纹实现；补 HTTP、WS 与身份模式一致性测试 | 不把真实设备 ID 无条件透传给所有第三方 provider，不强制开启 session 身份合并 |
| `55ea9a4620` 请求 ID 归一化 | 核对安全头白名单、日志关联和逐 WS 回合归属 | 不把一个连接级 request ID 当成所有回合 ID，不透传 cookies/鉴权头全集 |
| `3a6ecd7366` typed error subreason | 保留明确的 code/param/subreason 与状态，补限长及错误归类测试 | 不因 model_not_in_accessible_catalog 等参数/权限错误无限换号 |
| `b1387dd6cc` compaction 保留活跃输入上下文顺序 | 保持 item ID、顺序及已有摘要/密文；增加压缩前后样本回归 | 不按文本去重、转成 user 文本或静默删历史 |
| `50372d4b24` client_turn_id 排队/恢复归因 | 它主要是 app-server 层字段；保留合法元数据，不制造新的 Responses 顶层字段 | 不用 steer 覆盖当前回合身份，不用它替代服务端 response_id |
| `83545f3514` permission_messages 空字符串语义 | 目录保留空字符串和 false；与缺省/null 区分 | 不用“补默认文案”重新启用客户端有意隐藏的描述 |
| `badc482b81` 自定义 provider usage_url | 仅记录后续接口设计条件，本轮不自动新增端点 | 不把自己的管理接口或上游 OAuth credits API 直接填进去 |

另外，code_mode_all_tools_schema、tool_messages 命名和 environment alias 等动态目录/上下文字段，保持原始合法值，不因为代理未知就删掉，也不据此给所有 6.2 模型开启 alpha 能力。

### 5.3 模型目录没有必要重抄

本轮核对 `codex-rs/models-manager/models.json`：稳定 0.172 → 0.173、上次客户端 main → 本次 main 均无内容变化。

- 不新增臆测的 GPT-6.2 型号、价格、上下文长度、音频或图片能力。
- 保留已核验 6.2 Sol/Astra 和 6.1 系列支持、none/minimal → low、原有提示词分发，不统一追加 prompt。
- 官方日志中的 GPT-5.6 Sol/Terra picker 退役和后续会话迁移，不能直接解释成所有 API/OAuth/兼容 provider 的 ID 同时失效。因此不在代理层全局删除或改写旧模型 ID；以账号实际目录与权限为准。[官方更新日志](https://learn.chatgpt.com/docs/changelog)

### 5.4 usage_url 暂不纳入本轮实现

最新客户端可显式配置只读消费查询，使用 provider 自己的凭据，响应须是特定的月度金额结构，不是任意 `/usage` JSON。若以后接入，需要先定义：Key 范围还是整个用户、月界时区、actual cost 还是自定义计费金额、无上限与零上限的区别、Decimal 金额精度和权限隔离。

本轮不将首页 $/min 误作月度额度，也不以暴露 OAuth 余额代替下游账单；不额外轮询 credits，不涉及自动充值。相关新增 API 和 UI 是独立功能，不因拉了客户端就自动实施。

## 6. release 之后的上游 main：已检查，暂不整批合入

main 比 v0.2.27 多 55 个提交、140 个文件（+10,250/-746），重点分组如下。它们不是 v0.2.27 已发布功能：

| 后续更新 | 本轮判断 |
|---|---|
| previous_response_id 缺失/不完整续接 fail-loud | 高优先级核对对象，但涉及 `622ad4902` → `5746b50e8` → `e7bf4232c` 连续修正和一次 API-key 豁免反转，不能只摘第一笔。先保留 fork 已有连接绑定、HTTP 完整重放及 provider 边界；如验证发现实际缺口，另列完整补丁与行为报告，不默认引入整组。 |
| WS 宣告最大消息长度、动态 HTTP bridge 阈值 `989a49185` | 有价值，但改变大包走 WS/HTTP 的选择及内存暴露；目前不把默认 15 MiB 阈值自动扩大到上游宣告上限。 |
| heartbeat / ExternalMessage namespace、禁止 id → call_id | fork 已有原生上下文保护；可复用测试和明确等价部分，不能恢复 textification 或重复修复层。 |
| 大请求零拷贝、审计 base64 图像提取 | 等后续稳定版/独立评审；不得以“优化”截断审计文本或丢图片头。 |
| 本地目录 fallback / wildcard 可服务性 | 与 fork 自有目录、allowlist、Spark 并集高度重叠，暂不再增加第二套 fallback。 |
| 池模式 model-not-found/网络错误冷却 | 后面已有显式 temp-unsched 和代理凭据分类修正，不能摘中间状态。 |
| Chat→Anthropic 自动 cache_control、Vertex Messages 完整接入 | 有新计费/协议面，不当作 v0.2.27 的小修复带入。 |
| Antigravity quota/token scope、WS 排队、simple-mode 隔离、代理搜索、索引和观测 | 记录为下一轮更新；本轮不展开新的调度/数据库性能改造。 |

## 7. 本地功能保留清单

- Docker 法务文档构建、自己的 CI、版本 pN 比较、插件兼容校验；不处理一键升级/回滚，不恢复赞助商/隐藏推广。
- system/developer/instructions 与模型提示词策略；typed/opaque ID、工具声明权限、HTTP full replay、有效 WS 同连接续接。
- ctx_pool 与 passthrough 的 compaction、加密摘要、裸 error 终止、stream_options、steer 多输入审计、PricingAt/tier/effort 与 cyber 兜底归因。
- credits 显式授权、历史正余额的受控试调度、被动更新、握手后再检查、BlockedAt 单调保护和普通账号编辑锁内合并；不自动充值、不以正余额自动抹掉耗尽锁定。
- device 默认启用、session/full 默认关闭；安装身份与 thread/turn 等客户端规范身份分开。
- 分组模型目录 TTL、自定义模型、Pro/Spark 并集、单份 OAuth 正文、最终目录 ETag 隔离。
- 入口域名/Peer 记录、多个 IP/CIDR 信任配置且入口校验默认关闭、旧客户端 IP 解析行为；不恢复 turn-state 长度记录。
- Usage Token/s 一位小数、默认隐藏列、首页 $/min 与 TPM 同行且同频率更新。
- 已明确取消的 Key 并发性能专项不重新列入；不扩大成全量 Redis/数据库压测。

相同功能优先复用上游公共实现；涉及上述语义差异的只保留必要适配，不维护两套同时生效的 ETag、历史规范化或缓存层。

## 8. 已预演的冲突

只读 `git merge-tree --write-tree HEAD v0.2.27` 报告 **27 个文本冲突文件**；未修改工作区或创建 merge 状态。这不是只解决 27 个文件就完成：自动合并的重试、thinking 和配置模板同样需要语义审查。

| 冲突组 | 文件 | 处理方向 |
|---|---|---|
| 文档/去广告 | README.md、README_CN.md、README_JA.md | 保留去广告，吸收有用配置说明 |
| 目录后端 | domain/codex_models_manifest_config.go、handler/dto/group_mapper_codex_manifest_test.go、handler/openai_codex_models_handler.go、service/group_codex_models_manifest.go | 本地 TTL/最终 ETag + 上游 hidden-auto 开关 |
| HTTP/原生上下文 | handler/openai_gateway_handler.go、openai_page_context.go 及其 test | 保留原生 ExternalMessage、鉴权/审计顺序和本地计费归因 |
| WS / 错误 / bridge | service/openai_ws_forwarder_ingress.go、openai_ws_forwarder_v2.go、openai_ws_http_bridge.go 及其 test、openai_gateway_response_handling.go、openai_responses_created_at_test.go、openai_gateway_grok_test.go | 历史预算、公共错误出口，叠加本地 compaction/credits/continuation 边界 |
| 搜索 | pkg/websearch/tavily.go 及其 test、service/openai_alpha_search.go | 官方 Bearer + 本地 Hikari/custom URL + 精确错误分类 |
| 前端 | CodexManifestAccountsField.vue、GroupsView.vue、两个 GroupsView 测试、types/index.ts、en/zh admin/overview.ts | 新开关与本地 TTL/复制/UI 布局并存 |

表中 backend 路径省略共同前缀 `backend/internal/`；前端省略 `frontend/src/`。

## 9. 性能、资源与验证计划

### 9.1 需要实测的成本

- 重试：启用时最坏新增一次上游生成的延迟及费用；默认关闭不能写成“免费提高成功率”。
- bridge：历史有硬预算但存在活跃 body / 序列化瞬时峰值，验证实际分配及释放，不把预算数值当成 RSS。
- 调度缓存：少 SET，多 full/meta 读取比较；用相同/少量变化/全量变化/读取失败四类样本比较命令数、字节量和内存，不假设全场景都更快。
- 内容审计：命中 clean cache 可减少模型请求；排除账号路径的延迟审计可能额外复制输入。共享结果不等于共享用户副作用。
- 目录：保留已有 TTL 和有界映射，不增加每请求的 credits/catalog 主动轮询。

### 9.2 分层验证

1. 先做定向单测：重试幂等边界、显式 token 上限、错误脱敏与 policy 终态、Retry-After、WS 历史超额/释放、相同输入跨回合审计隔离。
2. 真实形态矩阵：HTTP transform / passthrough / HTTP→WS / ctx_pool / WS passthrough，覆盖 Responses 标准与 Lite、原生 trigger、additional_tools、显式 choice、旧搜索历史、密文摘要、Guardian、ExternalMessage、steer 和有效/失效续接。
3. mock 上游验证出站 body/headers 和下游实际帧，不只测 helper；上传途中提前返回错误、关闭/取消/背压、无输出/已输出分界分别测试。
4. 目录：60/300 默认及自定义值、并发刷新、弱 ETag/304、跨 Key/group/version/platform 隔离、长 WS metadata、隐藏模式与 allowlist、空字符串/false 能力值。
5. credits、计费快照、普通账号编辑与耗尽锁定并发、审计排除/换号/后继输入、调度缓存摘要完整性与 revision 的定向 race / 集成测试。
6. 后端 unit、必要 PostgreSQL/Redis integration；前端 typecheck/lint/测试/生产构建；release VERSION、去广告源代码和产物、embed 与发布形态检查。
7. 依赖扫描区分实际调用/符号与 package/module 提示；保留此前遗留漏洞说明，不擅自进行本轮无关的跨主版本依赖升级。

重任务串行安排：Go 先采用 `GOMAXPROCS=2`、`-p=2`、受控 `-parallel`；前端先单 worker，不与 Docker 构建叠加。根据实时内存/磁盘再调整，不启动多个全量构建；不因之前一次授权而自行再次清理缓存或容器数据。默认使用 mock/隔离测试资源，不调用付费真实模型、不充值、不部署。

## 10. 执行顺序及交付边界

1. 用户批准后，从已 push 的 main 创建专用分支，固定合入 v0.2.27；不直接 merge upstream/main。
2. 按目录/原生上下文/WS/搜索/前端分组解决冲突，同时审查无冲突但改变语义的文件。
3. 实施本计划明确的安全适配、默认 0.173.0 身份更新；模型目录不做无来源扩充，usage_url 等独立功能不实施。
4. 按资源预算完成验证，记录实际通过、跳过、未验证与静态推断；不得把“mock 接受请求”写成真实 OpenAI 已接受。
5. 在专用分支提交代码和更改报告，报告列出**原行为 → 新行为、默认值、费用/内存影响、客户端交互损失及有意不采用的上游行为**。
6. 新一轮完成后先留在该分支；合回 main / push 由用户后续指令决定，不把本轮“推送现有内容”扩张为下一轮自动发布授权。

## 11. 可追溯索引

- 当前已发布 fork：[bb05d0bc6](https://github.com/syx0310/sub2api/commit/bb05d0bc6ff92104ecad12e708afe79539ff08a9)。
- 上游完整区间：[v0.2.26...v0.2.27](https://github.com/Wei-Shaw/sub2api/compare/v0.2.26...v0.2.27)。
- reset 重试：[cbde784ed](https://github.com/Wei-Shaw/sub2api/commit/cbde784ed)。
- thinking budget：[e40a84eda](https://github.com/Wei-Shaw/sub2api/commit/e40a84eda)。
- bridge 历史：[c5b12503b](https://github.com/Wei-Shaw/sub2api/commit/c5b12503b)，配套 `9e63d8b98`、`293428484`。
- ETag：[56e27df2d](https://github.com/Wei-Shaw/sub2api/commit/56e27df2d)，配套 `385e07ca8`；隐藏自动模式 `79f84cb2a`。
- 审查详情：[a622eca4f](https://github.com/Wei-Shaw/sub2api/commit/a622eca4f)，配套 `d6f167622`、`1a55e8297`。
- 审计：[bf88f07f4](https://github.com/Wei-Shaw/sub2api/commit/bf88f07f4)，配套 `24b70236d`、`854b16dfe`；调度缓存 `c15bfc71c`。
- 客户端审查交互：[0.173 TUI 实现](https://github.com/openai/codex/blob/rust-v0.173.0/codex-rs/tui/src/chatwidget/misalignment_policy.rs)。
- 客户端固定参考：[main 本轮提交](https://github.com/openai/codex/commit/9a02cfab4a2dfc574174b9b4ceff7aa2e6943575)，不随链接显示的默认分支移动而改变。

本文件是本地分析产物，尚未提交或推送；应用代码仍保持已推送的 0.2.26。
