# v0.2.26 / Codex 客户端更新合并、适配方案

核查日期：2026-11-30，Asia/Shanghai。本文件是下一轮计划，不代表已合入 v0.2.26。

## 1. 已完成操作及版本基线

- 原分支 `merge/upstream-v0.2.25-codex172` 已全部提交、工作区干净，因此没有创建空提交。已将其 fast-forward 合入 main，并执行 `git push origin main:main`，只操作自己的 `syx0310/sub2api`，未建 PR、未推送上游。
- 本地 main、origin/main 及 GitHub `refs/heads/main` 已核对为 `b1fb39bf38cea883033585ce6a817097a20338e9`，应用版本 0.2.25。
- 本轮重新运行去广告源文件检查，4 项通过；合回 main 未改变上一轮已验证的代码树，没有重跑完整构建，也没有把旧测试结果当作 v0.2.26 的通过证明。
- 已 fetch sub2api 上游；已在 `/home/siyixuan/codes/codex` 执行 `pull --ff-only origin main`，从 `f64f003d98` 更新到 `ba431841b4b4993ccf63dcaecb8e3eea5492cd2c`，新增 214 个提交，客户端工作区干净。

| 对象 | 固定版本 / 提交 | 说明 |
|---|---|---|
| 上游最新稳定版 | v0.2.26 / `9494105c7e350937a61bd78b3f913a5a10867f58` | 11 月 28 日 16:23:08 北京时间发布 |
| 上游 main | `f53641e53c8da5efd959595c1eac696bdc0a3a57` | 比 tag 多 1 个 VERSION-only 提交；tag 内仍是 0.2.25 |
| Codex 最新稳定版 | rust-v0.172.0 / `3d86e43b075adeba2193ec5c22ac92f55afd82e6` | 仍是上一轮版本，本轮不抬默认 UA |
| Codex 最新预发布 | rust-v0.174.0-alpha.9 / `8ff9ca844c06750a426000e81dcf21d7355263f2` | 11 月 28 日 00:56:00 北京时间发布；不作为默认身份 |
| 本轮拉取的客户端 main | `ba431841b4b4993ccf63dcaecb8e3eea5492cd2c` | 比稳定版多 463 个提交，不等同于稳定 release |

