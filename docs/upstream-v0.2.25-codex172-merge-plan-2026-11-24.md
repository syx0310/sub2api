# v0.2.25 / Codex 0.172.0 合并与客户端适配计划

核查日期：2026-11-24，时区 Asia/Shanghai。本文件是计划，不代表已实施新版本合并。

## 1. 已完成操作与版本基线

- 已将 `merge/upstream-v0.2.23-codex171-noads` fast-forward 合入本地 `main`，推送到自己的 `https://github.com/syx0310/sub2api.git`。
- 本地 main、origin/main 及 GitHub 实际 main 均核对为 `5da36c4ef666ca201bd33aa27c4cbbe7ec24c2c5`。原分支已全部提交，无需制造空提交，未开 PR，未向上游推送。
- 本轮代码树与上一轮已验证成果相同。重新运行去广告源文件检查，4 项通过。首次检查与切换分支重叠，出现文件瞬时不存在；切换结束后完整重跑通过，不是代码缺失。本轮没有重跑上一轮完整测试，不能用上一轮结果证明 v0.2.25 已通过。
- 已 fetch sub2api 上游；已在 `/home/siyixuan/codes/codex` 执行 `pull --ff-only origin main`，由 `10ca17496f5c934b9cf4baacda95c4a785f95630` 更新至 `f64f003d985ae59e82b4c63b37fe8c494d203ce9`，新增 199 个提交，客户端工作区干净。另已 fetch 稳定 tag `rust-v0.172.0`。

| 对象 | 固定版本/提交 | 发布或差异 |
|---|---|---|
| fork 当前基线 | main `5da36c4ef`，应用版本 0.2.23 | 已合回并 push |
| 中间 release | v0.2.24 `5c2982a81b46e2142d0143d2f83c1ce9c4da1d24` | 11 月 20 日 17:19:50 北京时间 |
| 最新稳定 release | v0.2.25 `348997267d756eab5729bb6b78a275a15d18796a` | 11 月 24 日 11:21:08 北京时间 |
| 上游 main | `0f6671457132425d1b84f3d80536b53e02942424` | 相比 tag 仅修正 VERSION 至 0.2.25；tag 内仍是 0.2.24 |
| Codex 最新稳定版 | rust-v0.172.0 `3d86e43b075adeba2193ec5c22ac92f55afd82e6` | 11 月 24 日 08:03:55 北京时间 |
| Codex 最新拉取 main | `f64f003d985ae59e82b4c63b37fe8c494d203ce9` | 比 0.172.0 稳定 tag 多 249 个提交，不等于稳定版内容 |

