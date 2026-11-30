# v0.2.26 合并与 Codex 客户端语义适配报告

日期：2026-11-30。状态：实现、合并提交和验证完成，留在专用分支，未合回 main / push。

## 1. 范围与基线

- 工作分支：`merge/upstream-v0.2.26-codex172-compat`。
- 起点：本 fork 的 main `b1fb39bf38cea883033585ce6a817097a20338e9`。
- 固定合并目标：上游 v0.2.26 `9494105c7e350937a61bd78b3f913a5a10867f58`；另纳入 `f53641e53c8da5efd959595c1eac696bdc0a3a57` 的 VERSION 修正。tag 自身仍写 0.2.25。
- 实现合并提交：`4e47523a1969b793a7cc2ca20a27f8aa1666e97b`；VERSION 合并提交：`290e0f4717c086e9ae79c80cfc6d9594732b9104`，版本文件为 0.2.26。
- 客户端参考：已拉取的 `/home/siyixuan/codes/codex` main `ba431841b4b4993ccf63dcaecb8e3eea5492cd2c`，工作区干净；稳定版 `rust-v0.172.0`，前向格式参考 `rust-v0.174.0-alpha.9` 和该 main。
- 不把预发布版本作为默认身份：默认 UA / Version 仍为稳定 0.172.0。
- 本轮不合回 main、不 push、不建 PR、不构建或推送 Docker 镜像、不部署。没有真实模型调用、充值或自动消费验证。

上游发布：[v0.2.26](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.26)。本轮解决 16 个文本冲突；无新增生产数据库迁移，未改依赖锁文件、Dockerfile、安装/一键升级/回滚脚本。

## 2. 关键逻辑变化

| 路径 | 原行为 / 风险 | 本轮结果 |
|---|---|---|
| Chat 流式工具分片 | 无 index 的并行调用可能归到同一项；只认最后一项也会错拼 A/B/A | ID 与 index 映射到连续内部槽；支持交错 ID、稀疏 index、两种形式混用。多调用下无 ID/index 的歧义分片返回 `response.failed`，不拼错参数、不发假 completed。调用和索引数量分别限制 4096。 |
| Chat assistant 历史合并 | commentary 位置可能不合法；纯文本提取会丢图片/拒绝块 | 仅合并相邻 assistant，保留有序结构化内容，不跨 user/tool；原生 Responses 历史不做此合并。 |
| Responses arguments 解码 | 对象参数会解码失败；上游宽松方案又允许任意标量 | 接受 JSON 字符串/对象，以及既有 null/缺省；对象保留原始数字精度。数组/数字/布尔拒绝，不二次解释字符串内容。 |
| 工具名流式恢复 | 内部假名跨 delta 被拆开时无法恢复 | 合上游按流、块暂存尾部的实现，保留取消/EOF/错误清理；额外修复缺失 block_stop 时尾部晚于 message_stop 的问题，三条转发路径先补尾部再发终态。 |
| Chat length 截断 | 事件叫 completed、正文却为 incomplete | 改为 `response.incomplete`，reason=`max_output_tokens`，不伪装成功；保留实际 usage。 |
| 官方 GPT-6 + Chat-only + tools | 在后期转换阶段拒绝，无法及时选其他账号 | 模型映射后、出站前返回 request-scoped capability failover；不罚账号、不重试同号。覆盖 6.1/6.2，保留 none/minimal→low；兼容厂商不因同名模型被一概禁止 Chat。 |
| 显式工具选择 | 转换过程可能弱化 selector | 确定的 choice/声明冲突直接 400；namespace 具名选择按工具名映射。有效 `allowed_tools` 无法在此 Chat 转换器无损表达时，转交 Responses-capable 账号或明确报错。 |
| Codex 外部上下文 | 固定白名单不认识 terminal/automation/自定义来源；可能被当孤立结果 | `namespace=agent`、无 call_id、合法字符串 name、字符串 output 的当前客户端形态保留原样，允许空 output 与 ID。名称限 256 字节、不含控制字符；旧 page adapter 单独保留。旧白名单空 call_id 兼容不扩大到新格式。 |
| Guardian 子代理证据 | 独立加密 function_call_output 可能误判孤立调用 | 精确认 `guardian/subagent_reply`、无 call_id、有序 input_text/encrypted_content、客户端路径关系；保留 ID、密文和顺序，不转文本、不把数据当工具授权。 |
| 加密上下文恢复 | 新 Guardian 格式不在密文保护内 | 纳入公共 invalid_encrypted_content 保护，不自动删历史重试或污染失效密文集合；Chat-only 无法无损表示时换 Responses 账号或报错。MCP 的 40 KB 限制不套到 Guardian，仍受正常请求体限制。 |
| compact 心跳与失败 | 多次尝试的旧心跳可能被当正文；合成错误缺 model | 累计整个请求的注释字节；只发过心跳可有限换号，输出真实内容后不重放。结构化失败补对外模型，保留 code/type/param/Retry-After，不恢复 overloaded 码重写。 |
| OpenAI 网络冷却 | 持久性连通故障统一较长冷却 | 拒绝连接、无路由、DNS 不存在等 30 秒；代理认证失败仍 10 分钟。保留本地启用开关、DB 写失败时的内存保护及较新快照恢复机制。Anthropic/Bedrock/Gemini 不跟着改成 30 秒。 |
| 会话粘性写回 | 较旧请求晚结束可能覆盖新绑定 | Redis Lua 原子 compare-and-bind，只改缺失、同账号或本次可替换账号；保持原 TTL 和分组隔离。 |

