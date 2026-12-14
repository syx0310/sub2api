# GPT-6.3 Astra 适配报告（2026-12-12）

## 范围与来源

- 分支：`feat/gpt63-astra`，基于 `merge/upstream-v0.2.28-codex174` 的 `2a61b9ea9`；本轮不合 main、不 push、不部署。
- Codex 工作区已 fast-forward 到 `b464174278ea58d5d216a25f70581f97eef7d6b1`，客户端源码无本地修改。
- 新模型描述来自该提交的 `codex-rs/models-manager/models.json`；加入目录的客户端提交为 `219674a394`。
- 已核实稳定版 [Codex 0.177.1](https://github.com/openai/codex/releases/tag/rust-v0.177.1)，tag 对应 `68bee04c62461278e97c4b88a9b04770aaa8539b`。稳定版内置目录尚无新条目；本次描述采用更新的 main 目录，不把两者混称同一快照。
- 官方资料：[模型参数](https://developers.openai.com/api/docs/models/gpt-6.3-astra)、[迁移说明](https://developers.openai.com/api/docs/guides/latest-model?model=gpt-6.3-astra)、[定价](https://developers.openai.com/api/docs/pricing)、[Persistent reasoning](https://developers.openai.com/api/docs/guides/persistent-reasoning)、[音频输入](https://developers.openai.com/api/docs/guides/audio-understanding)、[视频理解](https://developers.openai.com/api/docs/guides/tools-video-understanding)。

## 模型信息和计费

仅登记已发布的 `gpt-6.3-astra`，不推测 `gpt-6.3`、Sol、Pro 或日期快照等名称。新增独立的内置价卡；即使价格与 6.2 Astra 相同，也不把模型映射到旧型号。

| 项目 | 本次采用的信息 |
| --- | --- |
| 公共 API 总上下文 / 最大输入 / 最大输出 | 1,050,000 / 922,000 / 128,000 token |
| Codex 默认 / 最大上下文 | 272,000 / 872,000 token，保持客户端描述，不能用 API 总窗口替换 |
| Codex 最低版本 | 0.177.0 |
| 标准输入 / 缓存读取 / 输出价格 | $8 / $0.40 / $40，每百万 token |
| 30 分钟 / 12 小时缓存写入 | $10 / $20，每百万 token |
| 长上下文 | 输入总量超过 272,000 时，输入及缓存价格 ×2，输出 ×1.5；边界包含缓存 token |
| Fast | 标准同上下文价 ×2，沿用 `fast → priority` 的现有线协议兼容 |
| Ultrafast | 不支持，不继承 6.2 的促销或 6× 倍率 |

价卡、别名查价、BillingService 回退及 Fast 倍率保持一致；不覆盖运营者已有的分组、渠道或自定义价格，长上下文收费继续受既有计费开关控制，不自动打开该开关。音频沿用上游报告的 token 总量，不按时长估算，也不自行给总输入再乘一次倍率。

音频计费的验证边界：官方文档区分上下文 token 与计费用量，但本轮没有真实音频请求的 OAuth/API usage 样本及账单对账。模拟测试只证明“返回 1,200 就记录 1,200、不二次放大”；不能据此宣称所有音频分项或跨长上下文阈值场景已完成实账验证。

价卡记录 Batch 半价信息不等于新建 Batch 任务接口；本次未新增 Batch、后台任务管理或长任务轮询服务。

## 目录与界面变化

- 后端默认模型列表、Codex 映射、已观测模型补充列表及 API Key 目录补全认识新 ID。
- 嵌入完整官方模型描述，包括工具能力、`model_messages` 和 `persistent_turn_budget`；这些是提供给客户端的目录信息，不用于服务器额外注入请求提示词。
- 离线目录 priority 与最新客户端顺序一致：6.3 Astra 排第一；实时目录的明确 priority、上下文及能力仍优先。不替换用户已选模型，不改账户测试默认模型。
- 前端白名单、预设映射与 OpenCode 配置增加新模型；OpenCode 仅生成普通固定推理档位，不把 persistent 当作普通 API effort。
- 内置默认 UA/version 从 0.174.0 升至 0.177.1，保留 Ubuntu/xterm/Codex TUI 指纹格式和已有有效版本展示。管理员显式覆盖及现有解析优先级不变。

升级代理的 UA 不会升级真实 Codex CLI；实际客户端仍应达到 0.177.0。已有账号模型映射或分组白名单若只允许旧型号，需要管理员自行放行新 ID；OAuth 是否已获得模型访问权仍以该账号实际目录与上游响应为准。

### 音频能力边界

官方 API Key 的原生 Responses 路由可依据已发布的 6.3 能力补上音频输入。OAuth 灰度账号及第三方兼容端点继续依据账号目录；不能只凭模型名称授予能力。Chat 转换路径不宣称支持原生音频。

新增音频能力的推导尊重实时目录明确给出的空列表、null、文本限定。账号快照增加 `input_modalities_declared` 标志，避免空能力列表经 JSON 存储后因 `omitempty` 丢失而被当成“没有提供信息”；目录合并也不以注册表的正面能力覆盖明确声明的空值。该字段存于现有 Extra 模型快照，不增加数据库列或迁移；既有图像能力策略不在本轮重写。

## 请求语义与实际逻辑改变

### 普通请求

- 新模型进入现有 GPT-6 规范化链：延续 fork 的显式 `none/minimal → low`，不为缺失 effort 自动填值；`ultra → xhigh` 对齐当前 Codex 的 multi-agent 推理值，不在代理中开启子代理。
- 移除现有 GPT-6 不支持的采样项，保留 HTTP、SSE、HTTP→WS、原生 WS ctx_pool/passthrough 的共同策略。
- 不改 `system/developer/instructions`；不替换客户端提示词，不删加密 compaction、控制项或有效 WS 历史锚点。
- 原生音频内容、视频引用和工具声明保持原结构转发；代理不下载录音、不解码媒体、不运行视频工具。
- 回归用例发现并修复普通 OAuth HTTP 的视频历史问题：旧清理器会删除 `video_read_call` / 回执等项的 `call_id`。现在把视频读取及元信息调用视为真实协议项，保留原始关联 ID，不套 function call 前缀或长度截断，也不凭 `id` 补造缺失的 `call_id`；对应引用保持一致。

### Persistent：区分客户端与公共 API

当前客户端的 `protocol/src/openai_models/reasoning_effort.rs` 将本地 Persistent 选项解析为出站 `effort: "disabled"`，并由客户端使用目录提供的任务预算。这个值不是 `none`，不能套用 `none → low`。

- OAuth 原生协议继续保留 `disabled`，包括 `configuration_update`；用量记录不再把这个已知值丢为空白。
- 目录同步认识 `persistent`，避免账号快照把该预设过滤掉。
- 公共 API 使用 `reasoning.experimental.persistent.deadline = "24h"`，并要求省略固定 effort、声明 clock 工具；代理保留调用方提供的这个对象，不代填 effort、工具或后台任务参数。
- 上游 API Key 账号及包含这类路由的混合组不展示 Codex 的 Persistent 预设，因为当前客户端会发送 `disabled`，不能当作公共 API 的上述参数。这里说的是上游账号类型，不是客户端访问 Sub2API 时使用的 Key。不是禁止显式公共 API persistent 请求，也不会把它偷偷转换成别的运行方式。
- 有分组推理限制时继续遵守已有策略；无法和数值上限比较的配置更新不会被任意映射成更低档位。

### 防止丢失信息的 Chat 降级

6.3 请求含原生音频/视频或公共 persistent 参数时，Responses→Chat 桥接在转换前识别这些字段。有调度器时要求另选 Responses 账号，不把该能力不匹配记成账号故障；无可重选条件的直接调用返回明确错误。不允许转换器丢弃这些字段后继续生成。

### 不自动改写的参数

官方 6.3 不支持 Pro mode、Ultrafast。不会主动注入这两项；分组仅强制 Ultrafast 时不会将 6.3 提升到该档，两种强制开关同时开启时按已有规则采用 Fast。

调用方显式发送的 `reasoning.mode: "pro"` 或 `service_tier: "ultrafast"` 不被本次偷偷降档；仍由现有管理员策略及上游校验决定结果。迁移这类请求时，调用方应删除 Pro mode，并将 tier 改为 Fast 或省略。

## 性能与验证边界

新增静态模型描述约 68 KiB，沿用一次性解析和有界目录缓存；不新增轮询、定时刷新、Redis 扫描、后台队列或自动余额请求。新增媒体识别只在 6.3 的 Chat 降级分支扫描已有 JSON，不解码 base64，也不复制媒体正文。

测试使用本地模拟上游，不请求真实付费模型。保持低编译并发，本任务的后端重编译与前端构建串行；观测到其他构建后，后续重型步骤等待可用内存恢复再启动。未改变现有请求大小、并发、超时、取消及有限错误排空策略，也不以此次适配承诺单连接可持续运行 24 小时。本次不新增 Files API 或替客户端执行视频读取；文件引用的有效性、账号访问权及媒体大小仍需满足实际上游和网关限制。

### 已完成验证

| 验证 | 结果 |
| --- | --- |
| `internal/pkg/openai`、`internal/service`、`internal/handler` 三包完整单测 | 27,232 项通过、11 项跳过，最终复跑 0 失败；计数包含子测试 |
| 受影响的目录、GPT-6.3、WS 双路径及身份用例 `-race` | 100 项通过，0 数据竞争报告 |
| 前端模型白名单、UseKeyModal、Codex 配置工具测试 | 69 项通过 |
| 前端类型检查、修改文件 ESLint | 通过 |
| 前端生产构建 | 通过，附带 i18n 3 项测试及广告扫描通过 |
| 后端 golangci-lint（单并发） | 通过，0 issues；2 GiB 软上限下过慢，停止该检查后以 3 GiB 预算复跑完成 |
| 后端 embed 发布构建 | 通过，`CGO_ENABLED=0`、`-trimpath`、`-s -w`、`BuildType=release` |
| 嵌入模型描述与客户端源 JSON 对照 | 一致 |
| `git diff --check` | 通过 |

11 项跳过为原有条件测试，包括需要外部数据库、真实 OpenAI API 或插件运行时的用例；本轮未调用真实模型或修改运行中的实例。首次广泛回归发现的视频 ID 丢失问题已修复，随后三包完整复跑通过。最后一次仅收窄了音频默认能力的快照检查范围，避免对其他模型重复解析账号快照，随后以相关 `-race` 用例复核。

### 媒体识别小测

预先构建输入 JSON，测量新增的 Chat 降级保护函数本身，不包含完整请求解析、网络或媒体处理。每组运行约 200ms：

| 输入规模 | 本机本次耗时 | 堆分配 |
| --- | --- | --- |
| 64 KiB | 0.109 ms/op | 0 B/op，0 allocs/op |
| 1 MiB | 3.30 ms/op | 0 B/op，0 allocs/op |
| 4 MiB | 6.88 ms/op | 0 B/op，0 allocs/op |

这不代表整个转发过程零内存占用；原始请求仍需遵守既有内存预算和大小限制。样本受本机并行活动影响，不作为延迟保证。

日志及验证产物位于 `/tmp/sub2api-gpt63-verify.Wzt0nJ`。验证二进制显示应用版本 `0.2.28`；未注入 Git commit 和构建日期，不是发布到 GitHub 或容器仓库的产物。前端构建保留了 Browserslist 数据陈旧、大 chunk 和 Node 弃用提示，退出码为 0；本轮未变更依赖。

## 最终状态

更改保留在当前工作区，分支为 `feat/gpt63-astra`，尚未 commit。`main` 和 `origin/main` 均仍指向 `a31837464fce974866be228a9c6ec9b4af1b5a24`；没有合 main、push、PR、部署或真实模型调用。