发布依据：[v0.2.24](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.24)、[v0.2.25](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.25)、[Codex 0.172.0](https://github.com/openai/codex/releases/tag/rust-v0.172.0)、[官方客户端更新日志](https://learn.chatgpt.com/docs/changelog)。以下合并决策还依据本地实际提交 diff，不只依赖 release 文案。

`v0.2.23..v0.2.25` 共 125 个提交、77 个非 merge 提交，266 个文件，+15,338 / -928 行。其中 `2af3f1e15` 已在 fork 内，实际尚未进入 main 的目标提交为 124 个、非 merge 76 个。只读 `git merge-tree` 预演有 **33 个冲突文件**；未执行实际 merge、未切到新实现分支。

建议批准后从当前 main 新建 `merge/upstream-v0.2.25-codex172`，合入固定 v0.2.25 及仅修改 VERSION 的 `0f6671457`。一键升级/回滚、更新源和安装脚本继续排除。

## 2. 第一优先级：请求一致性与安全修复

### 2.1 重复字段导致准入/改写/计费不一致

采用上游 `requestmodel.ConflictingField` 及 HTTP/WS 接入主体。这是 v0.2.24 的实质安全修复：gjson 首值、encoding/json 末值和结构体大小写匹配的差异，会使网关看到的 model/service_tier/effort 与最终转发值不一致。已有模型白名单枚举不是完整替代。[上游安全公告](https://github.com/Wei-Shaw/sub2api/security/advisories/GHSA-p3r4-jcm3-2hph)

实施边界：

- HTTP 在路由改写、调度和计费前检查；原模型白名单的拒绝顺序和协议错误格式保留。涵盖 Responses、Messages、Chat、Gemini、embeddings、图片/音频 multipart、alpha/search、System One 及复合入口。
- WS 首帧、后续 response.create、session.update 和 passthrough 控制帧都检查，不仅检查 model；与 ctx_pool 的现有逐轮准入和并发槽释放结合。
- 协议字段同名重复，即使值相同也拒绝，因为后续补丁可能只改一个。保留上游修订后的自由键空间例外：JSON Schema 的 properties/$defs、函数 arguments 等使用精确键名比较，合法的 `id` 与 `ID` 不应误报；完全同名仍拒绝。
- 覆盖转义键名、Unicode 折叠、BOM、伪装 Content-Type、JSON/multipart 双重解释、RFC 2231 扩展 name。合法数组/多图字段不误拒。
- 不解析字符串正文或 `client_metadata["x-codex-turn-metadata"]` 的内嵌 JSON 来推导模型/权限；保留客户端数据与网关控制字段的边界。
- 本地仍有内部直接调用和完整历史回放测试，须检查新入口保护与内部 helper 的前置条件。不能只让路由测试通过、而内部重放继续读出另一套值。

行为变化：此前容忍的歧义请求会收到 400 或 WS policy close；正常序列化的 Codex 请求不包含重复成员。不是去重后继续发，也不是默认关掉安全检查。

### 2.2 WebSocket 依赖

采用上游 gorilla/websocket `v1.5.3 -> v1.5.4-0.20240701034025-d67f41855da4`，对应 GO-2026-6278 的修复版本；这是 masking key 随机源问题，不是所有 WebSocket 实现都受同一漏洞影响。实施时校验模块、govulncheck 结果及实际使用链路，不为此更换 coder/websocket 或重写 WS 架构。[Go 漏洞数据库](https://pkg.go.dev/vuln/GO-2026-6278)

### 2.3 OAuth 轮换成功后必须可靠保存

采用上游 OpenAI 刷新成功的 CAS 持久化主体：

- access/refresh token 已轮换成功后，不能因可选补全超时或原请求取消而丢弃新 token，再拿旧 token 重试。
- 使用有界的取消隔离保存阶段，预留刷新锁租约、持久化、快照同步、token cache 清理和释放锁预算。上游保存阶段默认 10 秒，不能变成无期限后台任务。
- CAS 对照旧凭据和代理；冲突后读取最新持久化行。管理员重新授权/其他刷新已替换 token 时不得覆盖；仅改名称、代理或非 token 设置时，安全重放本次凭据差量。
- 母账号刷新与影子账号凭据来源保持本地规则，不写影子账号的独立刷新凭据，不恢复已禁用账号。
- repository 的普通编辑正好也被 v0.2.25 的分组同步改动命中：必须保留 credits BlockedAt 锁内合并、显式授权/重新授权及运行态字段防覆盖；调度摘要仍保留 credits 准入所需字段。

## 3. 转发、错误和性能更新

### 3.1 错误处理：采用结构化修复，纠正过时的容量码前提

采用：OpenAI passthrough 遵循管理员错误规则、保留 invalid_encrypted_content/context-window 错误的 type/code/param、消息脱敏及 Unicode/非法 UTF-8 的安全替换。只保留允许的公开字段，不透出任意嵌套对象、令牌、上游域名或响应头。

需要改造，不能直接照搬：上游 `eabf37852` 的 compact 分支把 `server_is_overloaded` / `slow_down` 一律改为 `server_error`，理由是“Codex 总会把原码当致命错误”。**这已不符合 0.172.0 及当前 main 的实际实现。**

- `codex-api/src/sse/responses_error.rs`：overloaded / policy_capacity 读取结构化 Retry-After；slow_down 进入 rate-limit 类，并可以读取延迟。
- `protocol/src/error.rs:481`、`:538`：overloaded / policy_capacity 属于 ServerDirected，有有效服务端重试提示才自动重试；slow_down 经 RateLimitExceeded 使用有界退避。没有提示时结束不等于客户端不认识该错误。
- 本 fork 目前 `openai_gateway_passthrough.go:1325` 的旧注释和通用重写也需要一起收敛，不能只修 compact 一个出口。

建议本次明确采用的行为：

1. compact 在心跳提交 HTTP 200 后仍发正确的 response.failed，保留结构化 code/type/param 和允许的 Retry-After；未提交时保持正确 HTTP 错误信封。
2. 对客户端已识别的容量/限流码保留原码与真实重试提示，移除本次涉及出口中无条件伪装为 server_error 的做法；不编造 Retry-After。统一覆盖 HTTP/SSE、HTTP→WS、ctx_pool、passthrough 及 compact 合成出口。
3. 网关首输出前的有限 failover、408 超时切换可以采用；已输出语义内容后不重放；策略拒绝和确定性历史错误不借换号重试。
4. 继续保留上一轮 policy 精确码优先级、bare error 终止与资源释放、cyber 归因、param/misalignment 安全元数据及冻结 PricingAt。spend-limit 等客户端识别的终态码要保留范围，不被规则默认信封掩盖；不凭这些字符串触发自动充值或额外授权。

这是可感知的逻辑变化：上游仅返回 overloaded、没有有效 Retry-After 时，新客户端可直接结束该次尝试，而不会被代理伪造为可退避重试。管理员明确配置的错误规则继续有效，但通用 fallback 不应暗中改变服务端重试意图。旧客户端的差异也列入回归，不新增全局“强制重试”开关。

### 3.2 账号状态误判

- 采用 alpha/search 工具级 403 不处罚整个 OAuth 账号；只有明确的账号/工作区停用才触发账号级处理。保留有限搜索 failover，不把工具权限等同于账户失效。
- 采用 Antigravity 单个请求的裸 429 最多冷却一个实际尝试过的账号，不能让一个请求停掉整个号池；额度查询使用账号转发端点，保留 Gemini SSE 注释帧。
- 采用 ChatGPT OAuth 排除外厂模型；Messages 先按渠道映射后的模型调度，验证 `claude-*` 公共别名映射到 GPT 后仍可用，而真正 Claude 目标不会进入 Codex OAuth。

### 3.3 大请求 CPU / 内存优化

采用上游单次根对象扫描、验证结果复用、namespace 定位删除、schema/image-intent/cache-TTL 快速预判，以及审计预览和切片优化。

- `Validated` 路径只能消费已经验证的同一份字节；请求改写后重新建立视图，不能为性能跳过必要语法/重复字段校验。
- 异步计费/审计持有的 model、cache key 等小字符串应独立存储，不通过 substring 或 input 字段地址保活多 MiB 正文；保留本地 RequestBodyRef 的预算/所有权机制。
- Messages 的已序列化 input 可以释放，但须逐个核对本地 retry/完整重放/审计仍需要的引用，不得为了释放内存提前删除真实请求历史。
- 调度缓存去掉展开 Groups/AccountGroups 关系对象，保留 GroupIDs、成员优先级、代理、credits 和本地配置。采用上游序列化主体及滚动升级兼容，不退回旧的 credits 字段裁剪缺口。

开销说明：新增安全判重本身需要 O(请求字节数) 扫描和按对象成员/深度计的临时存储；上游用小对象线性哈希表、大对象 map，避免重复完整解码。优化目的是减少其他重复扫描和长期内存保留，不声称校验没有成本。本轮未执行性能基准，具体耗时和峰值需在实施后用同一输入、同一工具链对比。

## 4. v0.2.24 其他更新与 v0.2.25 新功能

| 更新 | 合并处理及边界 |
|---|---|
| Exa 搜索 provider | 采用新增实现/UI；保留 fork 的 Tavily-Hikari、APIBaseURL、自定义 URL/SSRF 校验、代理与配额回滚。Exa 是可选业务 provider，不是广告，未配置不主动调用。 |
| WebSearch 来源输出 | Messages 转换按已声明的 hosted web_search 请求来源并返回结果块；兼容 malformed action.url；不把普通 web.run 当 hosted 工具，不因历史搜索增加新的可调用权限。 |
| Claude Code ToolSearch → Codex 原生 tool_search | 采用上游转换主体，仅在实际 Codex 能力声明支持时启用；deferred 工具放在 tool_search_output，保持缓存前缀。显式强制 ToolSearch/隐藏工具时保留原函数形态；不套用到原生 Codex Responses，更不插入提示词。 |
| 缓冲输出重建 | 终态 output 为空时，按 item ID/output_index/content_index 重建已观测完成项；保留 hosted/search/custom tool、拒绝及工具参数对象类型；不能因补输出伪造成功终态、重复 tool call 或重复扣费。 |
| Grok | 搜索按 xAI 成功次数计费、图片编辑支持 5 个输入并保留校验错误；流式重建排除服务端搜索回调，保留本地 Grok 工具协议边界。 |
| DeepSeek / Kimi / Gemini | 采用 stop 与动态工具定义保留、DeepSeek Anthropic 工具历史 thinking 补全、Gemini 最后工具结果轮次修正；均限制在对应 provider 转换路径。 |
| Claude 5.5 / TypeSafe | 复合路由改写后适配 thinking；System One 使用账号模型映射；账号测试按模型移除不支持的 temperature。 |
| Claude 压缩 5m TTL | 仅在既有强制 TTL 功能路径识别 Claude Code 压缩提示时采用 5m，不新增断点，不迁移到 Codex compact；明确这是特定 Claude 提示的启发式，不是通用压缩协议标志。 |
| Claude/Gemini 用量与窗口估算 | 采用快照刷新及 5h/7d 分离的窗口缓存，UI 明确是本地用量估算，不当作上游真实 credits 消费/余额；保留 Codex 被动观测优先。 |
| 运维模型平均 Token/s | 采用有效样本的 `总输出 token / 总请求耗时`；不改 Usage 单行 Token/s、首页 $/min/TPM 排版和刷新频率。 |
| 管理界面与用户 | 采用模型 ID 复制、手动频繁刷新 Token 风险提示、批量透传过滤显式 opt-in、后台新增用户默认平台限额和 Anthropic 长上下文目录元数据。 |
| API Key 请求头身份变量 | 采用 `{{user_id}}/{{api_key_id}}/{{group_id}}/{{request_id}}` 模板、预览及诊断 UI；仅管理员配置且账号开启时生效，OAuth 不发送内部用户身份。变量来自认证上下文，request_id 按上游规则过滤/限长，固定模板中的秘密不写入诊断。 |
| 身份变量的共享边界 | 后台探针/共享模型目录剥离用户作用域；WS 握手不使用逐请求 request_id；连接池按实际上报身份隔离，并叠加 fork 已有线程、凭据及新协商头隔离，避免跨用户复用错误身份。 |
| 上游分组名称/备注同步 | 采用一键同步及默认关闭的逐账号自动同步，随已有 billing probe 执行，不增加另一个高频轮询。`include=group` 支持多值、按 Key 权限仅返回绑定组的展示信息。自动模式会覆盖账号名称/备注，需用户显式开启。 |
| 同步数据校验/并发 | 保留 UTF-8、控制字符、名称长度校验；无效展示字段不阻断倍率与快照写入。普通编辑未提交 name/notes 时不回写旧值，显式清空与省略分开；必须与 credits 锁内保护合并。 |

此次上游差异没有新增数据库迁移文件；分组同步开关和快照使用 accounts.extra，复用现有 name/notes。仍需 repository 集成测试，不能因无 migration 就忽略写入竞争。

## 5. Codex 模型和客户端适配

### 5.1 稳定版 0.172.0 与模型目录

- 默认身份更新为 `codex-tui/0.172.0 (Ubuntu 24.4.0; x86_64) xterm-256color (codex-tui; 0.172.0)`，version header 与 UI 生效版本继续同源；不抬最低兼容版本，不覆盖管理员显式设置。
- 已逐字段比较：本地 `codex_gpt62_sol.json` / `codex_gpt62_astra.json` 与稳定版 models-manager/models.json 对应条目完全一致；models.json 在 0.171.0、0.172.0 和此次 main 之间没有变化。不新增虚构 6.2 变种、价格或提示词模板。
- 0.172.0 的 statusless policy/error、私有 connector 结果授权及 Daybreak 发现等，上一轮已对照当时 main 做了兼容：保留实现，用稳定 tag 回归确认，不重复实现或放宽私有授权。
- TUI、MCP 延迟启动、远程工作目录、Code Mode gRPC 等客户端内部功能不移植到网关。

### 5.2 音频能力：保留真实能力，不按名称猜测

上游 `accountCodexModelSupportsAudioInput` 在 metadata 为空时直接把 OAuth 6.2 Sol 当作支持 audio。实际稳定客户端和此次 main 的离线 Sol descriptor 都只声明 text/image，因此不采用这一无证据兜底。

采用其“按实际转发协议过滤音频能力”的主体，并保留 fork 的实时信息优先：

- 原生 Responses 且账号实时目录明确声明 audio 才展示该能力；API Key 与 OAuth 分别取证。
- 明确的 []/null/仅文本/false 不被离线默认值补成支持；没有证据时不猜。
- 多账号/模型别名/Pro-Spark 聚合按真正可路由账号的安全能力规则处理，Spark 文本限制不退化。Chat/Anthropic 转换路径不谎报原生音频支持。

### 5.3 IDE/计划上下文：本次需要补齐，而不是 HTTP 单边文本化

当前 fork `openai_codex_external_context.go:12` 只识别 agent 下 browser_info/goal_objective/untrusted_context/untrusted_content，遗漏 ide_context/proposed_plan；同时统一要求非空白文本，未覆盖客户端允许的空 untrusted_content 和纯空白计划分块。

客户端依据：`context-fragments/src/additional_context.rs:34`、`core/src/session/approved_plan.rs:89`。这些是没有 call_id 的原生外部上下文项，不是丢失配对的工具结果。

计划扩展公共识别规则，由 HTTP 验证、OAuth transform、namespace 清理、WS 回放/恢复共用，保留 type/name/namespace/output 及顺序。不把它们统一改成 `<external_...>` 用户消息，不伪造 call_id，不放行任意孤立函数结果；既有老 page snapshot 的窄兼容规则单独保留。

### 5.4 当前 main 的前向兼容：输出精简协商头

源码依据：`8ecb4c9d0f`、`ae6c0c8ac1`、`a4ee1058d9`、`98f8a3311b`，`core/src/client.rs:2955`。它们是 HTTP/WS 握手头，不是 stream_options 中的新字段：

```text
x-codex-exclude: tools,usage.attribution
x-codex-exclude-stream-fields: delta.sequence_number,reasoning.added.encrypted_content
```

当前 fork 的 HTTP 白名单和 WS buildOpenAIWSHeaders 均未放行。计划：

- 针对已核实的排除项补齐 HTTP、HTTP→WS、ctx_pool、passthrough 一致传递；遵守调用方显式子集，不给旧客户端默认注入新协商。
- 约束长度、控制字符及所支持的排除项，不能允许借 `usage`/最终 output 等任意排除项使计费或历史恢复失真；未知协商项给出明确处理，不泛化成“所有 x-codex-* 都可信”。
- 两个头纳入 WS 连接兼容键，预热与生成一致，不能让上一请求的省略规则遗留给下一调用方。
- 缺少 delta.sequence_number、reasoning.added 的密文、response 中回显的 tools、usage.attribution 均不代表事件坏掉；最终 output item 的密文和总 usage 仍保留。原始转发不擅自回填已协商省略字段，桥接合成必要终态继续满足其协议。
- 保留现有 stream_options 客户端语义，包括 Chat 的 include_usage opt-in，不把这些 header 与 stream_options 混为一谈。

### 5.5 当前 main 的前向兼容：WS 目录 ETag

`1985925638` 在 WS 握手读取 x-models-etag，预热时暂存、首次真实生成才发布一次，重用连接不重复发布旧值。当前 fork 已有分组过滤后正文 ETag，但默认响应头和下游 WS 握手没有相应机制。

计划先实现“有可信本地快照才发送”的低成本兼容：复用对应分组/可见模型范围/目录变体的最终正文 ETag；同一可见目录在 HTTP 和下游 WS 使用一致修订标识。没有已缓存且适用的快照就省略提示，不为接受 WS 同步拉取上游目录。

不能把某一个上游账号握手 ETag 当成聚合目录的 ETag。流内目录提示也检查这个边界，不能因换号把客户端变成不停刷新。保留 60/300 秒可配置缓存、singleflight、304 和大目录单正文存储；此处只发修订提示，不增加高频主动拉取。

### 5.6 当前 main 的前向兼容：压缩、加密 hook 与子代理

- `9ee4539162` / `ed02716c09`：原生新模型 compact 保留 final-output schema，只有已知旧模型省略。6.2 native compact 不能由代理统一删 text.format；format-only configuration_update 不能重置 effort，trigger/密文/锚点按既有边界处理。
- `5b10c107ba`：SessionStart hook 可发送无 call_id 的 function_call_output，带 MCP name/namespace 和 `output:[{"type":"encrypted_content","encrypted_content":"..."}]`。当前只识别 agent + 字符串 output 的规则覆盖不到。增加独立的严格原生形态识别、大小限制和全链路保护；不把密文转成文本、不补造调用、不记录正文、不随 invalid_encrypted_content 清理掉。私有 connector metadata 授权规则仍独立保留。实际账号是否接受由上游决定，不宣称密文可跨账号解密。
- `113e0c6d5e`：可选 per-subagent tier 不由代理开启；按每轮真实 service_tier 调度/冻结计费，子线程不得继承错误的父级或兄弟连接状态。分组显式强制策略仍优先，检查冲突提示和计费一致。
- `7085656b5e` / `bb5b9c6240` / `9f2b87495b` / `1c297f8997`：客户端复用认证 WS、写入失败后继续读取服务端错误、背压下处理 pong。网关保留单 reader、有限写超时、取消释放和读写背压边界；不可把 write error 后已到达的终态丢成 EOF，或无条件重新提交一遍请求。
- `4739e94260`：indexed 搜索由客户端/权限配置选择，网关不提升为 live；不由 `web_search_provider` 旧目录字段推断额外权限。`model_messages.collaboration_modes.initial` 新增字段按实时目录保留，不注入服务器自定义 instructions。

## 6. 等价实现去重与保留清单

可以减少维护量：采用上游请求判重、单遍扫描、OAuth CAS、缓冲输出重建、Exa、ToolSearch 及分组同步主体；本地仅保留差异和回归用例，不再并行实现一套等价机制。

不能误删：

- 本地逐轮 reasoning 提取已经处理 compaction 重置、缺失/null、format-only 继承和 none/minimal/ultra 映射；上游简单“最后非空 configuration_update”不足以替代。合并其新增用例和 bridge 逐轮参数传递，保留公共本地状态模型。
- 缓存键与提示词/历史裁剪/自动 previous_response_id 的解耦，完整 HTTP 重放、typed/opaque ID、原生/本地压缩和搜索历史边界。
- credits 显式授权、历史正余额允许尝试调度、握手后复检、被动更新/耗尽锁定及普通编辑防覆盖；不做自动充值或高频主动余额拉取。
- catalog TTL、大目录、账号/分组能力隔离、Pro/Spark 并集、EU tier 边界、冻结 PricingAt、OpenAI 30m/12h 与 Anthropic 5m/1h 计费分离。
- 默认 device 开启、session/full 关闭，子代理独立身份、WS steer 审计、bare error 清理、预热不生成、不重复归因。
- Tavily-Hikari 与 URL 校验、ingress/IP 多 CIDR 配置和 Peer 标签、客户端 IP 原行为、移除 turn-state 长度、Usage Token/s、首页 $/min/TPM 同行同刷新频率。
- pN 版本比较、插件兼容、默认 UA 可观测、依赖安全升级、自有 CI、Docker 法务构建。
- 上轮删除的推广组件、三种 README 赞助区和 assets/partners 保持删除。此次上游差异未改 README/赞助资产，仍在合并后和生产构建后扫描；功能性的 Exa 与实例自定义返利/支付/公告不当广告删除。

## 7. 实施顺序、开销与验收

1. 新建专用分支，合固定 tag 和 VERSION-only 提交。解决 33 处冲突时先处理 repository/刷新接口、请求生命周期和 WS 语义；不按整文件 ours/theirs 抹掉另一方功能。
2. 先完成重复字段与依赖安全修复，再做 OAuth CAS、凭据/credits/账号编辑并发合并。
3. 合请求扫描/内存与输出重建主体，核对计费、原始审计和重放保留的数据所有权。
4. 合新管理功能和转换 provider 修复，保留 Tavily-Hikari/credits UI 与新旧配置默认值。
5. 完成上述客户端适配，默认 UA 只跟稳定 0.172.0；main-only 测试单独标记。
6. 分批运行后端 unit/integration、相关 WS/race、前端 typecheck/lint/unit/build、embed 构建、依赖漏洞检查和去广告扫描。不得调用真实付费模型或生产数据库验证。
7. 继续 GOMAXPROCS=2、Go -p 1/-parallel 2、约 1.8 GiB Go 堆预算；前端单 worker，重型构建与测试错峰。分配次数测试单独校验，避免上一轮的进程级统计波动，不为通过测试放宽阈值。
8. 报告列出采用/拒绝/保留项、客户端 stable/main 证据、逻辑变化、测试数量、性能实测和限制。实施完成先留分支，不自动再合回 main/push/发镜像/部署。

重点验收：

- 歧义字段拒绝：HTTP/WS 首后帧、BOM、multipart、多图数组、大小写/转义、合法 schema 属性、正反例与最终计费一致。
- 刷新：成功后取消、补全超时、并发重新授权/改代理/改名称、CAS 失败、锁租约到期、母子账号和调度摘要，credits BlockedAt 不丢失。
- 错误：context-window/invalid_encrypted_content、overloaded/slow_down 有无 Retry-After、policy/spend-limit、compact 心跳后的终态、公开元数据/敏感字段；不额外重放和重复扣费。
- 客户端：标准/Lite、HTTP→WS/原生 ctx_pool/passthrough、IDE/计划/加密 hook、压缩 schema、两种 exclude header、握手 ETag 的预热/首轮/复用/重连、子代理 tier/身份。
- catalog：6.2 原始 descriptor、明确否定能力、音频真实证据、协议转换不能谎报、Pro/Spark、当前分组最终 ETag 与缓存隔离。
- 性能：使用同样的大请求对比 CPU/allocs/峰值和请求结束后的存活对象；分组数扩大时缓存 payload 的缩减；WS 不同协商/上报身份导致的分桶数与连接上限。不能为了新增分桶放宽全局上限。
- 新身份模板每次按有限 header 数解析，额外日志只保存脱敏后的变量信息；上游分组自动同步复用既有探针频率，默认关闭；Claude 窗口统计最多增加对应 5h/7d 的缓存查询，复用 1 分钟缓存。

没有重新设计 Key 并发聚合或追加用户此前取消的专项并发压测。没有新数据库迁移，并不意味着没有配置/错误/校验行为变化；这些变化均在上文明确列出。

## 8. 本轮未做

没有将 v0.2.24/v0.2.25 合入工作区，没有修改程序代码或默认 UA，没有执行新版本构建/部署；仅合回并推送已完成的 v0.2.23 成果，拉取更新、静态预演并新增此本地计划文档。审计输出目录为 `/tmp/sub2api-v025-plan.dbnv5e`。