原生 context 的 HTTP transform、HTTP passthrough、HTTP→WS 与 WS ctx_pool/passthrough 使用公共规则，并增加实际出站帧检查。加密内容不解码；内部私有 metadata 的权限检查保持独立。

## 3. 用量与计费上的实际变化

- Anthropic `message_start.output_tokens` 非零时保留；即使后续 message_delta 之前断流，也保留已观测输出量。这可能使原来漏记的输出进入计费。后续累计量覆盖，不相加。
- `output_tokens_details.thinking_tokens` 映射为 reasoning_tokens，作为输出 token 的子集展示，不额外计费。
- Claude 经 Chat/Responses 的成功响应头进入额度观测；Gemini 空 usage metadata 不清零已有快照。没有新增高频主动轮询。
- 仍按本地 stream_options 控制是否向 Chat 客户端单独输出 usage；内部计费采集不依赖该开关。
- 保留本地 per-turn PricingAt、tier/effort、cyber 兜底及 accepted-steer 审计规则。
- Codex credits 的明确授权、历史正余额试调度、握手后校验、耗尽锁定和手动恢复规则不变，没有增加自动充值行为。

## 4. 模型目录与提示词

- 6.2 Sol/Astra 本地完整 descriptor 保留，脚本复核与稳定客户端 0.172.0 对应对象完全一致。
- 6.1 Sol/Terra 仅更新 `model_messages.instructions_template`，与稳定客户端对应模板一致；其他字段没有改变。
- 使用远端目录模板的客户端可能因此更新自己的 6.1 默认指令；这与网关逐请求强制替换 instructions 不同，后者没有新增。
- 不合入上游新的服务器 5.6 / 6 Sol/Luna prompt 文件，不替换现有默认 prompt 内容，不扩大 `CodexBaseInstructionsForModel` 分发。目录模板更新不等于请求提示词注入。
- 价格表只增加上游 `k3.1-pro`、`k3.1-pro-highspeed`，其他本地价格条目不变。
- 增加管理员 API 的 `extra.image_input_models` 数组声明，最多 500 个、每个 ID 最多 256 字节。仅解释兼容/自建 API Key 账号的显式声明，按映射后的上游模型匹配；官方 OpenAI、OAuth、Spark、影子号和不支持的平台不能借此越过能力边界。
- 手动图片声明可覆盖兼容端点的 text-only/空模态声明；不扩大 audio、高分辨率 detail 或工具能力。未配置时继续以实时 `[]` / null / false 为准。配置进入调度摘要和账号更新失效流程，最终 manifest 重算 ETag。
- OAuth 目录缓存仍是默认 60 秒 fresh / 300 秒 stale 上限，可按分组配置；OAuth 原始正文只保留一份。没有恢复 512 KiB 的双份正文问题。

### 客户端自动目录发现

新客户端会为符合条件的自定义 HTTPS provider 自动请求同源 `/models?client_version=…`，使用现有认证、不交互登录、拒绝重定向；5 秒截止，隐式目录 1 MiB 预算。显式 model_catalog_url 不等同于该隐式大小预算。

本 fork 已有 `/v1/models`、`/models`、`/backend-api/codex/models` 的认证与 Codex 分流，增加认证失败 JSON、普通 list 不变、最终 ETag/304 的路由检查；没有新建 fetcher 或 WS 握手目录拉取。计划里提及的 `/openai/v1/models` 经实码核查不是现有网关路由，本轮不凭空新增别名。

大目录仍返回完整内容，不为迎合客户端预算截断模型。超过客户端隐式预算或冷缓存拉取超过 5 秒，客户端可回退自己的目录；服务端不承诺这类自动发现一定成功。

