# v0.2.28 / Codex 0.174 合并、适配方案

实施记录：[2026-12-09 合并与适配报告](upstream-v0.2.28-codex174-merge-report-2026-12-09.md)。以下保留 2026-12-08 审批时的计划与基线快照。

核查日期：2026-12-08，Asia/Shanghai。状态：现有代码已合回 main 并推送；本文件只规划下一轮，不代表已合入 v0.2.28。

## 1. 本轮已完成与固定基线

- 原分支 `merge/upstream-v0.2.27-codex173` 的实现和报告已经全部提交，工作区干净，没有创建空提交。
- 已 fast-forward 合回 main，执行 `git push origin main:main`，并核对 GitHub 实际 main。本地 main、origin/main、GitHub 均为 `a31837464fce974866be228a9c6ec9b4af1b5a24`，应用版本 0.2.27。
- 只推送自己的 `syx0310/sub2api`，未创建 PR、推送上游、部署或构建 Docker。
- 已 fetch 上游；Codex 仓库 `/home/siyixuan/codes/codex` 已 `pull --ff-only origin main`，从 `9a02cfab4a2dfc574174b9b4ceff7aa2e6943575` 更新到 `39d657f50782ac62b8c65734fd575ce28d92e23e`，增加 194 个提交，客户端工作区干净。
- 按 openai-docs 技能核对官方 changelog 与 release，再使用客户端具体实现和测试确认协议行为。稳定 release、alpha 和 main 分别处理。

| 对象 | 版本 / 实际 commit | 本轮决定 |
|---|---|---|
| sub2api 最新稳定版 | **v0.2.28** / `aa5d53fe81509314f371d53e3b3aa6495ac88b00`；12 月 7 日 17:49:17 北京时间发布 | 下一轮固定合并目标；VERSION 已正确写 0.2.28 |
| sub2api 上游 main | 与 v0.2.28 同一 commit | 截至本次 fetch 没有额外 main 提交需要搭配摘取 |
| Codex 最新稳定版 | **rust-v0.174.0** / `2d42293d1d32079068f1e4ed8aa70fdbf146ec01`；12 月 4 日 10:05:06 北京时间发布 | 建议默认 UA / Version 更新至 0.174.0 |
| Codex 最新预发布 | rust-v0.176.0-alpha.40 / `21ad2fed7c76fd59d386b5ba3953743d3b3820c7` | 仅作前向兼容参考，不作为默认身份 |
| 本轮客户端 main | `39d657f50782ac62b8c65734fd575ce28d92e23e` | 比稳定 0.174 多 374 个提交；不能把其新功能称作稳定版已启用 |