发布依据：[sub2api v0.2.26](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.26)、[Codex 0.172.0](https://github.com/openai/codex/releases/tag/rust-v0.172.0)、[Codex alpha.9](https://github.com/openai/codex/releases/tag/rust-v0.174.0-alpha.9)、[官方更新日志](https://learn.chatgpt.com/docs/changelog)。适配结论主要来自本地实际源码和测试差异，而非仅据 release 摘要。

`v0.2.25..v0.2.26` 共 152 个提交、78 个非 merge 提交，201 文件，+10,030 / -1,110 行。扣除本 fork 已合入的 0.2.25 VERSION 修正，尚未进入 main 的目标提交是 **151 个，其中非 merge 77 个**。只读 `git merge-tree` 预演发现 **16 个冲突文件**，没有改动 index/工作树或开始真实 merge。

批准后建议新建 `merge/upstream-v0.2.26-codex172-compat`，固定合入上述 tag，再纳入 `f53641e53` 的 VERSION 修正。实现完成先留该分支，不自动再次合 main、push、发镜像或部署。

16 个冲突文件的具体处理：

| 文件（相对仓库） | 处理方向 |
|---|---|
| `backend/internal/handler/openai_page_context.go` | terminal_info 接入公共原生规则，保留 legacy page 窄适配，不照搬文本化。 |
| `backend/internal/pkg/apicompat/chatcompletions_responses_bridge.go` | 合工具分槽/assistant 顺序/incomplete，同时保留本地 ID、cache、stream_options 与工具历史语义。 |
| `backend/internal/pkg/openai/codex_gpt62_astra.json`、`codex_gpt62_sol.json` | 保留本地已与稳定客户端完全比对的目录。 |
| `backend/internal/pkg/openai/constants.go`、`instructions_test.go` | 保留精确模型识别和默认 prompt 分发；功能校验 helper 按本地规则适配，不扩大注入。 |
| `backend/internal/service/gateway_forward_as_chat_completions.go` | 合 Claude 用量观测/工具名恢复，保留本地流式 usage opt-in 和计费。 |
| `backend/internal/service/openai_compact_stream_bridge.go` | 给本地安全结构化失败出口补 model，不退回容量码重写。 |
| `backend/internal/service/openai_gateway_responses_chat_fallback.go` | 兼容性 failover 提前到转换/发送之前，与本地 GPT-6 参数规则合并。 |
| `backend/internal/service/openai_messages_effort_policy_test.go`、`openai_oauth_model_support_test.go` | 按真实客户端及本地已选策略重定预期，不靠删测试解决。 |
| `backend/internal/service/openai_upstream_transport_error.go` | 分类短冷却与本地状态 generation/DB 失败保护同时保留。 |
| `backend/internal/service/openai_ws_v2_passthrough_ttft_mode_test.go` | 采用确定性同步夹具，保留本地首输出/预热/终态语义断言。 |
| `backend/resources/model-pricing/model_prices_and_context_window.json` | 仅增合 K3.1 两项，保留本地其余定价/窗口。 |
| `frontend/src/components/admin/usage/UsageTable.vue` | 增用户名/响应模型/tooltip，保留本地 Token/s、Ingress 和列偏好。 |
| `frontend/src/views/admin/__tests__/AccountsView.sparkShadow.spec.ts` | 合新 UI 预期，保留 Pro/Spark 与安全主页链接回归。 |

自动无冲突不等于语义无冲突；模型能力、helper 入口、调度/计费字段与前端列设置仍按后述矩阵核对。

## 2. 优先处理：确认正确后采用的上游主体

### 2.1 转换器的工具调用、终态和用量

| 更新 | 合并决策与语义边界 |
|---|---|
| Chat 无 index 的并行 tool_calls | 采用分槽修复，不能都落到 index=0。增加 A/B/A 交错 ID、显式 index 与无 index 混用、空 ID 参数分片、稀疏 index 测试；不能仅用“最后一项”误归因较早调用的分片。对无法消歧的数据明确报协议错误，不拼成另一条工具调用。 |
| 工具调用后紧跟 assistant commentary | 采用修正连续 assistant 顺序的目的，限制在 Chat 转换路径；不能跨 tool/user 边界合并。上游 `appendAssistantMessage` 的两段 content 拼接会走文本提取，实施时补多模态/拒绝/非文本块保护，不把非文本 content 静默丢失。原生 Responses 不合并客户端历史项。 |
| Responses arguments 为 JSON 对象 | 采用兼容解码，保留原始 JSON 数字精度和对象内容，不再次解释字符串内层 JSON。上游宽松 fallback 也会接受数组/数字/布尔，须用明确协议矩阵限定；非法形态不能成为绕过请求判重或工具校验的入口。 |
| 流式工具名被拆在多个 delta | 采用按流/工具块保存有限 carry 的恢复逻辑，覆盖并行工具、取消、EOF、错误、正常终态，不能重复发 arguments 或泄露内部重命名。保留本地 namespace/custom/tool_search 的映射与 ID 关系。 |
| Chat length 截断 | **改为 `response.incomplete` + `incomplete_details.reason=max_output_tokens`**，不再事件名 completed、正文却 incomplete。Codex 稳定 0.172 与 main 都明确识别此终态，并按原因处理；截断并非完整成功，不能丢弃已观测 usage 或自动重放已输出内容。 |
| Anthropic message_start output_tokens | 采用保留已上报非零累计输出量，后续 message_delta 累计值覆盖而非相加。流在 delta 前断开时会有可结算输出，属于实际计费行为变化，须验证去重与冻结价格。 |
| Anthropic thinking_tokens | 向 Chat/Responses 的 reasoning_tokens 映射；它是 output_tokens 子集，不能额外再收费。保留本地缓存读写计价分类。 |
| Claude 经 Chat/Responses 的额度观测 | 采用成功响应头更新 session window，不新增主动轮询。不能把 Claude 用量观测套到 Codex credits 策略。 |
| Gemini 空 usage metadata | 保留前一有效快照，不能用空对象清零；同时验证真实零值与缺字段的差别。 |

客户端证据：`codex-rs/codex-api/src/sse/responses.rs:474`，稳定 tag 与 main 都处理 `response.incomplete`；`content_filter`、`interrupted` 和 `max_output_tokens` 不是同一种结束原因。保持这一差异，不把错误或截断转成成功。

### 2.2 能力不匹配时换账号，而不是错误转换或处罚账号

采用上游 `95efb93c7` 的“首输出前返回 request-compatibility failover”主体，和本地 `prepareGPT6ChatUpstreamBody()` 合并为一致判断：

1. 先执行认证、模型映射与本地 reasoning 规则，再判定真正的模型和有效工具集合，包含 namespace、custom 和 input.additional_tools。
2. 对已确认需要 Responses 的官方 GPT 模型，若当前账号只走 Chat，可在未发上游、未输出内容时尝试下一个 Responses-capable 账号；不将账号标记为坏号/限流，不重试同一不兼容账号。
3. 保留本地 `none/minimal → low`、6.2 采样参数和缓存参数规则。上游把部分 Sol/Terra 的 none/minimal 直接视为错误，与本 fork 已批准的策略不同，不能照搬其测试预期。
4. 不仅覆盖 Sol/Terra；6.2 Astra/Sol 也纳入正确边界。官方文档明确这两者的工具调用需要 Responses，但兼容厂商不能仅因模型名相同就被一概限制。沿用本地官方账号/实际协议识别，不恢复上游更宽的名字匹配。
5. 非法参数、显式工具选择冲突等确定性请求错误不换号。候选耗尽时返回清晰兼容性错误，不静默丢工具、转文本或改用别的模型。

依据：[GPT-6.2 官方迁移指南](https://developers.openai.com/api/docs/guides/latest-model#migration-quickstart)。这里只采用端点/参数约束，不把给应用开发者的提示词迁移建议当成代理统一改写历史的授权；OAuth 仍单独遵守客户端实际行为。

### 2.3 转发恢复与粘性会话

- 采用请求级 keepalive 字节累计：同一 HTTP 请求多次尝试的注释心跳不算语义输出。只发过注释可以有限 failover；一旦输出真实文本、工具或历史项就不得重放。适配 compact 心跳已提交 HTTP 200 的错误出口。
- compact 合成 `response.failed` 补齐客户端请求模型，结合 composite 映射取对外模型，不泄露内部映射。合到本地 `writeOpenAICompactSSEFailureDetails`，保留 type/code/param、公开 misalignment、真实 Retry-After；**不恢复 overloaded/slow_down → server_error**。
- OpenAI 路径的 DNS 不存在、拒绝连接、无路由等可恢复连通性故障改为 **30 秒冷却**；代理认证拒绝仍 **10 分钟**。保留本地较新状态才能清理内存阻塞、DB 写失败仍有本地保护、generation/CAS 等机制。
- 不声称所有 provider 都改为 30 秒：上游 Anthropic/Bedrock/Gemini 路径仍是 10 分钟，按各路径保留，除非实施中发现共用分类产生误行为。
- 采用 Redis CAS 粘性写回，防止较早开始、较晚结束的转发覆盖别的请求刚建立的新绑定；同账号刷新 TTL、缺失重建及本次 failover 的可替换集合分别测试。保持本地 group/key/thread 隔离，不扩大 WS 锚点跨连接使用范围。

## 3. 模型目录与提示词：不能整文件采用

### 3.1 提示词策略继续保留本地

上游 `c5622ce6c` 新增 5.6、6 Sol/Luna 的服务器 base prompt，并扩大模型分发。当前 fork 特意保留原来的默认提示词路由，已有回归明确 6.1 模型不自动套目录模板。用户之前要求“不统一加 prompt”，本次继续遵守：

- 不采用服务器统一新增/替换 base prompt 或扩大 `CodexBaseInstructionsForModel` 分发的行为。
- 保留 system/developer/instructions 本地策略及原生请求的现有处理；不为了缓存或兼容偷偷挪动角色、追加 persona/工具权限。
- 目录里的模型模板与服务器主动注入是两回事。6.1 目录模板可按可核验的稳定客户端来源逐字段同步；不能因为模板同步顺带替换 context_window、权限或默认档位。
- 不为“合进了一个提交”保留永不使用的新 prompt 文件；等价且需要的部分才采用上游实现。

### 3.2 6.2 保留已核验目录，不回退能力

重新比对结果：本地 6.2 Sol/Astra JSON 与稳定 0.172 的对应 descriptor 完全一致，客户端 models.json 在稳定 tag、上次 main、本次 main 之间没有变化。因此不需要新增模型或重抄目录。

上游 v0.2.26 目录与本地仍有这些差异：

| 模型 | 整文件覆盖会触及的差异字段 |
|---|---|
| 6.2 Sol | input_modalities、base_instructions、available_access_programs、multi_agent_tools_in_code_mode、描述、multi_agent 的 root/subagent 模板 |
| 6.2 Astra | base_instructions、available_access_programs、multi_agent_tools_in_code_mode、描述、browser/computer confirmation policies |
| 6.1 Sol/Terra | 本次上游 delta 是 instructions_template；上游整体 descriptor 仍与稳定客户端在描述、priority，以及 Sol 的窗口/变量等字段不同 |

这些差异不都是本次上游新增行为，很多是两边历史基线不同。不能将“上游这次只改提示词”的说明误解为“整份 JSON 都更权威”。保留 6.2 本地完整对象、真实目录优先、明确 []/null/false 不被自动兜底覆盖、Pro/Spark 并集及安全能力交集、EU ultrafast 限制、模型价格和缓存计费。

### 3.3 可配置图片能力与 Command Code

- 采用账号 extra 的 `image_input_models`，它是管理员主动声明自托管/兼容厂商能力的入口，**上游当前通过管理 API 的 extra 配置，并非完整的新 UI 表单**。
- 上游把显式声明放在同步目录之前，并有“覆盖 text-only 快照”的测试。建议保留这种能力修正仅用于管理员明确配置的自托管/兼容账号；没有显式声明时，本地实时否定优先策略完全不变。
- 官方 OAuth/官方 API 权限、Spark 文本限制和实际协议可承载的媒体类型仍是硬边界，不允许借这一字段虚构官方 entitlement，也不借图片声明推导 audio。
- 使用最终映射模型匹配，校验配置类型/长度；多个可路由账号仍需全部满足才能安全展示。验证分页调度摘要、账号更新/缓存失效、别名与混合账号池，不只测完整 Account。
- 采用 Command Code 加入目录候选和图片能力补齐；其基于官方端点/模型的窄兜底不能覆盖实时明确否定，不能混用 Codex OAuth 的缓存或凭据边界。

## 4. 最新客户端适配：稳定与预发布分开

下列关键提交已核验包含于 `rust-v0.174.0-alpha.9`，并存在于本轮 main；不是 0.172 稳定版新发布的内容。默认身份继续 `codex-tui/0.172.0 ...`，不伪装 alpha，不提高最低兼容版本。

### 4.1 原生附加上下文、世界状态与终端信息

`ff2ee6212c` 将 additional context 纳入 world state；`ba4e278273` 把单值预算由 1,000 提高到 **10,000 tokens**。客户端会给变更条目分配真实 item ID，保留未变条目的 ID，压缩后恢复仍活跃条目。

本地缺口：公共 helper 当前只有 browser/goal/untrusted/IDE/plan 的名字列表，遗漏 terminal_info；上游修复在 handler 中将其改为 user 文本，与本 fork 的原生 HTTP/WS 一致性目标冲突。

计划：

1. 在公共原生上下文识别中补 terminal_info，并覆盖客户端测试中的 automation_info 等实际形态。稳定 0.172 本身也允许由来源键派生名称，不将固定名字表误当作完整协议枚举。
2. 对通用来源名按严格形态识别：agent 命名空间、无 call_id、有效名称、字符串 output、既有请求大小/判重限制；它只是外部上下文数据，不是授权证明，不触发工具执行、不升格为 system/developer。带真实 call_id 的工具输出继续配对校验，其他 namespace/普通孤立结果不豁免。旧的空 call_id 兼容只留在原有已知窄分支。
3. HTTP transform、HTTP passthrough、HTTP→WS、ctx_pool 与 WS passthrough 共用规则，保留 type/name/namespace/output、真实 item ID、顺序和字节语义；不统一文本化、不伪造 call_id、不由代理再次截成 1,000 tokens。
4. 不替客户端实现 world-state diff、重排、去重或压缩恢复；尤其不能因为内容相同就删除有不同 item ID 的客户端项。
5. 既有 legacy page snapshot 的窄适配独立保留，不扩大为所有 agent 输出改写。

源码：`core/src/context/world_state/additional_context.rs`、`core/tests/suite/additional_context.rs`；稳定版旧实现位于 `context-fragments/src/additional_context.rs`。这部分存在既有覆盖缺口，不全是上游新版本引入。

### 4.2 Guardian 加密子代理回信

客户端 `d3ca5182df` 新增 reviewer 请求的投影：`guardian/subagent_reply`，无 call_id，output 数组混合 input_text 与 encrypted_content，并把 amsg_ ID 对应成 fco_ ID。原始 reviewer 历史仍留 native ID，只有请求副本转换。

当前本地只豁免 agent 字符串上下文、MCP 全密文 hook；这一新形态不匹配，静态上可能被误当为缺 call_id 的普通工具结果。计划增加单独窄识别与保护：

- 精确 namespace/name、无 call_id、允许的有序 part 类型及非空密文校验；不把任意 guardian 输出或一般工具结果一概放行。
- 保留文本/密文边界、ID、顺序，不解密、不把密文拼成普通文本；纳入 invalid_encrypted_content 的不可破坏历史保护，无法恢复则交还客户端。
- 沿用请求总量预算；MCP SessionStart 的 40,000-byte 规则仍仅限该协议，不误套到 Guardian 回信，也不擅自提高全局 body 限制。
- 私有 connector metadata 授权仍独立；namespace/name 和文本中的角色标签都不能当成身份认证。只因识别此形态不开放隐藏元数据透传。
- 原生 Responses 路径透传；不能承载该上下文的 Chat 等降级路径应明确拒绝/在安全阶段选择兼容账号，不丢密文继续生成。

依据：`guardian-context/src/subagent_reply.rs:31` 与 `core/src/client.rs`。不替客户端自动开启 Guardian、不生成 reviewer 指令、不改子代理权限或计费 tier。

### 4.3 HTTPS 网关模型目录自动发现

`07963a34f2`：自定义 provider 的 query-free HTTPS base_url、没有显式 model_catalog_url 时，自动访问 `/models?client_version=...`；沿用该 provider 认证，同源约束、不为发现目录启动交互登录，并拒绝重定向。隐式发现默认 **5 秒超时、1 MiB 正文限制**。

- 本 fork 已按 client_version 路由 Codex manifest，主体可复用，不另建目录接口、不改普通 `/models` 的标准 OpenAI 列表契约。
- 增加标准 `/v1/models`、`/openai/v1/models`、直接 Codex 路由的集成测试：已认证、未认证、分组平台/白名单、模型别名、Pro/Spark、配置目录、上游目录、304 与最终正文 ETag。
- 请求失败不等于权威空目录；客户端对隐式发现失败可回退本地模型，但真实登录/refresh 失败仍应传播。网关不能伪造 200 空目录掩盖鉴权问题，也不能返回 SPA HTML。
- 验证小于/等于/大于 1 MiB、60/300 秒及自定义 TTL、冷缓存/刷新失败。当前源目录缓存修复可承载 512 KiB 以上，但最终聚合目录仍可能超过客户端隐式发现限制；优先使用同源显式 model_catalog_url 的既有方式，不静默删模型或提示词字段，不让服务端主动跟随客户端配置 URL。
- 继续使用上一轮最终可见目录 ETag 提示、512 项有界 revision 缓存、WS 握手无目录 I/O；不会因为新客户端自动发现而新增高频上游拉取。

源码：`model-provider/src/models_endpoint.rs`、`models-manager/src/manager.rs`、`app-server/tests/suite/v2/model_list.rs`。客户端是否接受目录是能力发现，不替代本 fork 的实际推理准入。

### 4.4 可以复用现有逻辑，只补回归的变化

- `9a3c131eb4`：目录字符串内存去重是客户端内部存储改变，JSON 仍是字符串；不要求网关换 schema 或重写 descriptor。
- `ff146c344d`：Code Mode 的 structuredContent 是 app-server/工具层的新结果契约；实际 Responses function_call_output 仍由客户端转成带 call_id 的文本 payload。不要把它误认为代理必须接受任意对象 output 的依据，覆盖转义/多模态历史即可。
- `cba3c40cf7`：部分场景推迟到 OutputItemDone 才解析；保持完整 done/终态和 ID，不凭缺少 delta 判断无输出，不因事件精简协商补回已省略内容。保留最终 output 密文、总 usage 与已有背压/write-error drain。
- `57b493a648` 和 request body 日志脱敏更新是客户端隐私/构造修正，不改变既有私有 connector 的授权边界。
- Daybreak 在自动续接中保持选择、root turn 归因、当前线程 provider 的额度显示、子代理退出不跑 SessionEnd 等：保持逐轮 metadata/tier/权限隔离，不继承错误的握手首轮状态，不在代理添加新默认值。
- TUI 布局、sandbox、MCP 会话恢复、远程 Noise relay、Statsig/approval 工作流不移植到模型转发器。区分客户端 app-server reconnect 与模型 Responses WS reconnect，不能套同一结论。

## 5. 其他上游更新：采用范围及行为变化

| 功能 | 处理 |
|---|---|
| Gemini AI Studio thought_signature | 在目标确为 AI Studio 的 Chat 转换出站点采用缺失签名兼容；已有签名保留，不提取/伪造 Unity/LiteLLM call ID 后缀。实施时再核对该端点的官方文档/测试，不扩到 OAuth OpenAI 或所有兼容厂商。 |
| Anthropic URL 图片 | 转换和内容审核均保留 URL 类型；沿用 URL/SSRF、超时、大小限制，不为转换额外下载不可信图片，不把 URL 当 base64。 |
| Antigravity QUOTA_EXHAUSTED | 明确耗尽后直接按 reset 冷却并换号，不在同号指数退避；保留裸 429 单请求最多冷却一个账号。全池耗尽会返回 503/502，不能沿用原 429 透传规则假设。与 Codex credits 授权无关，不开启自动充值。 |
| Antigravity 其他修复 | 最后一次重试的新 reset 生效、并行工具结果连续、无版本号身份前缀识别、分组 MCP XML 开关生效、fractional quota 及档位变更刷新。新增 omit_include_thoughts 配置默认 false，用户不开启就保留原行为。 |
| 旧 Gemini CLI | js-genai < 1.32 的 SSE 注释兼容按客户端版本限定，不全局关闭心跳。 |
| 智谱过载 429 | 采用秒级短冷却，区分平台临时过载与账号额度/权限问题。 |
| Kimi K3.1 | 采用路由、低/高/max 目录和 reasoning 适配，显式 disabled 保留；Codex none 占位的清理与本地 GPT none→low 分属不同模型规则，不能串用。仅增合 k3.1-pro / k3.1-pro-highspeed 两个价格项，保留本地 GPT/缓存价格。裸 k3.1-pro 不再按 0 计费，需在实施报告明确。 |
| DeepSeek | 仅 Anthropic 桥接的默认 effort 改 high，不覆盖调用方显式值，不外推到其他 provider。 |
| raw Chat reasoning_content | OpenAI API Key 账号可用 extra.openai_chat_reasoning_content 显式开启；其他账号默认不变，OAuth/Responses/passthrough 不借此泄露或合成 reasoning。 |
| OpenCode | UA 更新为上游 1.19.6 并支持环境覆盖；修复会话提示 JSON 转义。不会修改 Codex UA。 |
| 用户可见响应模型 | 采用渠道 features_config.expose_response_model，默认关闭。只展示请求模型与最终模型，缺实际返回值时会回退到映射后的模型；不是保证上游真实返回了该 ID，不影响计费模型、不泄露完整映射链。 |
| Usage 用户名列 | 采用管理页可切换列与导出；保留本地 Token/s（一位小数）、First/Total 排列、Ingress/Peer、列偏好，不恢复 turn-state 长度。 |
| 账号错误次数 | 采用今日/趋势的上游错误统计；来自每个请求的最终/最后账号，不代表每一次 failover 尝试，监控关闭时为未知而非 0，不额外收费。 |
| 图片安全拒绝留证 | 采用窄错误分类、风控总开关与 group/model 范围，脱敏后留 prompt 摘要；不写黑名单、不计自动封禁、不发邮件。`moderation` 参数错误与一般 400 不应误判，不为留证增加正文/密文日志。 |
| 代理/UI/认证 | 采用出口 IP/检查时间、代理选择账号数与刷新竞态修复、tooltip 视口/滚动定位、MCP 主题、配额标签、第三方首次登录验证码修复。保留本地表单及广告删除成果。 |

## 6. 性能与维护成本

- 采用上游请求模型扫描的零复制临时视图、返回小字符串独立 clone，以及 compact trigger 无改写时复用原字节；但不绕过上轮重复字段检查，也不把借用字节保留进异步任务/缓存。
- compact 重排保留所有非 trigger 历史项、schema、ID、密文、锚点；重复字段由入口拒绝，内部 helper fallback 的兼容不能变成另一个可绕过入口。新旧实现做等价测试、alloc/保活测试。
- 异步内容审核队列由启动即分配最大 100,000 槽，改为首次需要时创建、初始最多 64 槽并按需扩容至配置阈值（默认阈值 32,768）。可降低闲时预分配，但扩容有队列迁移、锁和瞬时双缓冲成本；覆盖入队/出队/满队/取消/stop/配置变化 race，不宣称峰值恒定。
- 账号错误统计增加按账号集合和时间窗口聚合的 SQL。常规列表走批量，图表受日期范围约束；检查 ops_error_logs 现有索引与测试数据的 EXPLAIN，避免逐行查询。与首页 $/min/TPM/RPM 更新频率无关，不提高其刷新频率。
- 响应模型展示批量读取渠道缓存；缓存未命中/过期可能触发已有 loadCache 刷新，不能把注释“只读缓存”理解成永不访问数据库。没有每条 usage 额外查询。
- Redis sticky CAS 每次写回一条原子脚本，替换非条件覆盖，不增加高频轮询。新增上下文校验保持线性有界扫描，不做额外 token 化或密文解码。
- 本次上游差异没有新增数据库迁移、前后端依赖锁变更或广告/README/partners 改动。功能相同时采用上游主体和测试，本地仅保留必要策略差异，不并行维护两套等价 helper。

## 7. 保留清单与明确排除

继续保留：

- Docker 法务文档构建、自有 CI、system/developer/instructions 策略、精确模型识别、none→low、本地价格与缓存时长计费。
- credits 显式授权、历史正余额允许试调度、握手后复检、被动观测、耗尽锁定与编辑防覆盖；不自动充值、不新增高频余额拉取。
- ctx_pool / passthrough 一致性、typed/opaque ID、HTTP 完整重放、有效 WS 锚点边界、原生 compact schema/搜索历史兼容、不可删除加密摘要/受保护上下文。
- device 默认开，session/full 默认关；子代理 thread、每轮 tier/effort、PricingAt 冻结、steer 审计和 bare error 释放。
- catalog 60/300 秒可配 TTL、大目录单正文缓存、真实能力与显式否定、Pro/Spark、EU 边界、最终 ETag 与 exclude header 协商隔离。
- ingress 多 IP/CIDR、默认不校验入口来源的已选策略、客户端 IP 原逻辑和 Peer 文案；Usage Token/s、首页 $/min 与 TPM 同行同频、pN 比较、插件兼容。
- 所有已删赞助/推广内容继续删除，源码和生产产物都扫描；不误删正常 provider 功能和实例自定义支付/公告/返利。

不做：一键升级/回滚、安装源迁移、推镜像/部署、zstd 请求体协商、重新设计并发聚合或取消过的并发专项压测、未经确认的跨主版本依赖迁移。

特别核对：本次历史含 `8ea6cd527` 的 updater checksum 变更及 `9494105c7` 的 revert，最终 release 的 updater/install 路径相对 v0.2.25 无净变更，不需要再补回这个被撤的功能。

## 8. 实施顺序与验收

1. 从已推送 main 创建专用分支，合固定 v0.2.26 + VERSION-only 修正，先解决 16 个冲突，不整文件选 ours/theirs。
2. 先处理请求转换/兼容性 failover/终态与计费，合 compact model 修复、keepalive、transport cooldown、sticky CAS；保留本地错误和 credits 边界。
3. 处理目录/提示词冲突：6.2 保留本地已验证对象，服务器 prompt 策略不扩；加入受约束的图片声明与 Command Code 能力。
4. 完成 terminal/additional context、Guardian reply、HTTPS 自动目录发现适配，以及 stable/main/alpha 的逐项回归；默认 UA 仍为 0.172.0。
5. 合入管理界面、风控留证、其他 provider 修复和内存优化；验证本地列、偏好、权限与无广告。
6. 分批运行后端 unit、repository PostgreSQL/Redis integration、WS/队列/生命周期定向 race；前端 typecheck/lint/全套组件测试/build；embed、漏洞及广告扫描。不调用真实付费模型或生产数据库。
7. 报告逐项列“采用/改造/保留/排除”、行为变化、测试数量、性能实测与未动态验证的边界，提交后先留分支。

重点回归矩阵：

- HTTP/SSE、HTTP→WS、ctx_pool、WS passthrough；标准/Lite；首轮/续接/预热/compact/steer/断流；父子线程不同 tier 与身份。
- agent terminal/automation/自定义来源、空字符串、null/错误类型、真实 call_id 普通工具；世界状态真实 item ID、重复内容不同 ID、压缩后恢复。
- Guardian 文本＋密文组合、不同 part 顺序/恶意额外字段/超量、metadata 未授权；不解密、不降级丢历史、不跨账号恢复。
- 原生和兼容的工具 ID/index/arguments/name 分片，多模态 assistant 合并边界，length 截断、唯一终态、已输出不 replay、usage 仅结算一次。
- Codex none/minimal 映射与非法 effort、官方/第三方同名模型、全池 Chat-only/混合协议、有效工具来源、账号健康不受错误请求影响。
- 目录实时否定/显式管理员覆盖/未知能力、Pro/Spark、1 MiB 隐式发现边界、超时/鉴权/重定向、304 和最终 ETag、HTTP/WS 协商头跨连接不污染。
- 代理短暂不可达/认证拒绝/客户端取消/DB 写失败、旧快照不能提前撤销本地阻塞、长转发 sticky CAS；credits 锁定与重新授权不回退。
- 风控记录不拉黑/不计封禁、提示词脱敏；日志权限、普通用户响应模型开关和分页查询预算。

资源约束：本轮静态检查时根分区约 5.5 GiB 可用、内存约 4 GiB available。实施仍 Go GOMAXPROCS=2、-p 1/-parallel 2、前端单 worker，重型编译/扫描错峰。Go 内存参数是软预算，上一轮源码漏洞扫描曾超出预算，实施时监控实际 RSS/Swap，必要时使用可解释的保留符号二进制扫描，不把因资源中断当通过。Docker 缓存、镜像、数据卷不在本轮清理授权中。

已有前端依赖审计/额外 unit-tag lint 的遗留问题详见上一轮报告，本轮未做新的漏洞全量扫描；实施需重新检查，但不能声称一次 release 合并消除了这些问题。

## 9. 本轮边界

已完成旧成果合 main/push、上游 fetch、客户端 pull、源码/测试静态核对、merge-tree 预演与去广告检查。本文件仅写入本地 docs；没有开始 v0.2.26 合并，没有改程序代码、UA、数据库、部署或客户端配置。

本地审计目录：`/tmp/sub2api-v030-plan.JlS3G5`（创建时的临时名称，不代表目标版本为 0.2.30）。使用 openai-docs 技能核对官方更新来源，并沿客户端提交与测试判断真实协议；正文中稳定版、预发布和 main 已分别标明。