## 5. 其他合入更新

- AI Studio Chat 历史缺失 thought signature 时补兼容哨兵，已有签名原样保留；仅 Google 官方 AI Studio host，不沿用 Unity/LiteLLM 的 ID 后缀推导。Google 官方说明这种哨兵是缺失签名时的后备，会影响推理效果，不能等同于保存真实签名。[官方说明](https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/thinking/thought-signatures)
- Antigravity 明确 QUOTA_EXHAUSTED 在已有 credits 尝试未接住后立即冷却换号；最后一次重试的 reset 信息生效；裸 429 每请求最多冷却一个账号；pool 错误分类、MCP XML 分组、工具/媒体顺序及浮点配额展示更新。
- `omit_include_thoughts` 默认 false；Gemini 旧 js-genai 的注释心跳兼容限定旧版本；Zhipu 高频 429 短冷却。
- K3.1 精确模型识别、映射、effort 和价格；DeepSeek Anthropic 桥默认 effort 改为其 high，显式选择保留。
- raw Chat 的 `openai_chat_reasoning_content` 显式开关；不影响 OAuth/native Responses。OpenCode 身份 1.19.6 及 session JSON 转义。
- 渠道 `features_config.expose_response_model` 默认关闭，启用才在用户用量记录展示实际响应模型，按实际→映射→请求回退，不暴露整条映射链，不改变计价。
- 管理员用量表用户名列/导出、tooltip 视口定位；本地 Token/s、Ingress/Peer、列偏好和首页 $/min 与 TPM 布局保持。
- 账号统计新增上游错误次数，统计最终请求账号而不是每次 failover 尝试；沿用 Ops 的 provider 归因、排除业务限制。故障转移后最终 HTTP 为成功的记录也可能计入，所以它不等于该账号逐次尝试失败率。监控关闭时不伪造 0。批量查询，不逐账号附加 SQL。
- 图像安全拒绝只在风控范围内记脱敏摘要日志，不新增 hash 黑名单、自动封号或邮件；参数错误不当作安全拒绝。
- 代理出口 IP/最近检查展示、账号数量刷新竞态、MCP 授权主题、首次 OAuth 注册邮箱验证码等 UI 修复。

## 6. 内存与性能

- 请求模型解析复用只读请求视图，返回字符串独立拷贝，不让结果引用整个 body。
- 已在末尾的 compaction_trigger 复用原正文；需要重排才分配，重复键/异常输入继续走兼容解码，网关入口判重不放松。
- 审核异步队列由预分配最大容量改为懒分配，首次最多 64，按需增长到配置上限；保留默认 32768 / 最大 100000 阈值，不宣称满载内存也会变小。
- Redis 粘性写回增加一条原子 Lua；没有恢复被取消的 Key 并发专项检查或修改聚合接口。
- 账号错误统计增加有时间范围的批量 SQL；独立数据库 20,000 条样本的 EXPLAIN ANALYZE 命中 `idx_ops_error_logs_account_time`，读取 23 条匹配记录、3 个 shared hit blocks、无磁盘读取，执行 0.079 ms。仅为该样本的计划验证，不是生产容量/延迟保证；未读生产数据库。
- 渠道展示开关按页面批量读取共享缓存，缓存冷启动/过期仍可能刷新数据库，不是绝对零 SQL。
- 构建/测试限制 Go 并发和内存，前端测试单 worker；不清理 Docker、容器数据或源码，不依赖已获用过一次的缓存清理授权。

16 MiB 同一请求样本、GOMAXPROCS=2、每项 3 次迭代的整理函数基准：

| 场景 | 旧完整解码路径 | 本轮路径 |
|---|---|---|
| trigger 已在末尾 | 83,902,472 B/op，99 allocs/op；71.54 ms/op | 0 B/op，0 allocs/op；27.16 ms/op |
| trigger 需要重排 | 117,475,981 B/op，141 allocs/op；122.02 ms/op | 16,787,010 B/op，18 allocs/op；58.82 ms/op |

输入在计时前构造；只衡量 `NormalizeCompactionTriggerInputOrder`，不包含 HTTP 读入、其他规范化、网络或模型生成，不代表整个请求零分配。少量本机样本的耗时不是生产 SLA；本轮未跑 112 MiB 或 Key 并发压力测试。

## 7. 验证结果

日志目录 `/tmp/sub2api-v026-verify.rGa0rm`。以下是本轮实际结果，未沿用上一轮通过数量。