上述 SHA 均为解引用后的 commit，不混用 annotated tag 对象。发布依据：[sub2api v0.2.28](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.28)、[Codex 0.174.0](https://github.com/openai/codex/releases/tag/rust-v0.174.0)、[官方更新日志](https://learn.chatgpt.com/docs/changelog)。

建议分支：`merge/upstream-v0.2.28-codex174`。批准后从自己的上述 main 创建；本轮没有创建该分支或修改应用代码。

## 2. 更新规模与审阅范围

v0.2.27 → v0.2.28 共 **239 个提交、166 个非 merge 提交**，461 个文件，新增 42,199 行、删除 2,431 行。此次跨平台池/Ollama 含多轮补救提交，不能只摘最初 feature 或按 release 的几条摘要判断覆盖范围。

本轮阅读了完整提交清单，并重点检查以下实际实现：跨平台候选与计费上下文、压缩出口、WS 续接/窗口边界/排队、模型目录 fallback、Gemini Responses 状态保存、错误重试/空响应、审计过滤、依赖与迁移；没有声称逐行审计全部 4 万余新增行，也没有调用真实模型验证。

只读 `git merge-tree --write-tree HEAD v0.2.28` 预演得到 **28 个文本冲突文件**。这没有改变工作区、index 或分支合并状态。自动合并成功的文件也需要语义审查，尤其是本地 credits、原生上下文和计费保护所在的调用链。

## 3. 上游功能及拟采用方式

| 更新组 | 实际变化及合并方式 |
|---|---|
| Composite 跨平台账号池 | 不再限于同协议族，按账号真实能力优先同协议转发，其余转换；采用最终完整修正链，重点验证平台/分组/渠道/凭据/计费隔离，见 4.1。已有组合分组的选号范围可能改变，不是纯 UI 功能。 |
| Ollama Cloud 独立平台 | 新增 `ollama_cloud`，Legacy 5h/7d 和 Credits 月度额度两种模式、默认目录、账号表单、调度、监控与用量；采用，并保留旧 OpenAI 兼容账号，不自动迁移生产账号平台。 |
| Ollama 定价与模型门禁 | 未配价模型保存期/请求期阻断，`:tag` 查价仅接受确定性命中，避免错落其他同名价卡；Legacy 默认保守，Credits 不伪造 5h/7d 窗口。不要与 OpenAI credits 授权开关混用。 |
| Codex 请求 zstd | OpenAI OAuth/Setup Token 每账号 opt-in，默认关闭；仅官方 Codex Responses HTTP 出站。采用功能，补本地资源预算和 credits 观测衔接，见 4.2。 |
| 通用请求 gzip | `gateway.upstream_gzip_request_hosts` 白名单，默认关闭；满足大小、可重放 JSON、未压缩/未签名和压缩收益条件才执行。采用，不自动探测供应商支持。 |
| WS 自适应 HTTP bridge 阈值 | 默认 0 表示跟随上游握手最大消息长度，无已知上游值时回退旧 15 MiB；显式值作为上限。采用，但不提高本地 64 MiB 读上限，并补有界 registry，见 4.3。 |
| WS 用户并发等待 | 原来立即 1013 的部分路径改为有界队列、最多 60 秒；采用，保持 Key/连接/账号槽计数，等待期间不预占计费，不重新开展已取消的 Key 并发性能专项。 |
| WS previous_response_id / window rollover | 采用失效续接明确失败和当前回合完整重放修正；不恢复按 window 变化直接删显式锚点。API-key bridge 仍有衔接缺口须修正，见 4.4。 |
| 临时容量拒绝与 pool mode 冷却 | 同号等待超 8 秒时及时换号、429 包装的容量错误一致处理；pool mode 对 model-not-found/传输故障避免误冷却，但保留显式停调与代理认证保护。保留本地客户端错误语义，见 4.5。 |
| SSE 处理与观测 | reader panic 恢复、已完成终态后不误报失败、JSON 被错误标成 SSE 时保留 usage/正确 Content-Type；出字后失败记 ops。采用，仍不能伪造成功或丢部分用量。 |
| 仅 reasoning 的 completed | 上游新增空结果识别；普通生成可采用，但不得把 prewarm/compaction/有效密文结果或已输出的回合当成可静默重放，见 4.5。 |
| 断流熔断与诊断缓存 | 熔断从 proxy 改为 account+proxy，避免一号拖累同出口其他账号；无账号诊断增加 5 秒、1024 项、本地 singleflight。采用，补动态池范围与配置变更验证。 |
| 大请求扫描/哈希优化 | 流式 canonical hash、零拷贝读取、去重扫描；采用等价实现，合并进本地已有 memory budget / JSON patches，保留所有权与重复字段校验，见 4.6。 |
| Codex 目录 fallback 与自动身份下载 | 没有上游目录时可生成本地目录；`format=codex` 下载不再钉死客户端版本。复用本地目录基础设施，不恢复第二套 ETag registry，见 4.7。 |
| Chat→Anthropic 自动缓存 | Claude API-key 转换路径默认顶层 ephemeral，显式对象可覆盖，null/false 可关闭；采用。不是改 prompt，不扩展到 OAuth/Bedrock/Vertex，不保证每次更省钱。 |
| Gemini Responses 与搜索 | 补 Responses 经 Gemini 原生接口转发、历史状态回放、grounding 事件/引用、web_search 参数转换；采用并补保存/隔离/容量边界，见 4.8。这是代理协议适配，不是 Gemini 上游突然实现 OpenAI Responses 原生端点。 |
| Gemini / Vertex 历史修复 | 工具结果顺序、错误、PDF、签名与结束原因对齐；只发送此 provider 可接受的思考签名，不跨 provider 复制私有签名，保留可表达的公开文本。 |
| GPT Image 2.6 | generations 接受 images/image、mask、markup，进入图片审计；edits 的 404/405 可回退 generations。采用明确端点不支持回退，不对超时/已输出/一般模型不存在盲目重发。 |
| 提示词审计内联图片优化 | 上游替换 base64 数据部分，保留 URI 头、普通文本和 SVG；采用完整后续修正及负例，明确只验文件 framing 的残余风险，见 4.9。 |
| Antigravity | 额度缓存绑定 access token、刷新边界区分过期与需重授权、遵守 429 Retry-After；采用，不新增高频主动 OpenAI credits 查询。 |
| GLM / MiniMax / Grok | GLM-5.4/5.3-Flash 的 low 不抬 high；MiniMax M4 补 token 定价与 max 记录；xAI context-window 拒绝保留 context_length_exceeded。采用，不回退本地 GPT none/minimal→low。 |
| Simple 分组隔离 | 新开关默认关闭；开启后分组 Key 只取本组、无分组 Key 只取未分组账号。采用，但不自动改变现有实例部署配置。 |
| 用户列表 / 代理 / 用量 UI | last_used 索引回扫 Lateral、用量先排序后分页、移动布局和代理 IP/host 搜索；采用，保留本地 Peer、Token/s、$/min 等展示。 |
| CC-Switch 导入 | 可选 HTTP/WS，写 supports_websockets；采用，保留本地生效的 workspace-write 网络配置和自定义模型选择。 |
| 支付与余额通知 | 已验签且上游确认支付的过期订单可补记；查单失败暂保 pending，超时一小时后才过期；新一次余额下穿重新通知。采用事务/幂等回归，不执行真实支付，不涉及自动充值。 |
| 自定义 Key 存在性 | 创建冲突统一对外错误，避免用差异判断他人 Key 是否存在；采用，保留管理员范围控制。 |
| 前端安全依赖 | vue-i18n / @intlify 升至 11.4.25；DOMPurify 上游补丁本地已覆盖，继续保留 3.5.1，不降至 3.5.0，见 6。 |

主要修正链：跨平台/Ollama 必须包含 `517f3222e`、`319ee8533`、`06ea8a21d`、`d0d143afa` 等最终补救；WS 续接包含 `622ad4902`、`5746b50e8`、`e7bf4232c`、`ee99ee1e2`、`4e694a374`；不能只摘中间 API-key 豁免版本。

## 4. 合并时必须处理的语义边界

### 4.1 跨平台池：先准入，再按目标账号派生一次转发

这是本版影响面最大的更新，推荐完整合入上游最终状态，但保留 fork 的逐轮/计费状态。测试必须穿过 route → handler → scheduler → 实际出站 mock，不能只测 resolver。

1. selector 保留原候选池；选定账号后创建 attempt-local 平台上下文，再解析该平台的渠道映射、模型允许列表、用户平台额度、利润控制、reasoning 限制和 pricing preflight。
2. 将“调度兜底分组”和“原认证 Key 的计费归属”分开；下一次换号清理前一平台映射/拒绝集合，不能把降级分组费率或额度桶带回原组。
3. 多协议账号优先可用的同协议端点；base_url 缺失或协议不支持时明确拒绝。禁止把 Gemini/xAI/Ollama 的凭据发往 OpenAI/Anthropic 默认域名。
4. compact、input_tokens、count_tokens、图片、live/特殊模型分别限制候选能力，不能仅因文本模型可用就把专用端点交给任意转换器。
5. previous_response_id 是状态归属，不是负载均衡提示；跨平台/账号不能携带未知历史继续生成。归属账号暂不可用与归属丢失区分可重试/需完整重放，不把临时 429 变成永久断链。
6. 保留本地 PricingAt、实际 service tier/effort、失败后部分 usage、cyber 兜底与 accepted steer 审计；选中过候选不等于发生一次收费，实际多次上游尝试也不能冒充完全无重复消费风险。
7. 账号编辑和运行态写入同时验证 credits BlockedAt 单调保护、事务 outbox、调度摘要和 composite 归属缓存失效，避免自动合并覆盖这些已有修复。

### 4.2 请求压缩：是显式选择，不是自动协商

代码依据：`openai_codex_request_compression.go`、`http_upstream_gzip_request.go`；客户端稳定 0.174 的 `ResponsesHttpExecutor::responses_request_compression` 只在开启压缩、使用 Codex backend 授权、provider 为 OpenAI 时选择 zstd。

| 项目 | Codex zstd | 通用 gzip |
|---|---|---|
| 启用方式 | 账号 extra.codex_request_compression，默认 false | host 白名单，默认空 |
| 目的地 | POST 官方 ChatGPT Codex Responses 的精确主机/路径 | 命中白名单的 JSON HTTP 目的地 |
| 覆盖范围 | HTTP、SSE 入站的 HTTP 出站，以及 WS→HTTP bridge | 标准 HTTP transport 中符合条件的出站 |
| 不覆盖 | 原生 WS frame、旧 /compact 子路径、其他主机、已编码正文；插件已接管的请求会提前返回 | 不可重放/流式上传、已有非 identity 编码、签名/完整性保护正文 |
| 上游阈值 | 没有类似 gzip 的显式大小/收益门槛 | 16 KiB～64 MiB，至少节省 10%，编码阶段最多 4 个槽 |

没有 OPTIONS/Accept-Encoding 探测，也没有 415 后自动重发未压缩正文。Accept-Encoding 通常用于协商响应编码，不能据此证明服务器接受压缩请求。

拟保留这两个关闭的默认值。开启的意义是管理员已确认目的端支持；不自动开启线上账号，不用真实生成请求探测压缩能力。

必要适配：

- 必须在所有 JSON 规范化之后压缩；保留 GetBody、Content-Length 与 Content-Encoding 一致性，重试、307/308、插件和 provider fallback 不重复压缩、不发送空正文。
- 保留本地 `doOpenAIUpstream` 的被动 credits 观测 defer；上游同文件没有本地这层逻辑，不能整文件替换。压缩后的 reset 重试仍需 credits 准入。
- zstd 当前 `io.ReadAll(GetBody())`、共享 encoder 默认工作空间没有接入本地额外正文预算；需补长度上限、受控 encoder 并发及预算，压力下可跳过可选压缩，而不是让内存超限。
- gzip 的 4 个编码槽并不限制所有在途压缩正文的持有期；64 MiB × 4 仅原始临时正文就可达约 256 MiB，另有输出、buffer 扩容和原请求。压缩副本及释放生命周期纳入共享预算，不把“限制并发”当作“总内存已受限”。
- 只报告源字节/出站字节/耗时和必要路由信息，不记录正文或密钥；Usage 的原始 body size 语义保持，不把它悄悄改成压缩后字节。

### 4.3 WS 阈值与排队

采用上游自适应默认：threshold=0 时使用最近握手通告值减 1 MiB 余量；没有值回退 15 MiB；用户显式阈值仍是 cap。客户端握手宣告本地最大可读大小，仍受 64 MiB 配置及共享入口预算限制，不意味着可接收上游示例的 128 MiB。

上游 registry 是 accountID→限额，TTL=24h，但过期 lookup 不删除，且没有条目上限/配置版本隔离。合并时补有界清理，并在账号 endpoint/凭据配置变化后失效或使用配置版本区分；不能把同 ID 旧目的地能力带到新目的地。

60 秒用户槽排队可减少客户端因立即 1013 反复退回 HTTP，但代价是请求体/连接等待更久，并增加退避轮询的 Redis 请求。保留已有连接级 lease 与队列上限；取消、超时、队列满、账号槽获取失败须释放计数，队列中不持有本轮计费预占。确认调用链仍按用户槽→账号槽/本轮准入执行，避免占着账号槽等待用户槽造成饥饿。

### 4.4 续接：上游已有大量修复，仍不能覆盖本地保护

**窗口变化不是完整历史的证明。** v0.2.28 的 `normalizeOpenAIWSContextWindowBoundary()` 在 window ID 变化时删除 previous_response_id；本地已明确“scope 只限制推断，不授权删显式 ID”。保留本地规则：清空可推断的旧绑定，不删调用方的显式锚点；只有持有完整重放历史才能重建，否则让客户端重连并完整重发。握手头补缺仍只用于首轮，不污染后续普通/压缩/子代理轮次。

另外静态确认一个需要补衔接的分支：

- v0.2.28 `openai_ws_forwarder_ingress.go` 的 `resolvedBoundAPIKey`：新 bridge 的首轮，只要 API-key 账号 store 开启且有同账号绑定，即允许携带 parent 的请求继续。
- 但 `openai_ws_http_bridge.go` 的 `prepareOpenAIWSHTTPBridgeBody()` 仍无条件删除 previous_response_id；这条函数后面的构建链没有补回原锚点。
- 若新连接没有本地重放历史、客户端只传增量，账号绑定本身不能补出历史。因此可能“通过续接校验，却发送无锚点的增量生成”。这是静态调用链结论，本轮没有真实模型复现。

合并门槛：只有已确认原生 HTTP stored-response 语义、同身份/归属且工具适配状态安全的 API-key 端点才保留 parent 透传；其余需要完整本地历史重放，或者明确 previous_response_not_found/需要完整重放。OAuth 不因 API-key 例外获得 HTTP 续接能力；Grok 的专用状态恢复单独验证，不能泛化。

所有路径保留 prewarm generate=false 不变成真实生成、compaction/Guardian 密文不删除、同一工具调用不重复回放、跨父子 thread 不共享未授权状态。新 bridge guard 与现有 64/512 MiB 历史预算要共同通过回归。

### 4.5 错误重试：网关预算与客户端协议分开

采用网关内部 >8 秒容量等待及时换号的逻辑及 429 包装识别；保留 pool mode 最后修正，不误去掉管理员显式停调、代理认证拒绝和 OpenAI credits 限制。

但是上游 `c8c1e7e64` 将原始 error/failed 的 overloaded/slow_down 改成 server_error，并剥除重试延时。其注释把这些码解释为客户端必然终止，与本次核对的稳定 0.174 不完全相符：客户端把 ServerOverloaded / PolicyCapacityUnavailable 作为 **ServerDirected**，有合法 retry advice 时会等待，且 WS→HTTP fallback 仍遵守该 deadline。

建议保持 fork 既有区分：

- 原始上游事件保留类型、公开 code 和有效服务器重试建议，不恢复泛化的码重写/剥除，避免由代理诱导更激进的重复请求。
- 上一轮已按用户要求采用的“网关换号耗尽合成出口对容量 503 不附 Retry-After”保持；普通 429 和 SSE 心跳后终态的提示仍按现有策略传达。原始事件与本地合成错误不能混为一谈。
- 审查详情依照用户最新选择继续不新增脱敏，保持 misalignment 详情；不能因合入错误 sanitizer 又恢复删除。
- 原生 v2 compact、本地摘要、旧 compact、prewarm、工具/图片/拒绝/未知 output item，分别验证 completed 的空结果判断。普通生成只有 reasoning 且尚无语义输出可按上游处理；已经出字/有有效产物或终态后不能重新生成，已有 usage 不得凭空抹掉。
- SSE reader panic 的恢复限于本协程，终态前按中断结算、终态后不撤销成功；日志避免打印可能夹带正文的 panic 数据。

### 4.6 大请求优化：复用实现，不能把 zero-copy 当作无限预算

吸收 `6744f0216` / `2c922cf49` 的 canonical JSON 哈希与复用扫描，消除本地等价重复层，但保留：

- 只有已严格验证的同一份不可变字节才能走 Validated 入口；任何 rewrite 后失效旧扫描结果，拒绝重复 key/尾随 JSON/不合法数字，不能凭 context 中一个布尔标记信任任意新 body。
- 哈希保持旧 canonical 语义、字段顺序与数字精度；不把 thread/window/turn 混入导致子代理身份折叠，也不改变已有前缀比较的 item ID/顺序。
- 零拷贝切片/字符串不跨异步队列保留大帧；需要长持有的最小字段单独拷贝。预算释放跟随真实持有期，而非一次函数返回。
- 测试报告分别给 allocations、持有量和峰值；不沿用上游或上一轮基准数字承诺生产效果。

### 4.7 模型目录 fallback：降低维护量，但不能虚构能力

采用上游本地 fallback 调度入口，继续使用 fork 的合并目录、allowlist、Pro/Spark 和 metadata 生成器，避免建立第二个本地目录系统。

- 默认/显式模型选择、wildcard-only、无映射账号分别展开并按可服务集合取交集；不向客户端返回字面量 `*`、不存在的 native reviewer 或仅凭名字猜出的图片/音频能力。
- downstream Key 的 401/403、分组权限错误不能被目录 fallback 变成 200。上游目录不可用但本地可描述时允许降级，并可观测地标记原因，不把目录存在当作账号可立即调度的保证。
- 管理员明确 pinned 且不允许 scheduler fallback 的规则仍优先；新 fallback 不越过该选择。
- 每个最终目录分支都进入本地 Key/group/更新时间/version/platform revision 缓存；保留弱 ETag、If-None-Match、长 WS 刷新及过期处理。
- `format=codex` 无 client_version 时使用真正生效的网关身份，并为目录缓存/revision 使用同一归一化版本；否则容易“下载成功却记不住 ETag”。显式 client_version 保持优先，普通 /v1/models 不被误当 Codex manifest。
- 保留 OAuth fresh/stale 可配置 60/300 秒和单份正文上限；新增 fallback 不绕过并发去重而每次反复查库/拉上游。

### 4.8 Gemini Responses：新持久化语义需单独报告

上游默认 store=true 时保存完整回放历史到 Redis：TTL 24 小时、单项最多 4 MiB、写入最多 5 秒；store=false 不保存。没有 Redis capability 时本地 fallback 最多 256 项，理论仅正文就可能约 1 GiB，并且每个 response ID 都保存此前历史，长会话累计开销不是一份当前历史。

计划保留公开 store 语义，同时落实：

- 认证归属缺失时不保存可公共读取的状态；当前 helper 对无 owner 的数据返回 true，生产入口应确保永远带 owner，测试也不能把此宽松行为当协议保障。
- 当前上游有 userID 时按用户授权，同用户不同 Key 可以读取；不误称它是 Key 隔离。对照 fork 现有响应归属策略，保证当前 Key/分组/平台权限重新执行，跨租户拒绝且不泄露响应存在性。
- Redis 故障/过期/超限导致无法续接时明确失败，不删除 parent 继续发增量。成功响应不伪装已持久化；后续状态丢失必须可观测。
- 本地 fallback 增加字节预算和过期清理，序列化大历史前也控制临时内存；不直接接受“256 条所以内存很小”的假设。
- 存储使用恢复后的客户端工具名/ID/namespace/结构化引用，PDF/tool_result/错误顺序不丢；stream、non-stream、取消后有界写入与引用偏移都覆盖。
- 不将 OpenAI 的加密 compaction、Guardian 证据或 store=false WS 同连接续接强行转换成 Gemini 可理解的历史；无法无损表达时限制路由或明确不支持。

### 4.9 图片审计过滤的准确表述

采用 release 最终版“保留 URI 头、不截断普通文本、严格 base64、PNG/JPEG/GIF/WebP framing、SVG 不剥离”及负例测试。该代码只检查签名/结尾，没有完整验证图片内部结构；上游注释明确承认伪造 framing 可能隐藏部分 base64 文本。

因此不能在报告中称为“证明安全的完整图片解码”。它只优化文本审计视图，不删除实际转发正文、不代替图片审计，也不弱化现有超时失败策略。补编码后伪造头尾、混合大小写、JSON 转义 slash、长普通文字及多图内存样本。需要更强的内容策略时应独立设计，不用无界图片解码替换成另一个内存风险。

## 5. 客户端 0.174 与最新 main 的适配

稳定 0.173 → 0.174 有 484 个提交；上次 main → 本次 main 为 194 个提交。两者不是同一区间，不能只看 main 的增量来代表稳定版升级。

### 稳定版已经改变的代理相关行为

| 客户端行为 | 本 fork 处理 |
|---|---|
| `x-codex-exclude: tools,usage.attribution`，以及省略 delta.sequence_number / reasoning.added.encrypted_content | 本地已有 exclusions 实现，复用并补稳定 0.174 请求样本；省略回显不等于删除请求工具，省略初期密文不等于允许删 finished item 密文。总 usage 计费与 attribution 分项区分。 |
| HTTPS 自定义网关自动发现 /models | 支持现有同 origin、无交互取目录，兼容 client_version/format 路由；自动发现响应有 1 MiB 限额和 5 秒 timeout，保留去重、空值、ETag。不是所有名为 OpenAI 的 provider 都走此分支，也不是所有 HTTP 地址都会探测。 |
| reasoning summary 默认 Auto / 可配置 | 原样保留合法 auto/concise/detailed/none，不借升级强制插入 reasoning 文案或扩大模型能力。 |
| subagent 独立 service tier、Guardian 原生证据、空 permission_messages | 保持 per-turn / per-subagent 归因、字段原值及父子线程隔离；本地已覆盖的部分只验证，不重写一套。 |
| WS fallback 原因、runtime-auth 连接复用 | 验证真实错误/体积提示不被统一 reconnect 掩盖，响应/账号/连接归属不跨认证边界复用。 |
| Cloud chat、TUI 面板、MCP、sandbox / approvals | 客户端内部或 Cloud 功能，不意味着 sub2api 自动支持 Cloud 控制面，也不新增代理自动审批。 |

默认内置身份建议 **0.173.0 → 0.174.0**；保留 TUI 外形、管理员覆盖与 UI 生效版本展示。device 默认开启，session/full 默认关闭，已按用户选择生成的 workspace-write 网络配置继续有效。

### main / alpha 的前向边界

以下逐一核对了祖先关系：

- `ff9572eba1` 已在 alpha.40，尚不在 0.174：Guardian 准备审查加密 MCP 原始调用。客户端刻意使用**顶层 deferred 工具声明 + 可能为空的 additional_tools**，并强制 full frame，避免把只供解密历史的声明激活成当前可执行工具。其 connector allowlist 目前为空，不能宣称普通用户已经启用。代理应保留 encrypted 标记、原调用证据与声明位置；禁止下沉声明、补 call_id、转文本或重新优化成 delta。仅补兼容/负例，不自动开启该功能。
- `dd9b0cdca7` 已在 alpha.40，尚不在 0.174：Guardian 保留实际送达的异步问题，避免用户“Yes”失去上下文。保持历史顺序和输入归因，不由代理猜测/补写工具消息。
- `74fd9ffb5e`、`06e3d9bbb0` 在本次 main、尚不在 alpha.40：turn metadata 从已提交历史生成，以及 Code Mode dynamic tools 的 output_schema。前者是 app-server 内部缓存，不是要求代理改写 x-codex-turn-metadata；后者主要是动态工具定义契约，不随意注入 Responses 顶层字段。
- `e95ce11596` 在 main、尚不在 alpha.40：hc_consumption/law/finserv 等 Enterprise SKU。只验证本地未知 plan string 不被误判成 credits 授权，不根据套餐标签替管理员开启消费或重算价格。
- `a288a05db8` 在 alpha.40：网关 enrollment 允许 loopback HTTP；不能扩张为所有公网 HTTP 或放宽本地 SSRF/上游 allowlist。
- usage_url、installation-ID、标准 request ID、error.subreason、压缩后输入顺序等上一轮 main 变化仍未全部进入稳定 0.174。保留已做的前向兼容；usage_url 月度消费接口仍不在本轮实现范围，不主动轮询 OAuth credits。

**模型目录没有变化：** `models-manager/models.json` 在稳定 0.173、0.174、上次 main 和本次 main 的 blob 一致。因此本轮不增加臆测的 GPT-6.2 型号、上下文/价格/音频图片能力，不重新统一加 prompt。动态目录新增字段保留空字符串/false/未知合法值，不自动启用 alpha 能力。

## 6. 数据库、依赖与本地保留项

### 数据库与依赖

- 新生产 SQL migration 为 **243_ollama_cloud_channel_monitor_provider.sql**，扩展 channel_monitors / channel_monitor_request_templates 的 provider CHECK，代码注释要求保持 242 已删除的平台约束状态；不恢复 user_platform_quotas / composite routes 的旧白名单约束。
- migration 是 DDL，虽无数据回填仍可能取表锁，测试首次执行、重复执行、已有约束及本地迁移序列。只验证隔离数据库，不在本轮操作生产 DB。
- Go go.mod 在 release 区间没有变化；不把上一轮 x/image 更新当作本轮新功能。
- vue-i18n 与 @intlify/message-compiler 等对齐 **11.4.25**，保留 fork 的固定版本/覆盖规则。官方通告首修复为 11.4.19；按 release 的较新修复版采用。[通告](https://github.com/advisories/GHSA-9qc3-h48f-7h96)
- DOMPurify 保留本地 **3.5.1**，上游 3.5.0 的等价修复不重复、不降级；依赖锁文件只接受目标链变化。未授权升级 Vitest/tinypool/xlsx 等无关工具大版本，审计残余单列。

### 明确保留

1. 不新增 misalignment 脱敏；政策拒绝仍终止，不替用户确认或换号规避。
2. system/developer/instructions 与原有提示词路由；GPT none/minimal→low，不统一加 prompt。
3. typed/opaque ID、compaction/Guardian 密文保护、原生 ExternalMessage、搜索历史声明与工具权限边界、prewarm、HTTP full replay。
4. device-on/session-full-off；规范 thread/window/turn 身份不被折叠，内嵌 metadata JSON 逐请求解析。
5. credits 开关、历史正余额受控试调度、被动观测、握手后检查、reset 重试准入、BlockedAt 锁内保护；不自动充值、不自动清除耗尽锁定。
6. 模型目录 60/300 可配置 TTL、单份 OAuth 正文、Pro/Spark 并集、最终 ETag 有界隔离与长 WS 刷新。
7. PricingAt、tier/effort、cyber 部分用量、accepted steer 多输入审计、stream_options 与裸 error 有界释放。
8. Peer/入口、多 IP/CIDR 配置、入口校验默认关闭、旧客户端 IP 解析；不恢复 turn-state 长度。
9. Usage Token/s 一位小数、默认隐藏列、$/min 与 TPM 同行同频率；pN 版本比较、插件兼容。
10. 去赞助商/隐藏广告、Docker 法务文档、自己的 CI；一键升级/回滚仍不处理。

当功能相同，优先复用上游公共实现与测试；只有存在真实语义差异的部分保留小适配，不维护两套同时生效的 hash/目录/cache。

## 7. 冲突处理清单

预演的 28 个冲突按组处理：

| 分组 | 文件（backend 省略 internal/，frontend 省略 src/） | 决策 |
|---|---|---|
| 入口/调度 | handler/openai_chat_completions.go、openai_codex_models_handler.go、openai_gateway_handler.go；repository/scheduler_cache.go；server/routes/gateway_models_pinned_test.go | 上游完整池准入 + 本地 credits/计费/目录隔离 |
| 协议类型/转换 | pkg/apicompat/responses_to_anthropic_request.go、types.go；service/openai_codex_transform.go、openai_responses_namespace.go、openai_tool_continuation.go | 合入新字段/缓存，保留 native context、opaque ID、显式工具选择 |
| 出站/错误/usage | service/openai_gateway_forward.go、openai_gateway_passthrough.go、openai_gateway_request_body.go、openai_gateway_upstream_errors.go、openai_gateway_usage.go、openai_capacity_shed_test.go | 对照客户端错误协议，保留 per-turn 快照与压缩/重试前准入 |
| WS | service/openai_ws_forwarder_ingress.go、openai_ws_forwarder_payload.go、openai_ws_v2_passthrough_adapter.go | 失效续接/排队/阈值与本地窗口、密文、bare error 保护同时保留 |
| 供应商/计费 | service/account_test_service_cn_adaptive.go、billing_inflight_reservation.go、cn_providers_test.go、openai_gateway_deepseek_input_image_test.go | 账号实际平台/协议/配额/价格分开，不泄露凭据 |
| 前端 | package.json、pnpm-lock.yaml；components/account/CreateAccountModal.vue、EditAccountModal.vue；views/admin/__tests__/ChannelMonitorView.grok.spec.ts | 新 Ollama/压缩开关与本地 credits 编辑并存，修复版依赖不回退 |

## 8. 验证与资源计划

不沿用上一轮的通过数量作为新版本证明；本轮已做的仅是状态/祖先/发布核对、只读预演和轻量去广告检查。

实施后按下面顺序：

1. 固定 tag、创建专用分支、解决冲突；不追着更新中的上游 main 改目标。
2. 先做定向 mock 出站回归：跨平台凭据/渠道/用户配额/PricingAt；压缩 GetBody/编码/redirect/插件；API-key bridge parent、window rollover、OAuth HTTP 完整重放；原始政策/容量错误及终态。
3. 真实客户端形态矩阵：标准 Responses / Lite、top-level deferred + additional_tools、compaction trigger、Guardian、ExternalMessage、明确工具选择、空 permission_messages、父子线程、steer 与动态目录。
4. Gemini state store=false/true、跨用户/同用户不同 Key/跨组、Redis 故障/过期/超限、成功终态后写入失败；图片审计负例与 grounding 引用一致性。
5. Repository 隔离 PostgreSQL/Redis 集成，包含 migration 243、credits 并发编辑、调度摘要、composite 缓存失效、支付重复回调、用户排序与 last_used 查询计划。不修改线上数据。
6. 后端全量 unit、定向 race，前端 typecheck/lint/全量测试/生产构建；embed、发布形态版本、去广告源代码与产物、依赖审计。
7. 适度大小阶梯样本衡量 hash/扫描/压缩分配与峰值、WS 阈值/排队/历史释放和 Gemini 本地存储预算。压缩节省与 CPU/峰值一并报告；不用“zero-copy”概括全链路成本。

本机约 5.8 GiB 内存；上轮并行编译曾引起 swap 上升，下一轮重任务默认串行，`GOFLAGS=-p=1`、Go 受控并发、前端单 worker，不叠加 Docker 编译。没有用户新授权不清理缓存/容器；资源不足先降低并发。已取消的 Key 并发性能专项不重新开展。

## 9. 交付边界

批准后按本计划在专用分支实现、验证并提交。最终报告逐项列出原行为→新行为、默认值、费用/内存/存储变化、有意保留或不采用的上游部分、实际测试/跳过/未验证项。

新一轮完成后先留在分支，不自动合回 main、push、建 PR、部署或付费调用。当前要求的 main 合并和 push 只针对上一轮已经完成的内容，本轮已完成该操作。

本计划文件暂为本地文档，未提交或推送；应用代码仍为已推送的 0.2.27。

## 10. 追溯索引

- [当前 fork main](https://github.com/syx0310/sub2api/commit/a31837464fce974866be228a9c6ec9b4af1b5a24)、[上游完整差异](https://github.com/Wei-Shaw/sub2api/compare/v0.2.27...v0.2.28)。
- 压缩：上游 `c2268e64e` / `d6e18dc29`；客户端稳定 tag 的 `codex-rs/core/src/client.rs::responses_request_compression`。
- 续接：`4e694a374`、`openai_ws_forwarder_ingress.go:710` 和 `openai_ws_http_bridge.go:241`（均指 v0.2.28 源码行号，不是当前工作区行号）。
- 跨平台最终修正：[d0d143afa](https://github.com/Wei-Shaw/sub2api/commit/d0d143afada93d228483e4df8ab019fcd5ade984)。
- 客户端稳定错误协议：[protocol error](https://github.com/openai/codex/blob/rust-v0.174.0/codex-rs/protocol/src/error.rs)、[Responses retry](https://github.com/openai/codex/blob/rust-v0.174.0/codex-rs/core/src/responses_retry.rs)。
- 客户端加密 MCP 前向边界：[ff9572eba1](https://github.com/openai/codex/commit/ff9572eba1826d869c83ce6120b67afda18daa17)；本轮 main 固定 `39d657f507`，不随默认分支移动而改变参考结论。