| 检查 | 结果 |
|---|---|
| 后端全量 unit | 32,490 通过，42 跳过，0 失败；63 个测试包通过 |
| Repository PostgreSQL/Redis integration | 1758 通过，1 跳过，0 失败 |
| 前端完整 Vitest | 397 文件、3302 用例通过 |
| 前端 typecheck / lint:check | 均通过 |
| 生产前端构建 | 通过，附加 i18n 3 项通过；既有大 chunk / browserslist 数据提示仍存在 |
| 去广告 | 源文件检查 4 项通过；生产产物扫描通过 |
| 发布工具 / 部署静态检查 | Python 11 项通过；runtime resources、compose security、gateway env、simple-mode env 四脚本通过 |
| Go lint | 与 CI 相同的默认 build tags，0 issues；未将遗留的额外 unit-tag 扫描问题宣称为已消除 |
| 最后补充的关键语义回归及分配基准 | 69 项测试通过，4 个 16 MiB 基准完成 |
| 定向 race | 5 个包、249 项通过；另补父子线程/Guardian/执行作用域 33 项通过，无数据竞争报告 |
| unit + embed | web/server 162 项通过 |
| 发布形态二进制 | CGO_ENABLED=0、embed、trimpath、`-s -w` 构建通过；运行 `-version` 确认 0.2.26 / commit 290e0f471 |
| Go 漏洞扫描 | 同源码、同 build tags / CGO 设置的保留符号二进制扫描退出 0，symbol results 为 0；另有 1 package + 7 module 级提示，见下文限定 |

首轮全量发现 K3.1 / DeepSeek 显式 max 被本地桥转换成 xhigh，已按原生能力边界修正后重跑全量通过。静态检查首轮只发现新增代码两处布尔表达式风格提示，已改写并复跑通过。

前端依赖审计与本轮合并前基线相同：全依赖 3 critical / 34 high / 37 moderate / 4 low；生产依赖 0 critical / 2 high / 12 moderate / 2 low。critical 涉及既有开发测试依赖 Vitest/tinypool，生产 high 涉及既有 xlsx；没有声称已修复，也没有借本轮进行未授权的跨主版本依赖迁移。

跳过项没有按通过计算：unit 的 42 项包括需要独立 DSN/Redis、真实 API/外部网络或显式启用的插件等测试；integration 的 1 项是既有 `TestConcurrencyCacheSuite/TestGetAccountsLoadBatch`。集成测试临时容器已自动回收，原有 6 个业务容器未动。

### 漏洞扫描范围与遗留项

为控制本机内存，本轮使用 govulncheck v1.8.0 的保留符号二进制扫描，没有再跑高内存的源码调用图扫描，也没有把 `-s -w` 裁剪产物的模块级结果冒充符号精度结果。验证用 symbols 文件只移除 `-s -w`，源码、embed、CGO=0 和其他构建参数一致；发布设置没有改变。

扫描 149 个模块及 Go 1.27.4 标准库，未报告匹配的漏洞符号；此结果不等于生产调用路径和所有漏洞均被证明安全。依赖级提示仍有 8 条，涉及 OpenTelemetry 1.44.0、x/image 0.41.0、x/crypto 0.58.0；本轮依赖文件未变。完整编号和版本位于 `govulncheck-symbols-verbose.log`，与前端遗留项一样没有自动升级。未进行真实模型、安全探测或线上压测。

### 最终仓库状态

- 固定 v0.2.26 tag 与 VERSION 修正提交均为当前分支祖先，不是遗漏提交的人工拷贝。
- main 和 origin/main 仍为 `b1fb39bf38cea883033585ce6a817097a20338e9`；没有推送任何远端。
- `git diff --check` 通过；价格表脚本确认只新增两个 K3.1 项，已有条目完全不变；服务器 prompt 文件内容和分发逻辑不变。
- 本地测试产物留在 `/tmp/sub2api-v026-verify.rGa0rm`，不加入 git；前端内嵌资源使用构建产物，不提交生成目录。

## 8. 保留的 fork 约束

保留 Docker 法务文档、自己的 CI、去赞助商/隐藏推广检查、system/developer/instructions 策略、typed ID/有效 WS 锚点、HTTP 完整重放保护、压缩摘要不删、搜索历史工具权限边界、device 默认启用而 session/full 默认不启用、Pro/Spark 模型并集、audio 实时证据、ingress 多 IP/CIDR 信任可配且默认不校验、旧客户端 IP 解析、pN 版本比较/插件兼容、移除 turn-state 长度和用量页个性化列。

一键升级/回滚维持用户指定不处理；上游被 revert 的升级校验补丁不恢复。测试结果不会被表述成真实模型端到端成功或生产容量承诺。
