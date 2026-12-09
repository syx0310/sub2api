# v0.2.28 / Codex 0.174 合并与适配报告

日期：2026-12-09，Asia/Shanghai。已按批准的 [合并方案](upstream-v0.2.28-codex174-merge-plan-2026-12-08.md) 完成本轮实现与验证。失败的中间运行、跳过及未执行项目不计为通过。

## 1. 范围与基线

- 工作分支：`merge/upstream-v0.2.28-codex174`。
- 原 main / origin/main：`a31837464fce974866be228a9c6ec9b4af1b5a24`，0.2.27。
- 固定上游 tag：`v0.2.28`，实际 commit `aa5d53fe81509314f371d53e3b3aa6495ac88b00`。完整合并 release，不只摘取其标题对应的提交，也不追入 release 后的 main。
- 客户端参考：上轮已拉取的 `/home/siyixuan/codes/codex` main `39d657f50782ac62b8c65734fd575ce28d92e23e`；稳定版 `rust-v0.174.0` 为 `2d42293d1d32079068f1e4ed8aa70fdbf146ec01`。未修改客户端工作区。
- 本轮不合回 main、不 push、不建 PR、不部署、不构建 Docker，也不调用真实模型或支付/充值接口。

## 2. 上游主要更新及实际行为

| 更新 | 合入后行为与注意事项 |
|---|---|
| Composite 跨平台池 | 合入完整选号、渠道、配额、协议转换与最终修正链；按实际选中平台执行逐次准入和计费，不把候选平台的凭据发给其他 provider。已有组合分组的可选账号范围可能扩大。 |
| Ollama Cloud | 新独立平台、Legacy 5h/7d 与 Credits 月度模式、模型白名单、默认目录、账号表单、监控和用量。旧 OpenAI 兼容账号不自动改平台。 |
| Ollama 定价门禁 | 保存和请求阶段检查模型定价；带 tag 的名称只采用明确匹配。保留本地显式零价与无法定价的区分，不把零价误判为缺价。 |
| Codex zstd | OAuth / Setup Token 每账号 `codex_request_compression` 默认关闭；只压缩官方 Codex HTTP Responses 的最终正文，不覆盖 compact 子路径、WS 帧、插件已接管请求或其他主机。 |
| 通用 gzip | `gateway.upstream_gzip_request_hosts` 默认空；仅白名单主机、可重放 JSON、16 KiB～64 MiB、未压缩/未签名且节省至少 10% 时压缩；编码最多 4 个并行。 |
| WS 大帧路由 | bridge 阈值默认 0：已知握手限额减 1 MiB，否则 15 MiB；显式配置仍作为 cap。客户端本地默认 64 MiB 读上限未提高。 |
| WS 用户槽等待 | 有界排队最多 60 秒；保留取消、超时、队列满时的释放路径。等待不持有账号并发槽和本轮计费预占。 |
| WS 续接 | 未命中归属的 parent 明确失败；有完整本地历史时才允许安全重放/换号。不因为 window 改变而删除客户端显式 parent。 |
| 容量错误 | 上游等待建议超过 8 秒时，普通账号不截短等待后再立即重发；采用上游换号及 pool-mode 处理，同时保留服务器原始错误和重试提示。 |
| SSE | 增加 reader panic 恢复、终态后不撤销成功、错误 Content-Type 兼容、出字后失败观测。保留部分用量结算与本地裸 error 有界释放。 |
| 熔断和诊断 | 断流熔断按 account+proxy 隔离；无账号诊断使用 5 秒、1024 项本地缓存及 singleflight。 |
| 大请求优化 | 复用流式 canonical hash、零拷贝视图和单次字段扫描；保留本地额外正文预算、原始 ID/数字及客户端配置更新语义。 |
| Codex 目录 | 上游目录不可用时可回退本地描述；仍执行允许列表、可服务模型交集和 pinned 策略。`format=codex` 使用生效身份版本，目录与最终 ETag 使用同一版本。 |
| Chat→Anthropic | API-key 转换路径默认顶层 ephemeral；显式对象覆盖、null/false 关闭。不延伸到 OAuth/Bedrock/Vertex，也不保证每次更省钱。 |
| Gemini Responses | 支持经 Gemini 原生协议转换的 Responses、历史恢复、搜索 grounding/引用；不是声称 Gemini 原生支持 OpenAI 协议。 |
| Gemini / Vertex | 合入工具结果顺序、错误、PDF、签名和终止原因修正；不跨 provider 使用私有加密历史。 |
| GPT Image 2.6 | generations 的 images/image、mask、markup 与审计；edits 仅在明确 404/405 的端点不支持情况下回退。 |
| 内联图片审计 | 文本审计视图跳过符合 base64 和文件头尾条件的图片数据，保留 URI 头、普通文字、SVG及真实转发正文。不是完整图片内容安全验证。 |
| 其他 provider | Antigravity token 绑定额度缓存与 429 等待；GLM 低 effort、MiniMax M4 定价/effort、Grok context-window 错误修正。 |
| 管理与 UI | Simple 分组隔离默认关闭；用户 last_used 查询、代理 IP/host 搜索、列表排序/移动布局；CC-Switch 支持选择 HTTP/WS。 |
| 支付/通知 | 已验签且确认支付的过期订单可幂等补记；查单失败保留 pending 的缓冲期；余额重新下穿时可再次通知。不涉及自动充值。 |
| Key 与依赖 | 自定义 Key 冲突错误统一；vue-i18n 与 message-compiler 固定 11.4.25，DOMPurify 保留 3.5.1。 |

## 3. 本轮额外适配：原逻辑 → 新逻辑

### 3.1 续接、子代理与错误协议

1. **API-key bridge 的跨连接 parent**：上游允许“同账号绑定 + store 开启”的首帧，但后面的 HTTP 构建仍会去掉 parent。现在账号绑定不再被当作完整历史证明；无本地回放链时返回 `previous_response_not_found`，要求客户端完整重发，不 POST 丢失 parent 的增量正文。Grok 专用恢复保持独立。
2. **失效续接**：已透传 `previous_response_not_found` 的原生 ctx_pool 回合结束并废弃连接，由客户端重连/完整重发；不恢复上游的代理自动删除 parent 重试。测试区分“同连接确有完整历史”的安全换号与“新连接只有账号绑定”的不安全重放。
3. **逐请求 metadata**：握手头仅首轮补缺。后续不继承前轮 window/turn/compaction 标记；显式 parent、typed/opaque ID、compaction 和 Guardian 密文保持不删。
4. **ExternalMessage**：复用公共工具续接判定，保留 agent/Guardian 原生输入及上游新增的 Codex App 三种已知 standalone 输入；普通孤儿工具结果仍不能靠一个 name 绕过校验，缺 namespace、非法 call_id 和重复关键字段不获得豁免。
5. **容量事件**：不采用 `server_is_overloaded / slow_down → server_error` 或剥除 retry advice 的改写。稳定 Codex 0.174 将这些归入 ServerDirected，应继续看到服务器 deadline。网关内部换号与合成耗尽错误是另一层规则。
6. **空结果**：普通生成的无产物 reasoning-only completed 可识别为空；prewarm、compaction/memory 意图、有效 reasoning 密文、已有语义输出不得因此隐式重复生成。panic 日志仅记录类型和栈，不输出可能含正文的 panic 值。

### 3.2 与客户端源码对齐

- 内置默认版本 **0.173.0 → 0.174.0**，保留 TUI UA 外形、管理员覆盖和 UI 生效版本展示。
- `configuration_update` 中最后生效的 effort 优先于顶层基线，扫描优化、用量和请求归因不能把它覆盖回顶层 low。保留 GPT none/minimal→low 的本地策略，不统一加 prompt。
- main/alpha 的 Guardian 加密 MCP 回放使用顶层 deferred namespace；实际 `defer_loading` 在内部工具项上。现在不将该声明下沉到 `additional_tools`，不把空激活列表变成可执行工具，也不转换密文参数/自动补 call_id。该前向兼容不自动启用客户端尚未默认开放的能力。
- 完整 HTTP transform 回归另外发现旧的 call_id 前缀规范化仍会改动加密调用。现在这类原始调用、配对输出和引用保留同一 ID，并纳入失效密文的禁止清理重试范围；普通未加密调用的既有兼容规则不顺带改变。
- `stream_options`、排除回显、总 usage 与 attribution、独立子代理 tier、空权限消息等沿用本地实现；不因身份版本升级扩大模型能力。
- 稳定 0.173、0.174 与参考 main 的模型目录内容未变。本轮没有新增猜测的 GPT-6.2 型号、价格、上下文或音视频能力。

### 3.3 内存和缓存

**压缩**：长度未知或超 64 MiB 不做可选压缩；读取只允许声明长度加 1 字节，防止 GetBody 无界读。zstd 限制编码槽与 encoder 并发/窗口；gzip、zstd 都在分配前申请已有共享正文预算。预算不足时保留原 JSON、跳过可选压缩，不误报账号故障或换号。压缩结束后按实际压缩长度持有 GetBody 正文，不保留原始大小的备用缓冲；临时副本及时释放，最终表示仍由请求预算覆盖。限槽不是全实例 RSS 上限；关闭原有共享预算时也不能宣称总内存被严格限制。

**WS 握手限额**：最多 4096 个账号条目、24 小时有效期、定期清理及关闭释放；平台、账号类型、绑定代理 ID 或凭据/endpoint 配置变化后不复用旧限额。仅被动额度观测改变 UpdatedAt 不会令限额缓存失效。这里只保存配置摘要，不缓存原始密钥。

**Gemini 历史**：上游 store 默认 true、Redis TTL 24 小时、单项 4 MiB、写入最多 5 秒；store=false 不保存。补充以下限制：

- 没有已认证 owner 的状态不保存、不开放读取。同用户不同 Key 可复用，但分组及路由平台必须匹配；当前请求仍走正常授权/调度。
- 本地 fallback 最多 256 项且正文总计不超过 **64 MiB**，替换/驱逐计入字节数；主动过期清理，应用关闭停止 timer 并清空。
- 序列化前估算并申请临时预算，读取后按实际 payload 大小保留预算，不对每个小状态长期预留固定的大块容量。
- 保留客户端工具名/ID/namespace 和 grounding annotations。OpenAI 私有 compaction、密文调用、Guardian context 和 WS prewarm 不能转成普通 Gemini 生成请求。
- Redis 故障、过期或容量限制后，续接明确失败，不删除 parent 继续生成。缓存失败不会把已经成功的生成改为失败，但没有可用状态时不能保证后续恢复。

上游选择在 terminal event flush 前持久化，避免紧接的续轮读不到状态；Redis 慢时这一步可能增加最多约 5 秒的尾部延迟。该等待和 24 小时累计历史存储是新路径的成本，不能当作无成本缓存。

Redis 的 24 小时存储是每个 response 的累计历史，不是每个会话仅一份；可能增加存储和备份体积。本地 64 MiB 限制不等于 Redis 的全局空间限制。

**JSON 校验**：已校验标记从布尔值改为正文摘要；改写后的字节不能借旧标记跳过检查。代价是摘要扫描，避免额外保留一份大正文。

**审计图片**：保留上游“只验证 framing”的行为边界，改为有界流式 base64 解码，避免复制整张图片；支持 JSON 转义 slash 和混合大小写。伪造合法头尾仍可能被过滤，测试明确记录这一限制，不把它描述成完整图片解码或图片审计。

### 3.4 其他衔接修正

- 本地图片输入显式声明扩展至新 Ollama Cloud 平台；不是根据模型名推断图片/音频能力。
- 本地目录 fallback 不输出账号无法服务的配置名称，也不在没有账号时凭默认目录伪装可服务。
- fallback 复用已有 512 项/单正文 1 MiB 的目录缓存及 singleflight，采用 5 秒短缓存（包括空结果）；分组配置和生效身份版本纳入键。账号配置变化最多有这 5 秒的目录滞后，实际请求权限/调度仍即时检查；没有新增一套无界目录注册表。
- DeepSeek/Kimi/Ollama 无状态字段及无法无损转换的输入，均明确写出已提交的 400 错误，不能留下默认 200 或后续追加 SSE 错误污染 JSON。
- cyber 用量保留本轮 API Key / PricingAt / body bytes，并兼容共享 gateway 的冻结定价时刻；原始 model 与真实上游 model 分开记录。
- 继续区分已知零价和缺失价格，Composite 估算取可用候选的保守费用，不因零价误触发缺价逻辑。

## 4. 本地功能保留清单

保留 system/developer/instructions 策略、device 默认开启/session/full 默认关闭、workspace-write 网络配置；credits 手动授权/耗尽锁定/历史正余额试调度/被动观测/握手及重试检查，不增加主动频繁轮询或自动充值。

保留模型目录 60/300 秒可配置 TTL、OAuth 单份正文上限、Pro/Spark 并集、Key/group/version/platform 隔离 ETag 和长 WS 刷新；保留 per-turn 计费快照、accepted steer 多输入审计、裸 error 有界释放。

保留入口 Peer 与多 IP/CIDR 配置、入口校验默认关闭及旧客户端 IP 解析；不恢复 turn-state 长度记录。保留 Usage Token/s、$/min 与 TPM 同行同频、pN 版本比较/插件兼容、去赞助商广告、Docker 法务文档和 fork CI。不增加 misalignment 脱敏，不处理一键升级/回滚，也不重做已取消的 Key 并发性能专项。

## 5. 数据库与验证

新增上游生产迁移为 **243_ollama_cloud_channel_monitor_provider.sql**，扩展两张监控表的 provider CHECK，不恢复 242 已删除的平台约束。增加隔离 PostgreSQL 的首次/重复执行测试；未操作运行中实例的数据库。

日志目录：`/tmp/sub2api-v028-verify.sYYz7Q`。首轮失败、构建失败及未执行项目均不计为通过。

| 检查 | 当前结果 |
|---|---|
| 前端全量 unit | 400 文件、3,376 项通过 |
| 前端 typecheck / lint | 通过 |
| 前端生产构建 | 通过，额外 locale 3 项通过；保留既有大 chunk 提示 |
| 去广告 | 源文件检查 4 项与生产产物检查通过 |
| release/deploy 静态 | Python 13 项，runtime / Compose security / Gateway env / simple-mode env 均通过 |
| 后端全量 unit | 33,895 通过、42 跳过、63 个包通过 |
| 最后定向复测 | 6 包、466 项通过；覆盖最后压缩压力降级、限额摘要、fallback 缓存、Guardian 等改动 |
| PostgreSQL / Redis integration | 1,805 通过、1 跳过；包括迁移 243 与 credits 并发编辑，隔离容器已回收 |
| Wire / Go 模块完整性 | 已重新生成，go mod verify 通过 |
| 定向 race | 5 包、304 项通过，无数据竞争报告；含缓存、credits、用户槽、内存预算与 steer 等 |
| 最后配置键边界 race | 24 项通过，包含账号类型/代理变更、限额过期和 16 MiB WS/HTTP bridge 路由 |
| unit + embed | web/server 两包、138 项通过 |
| 发布形态构建 | CGO_ENABLED=0、embed、trimpath、`-s -w` 构建通过；`-version` 为 0.2.28 |
| Go 漏洞扫描 | 同源码/标签/CGO 设置的保留符号二进制，binary/symbol 扫描退出 0；未匹配已知漏洞符号 |
| 后端静态分析 | 与 CI 相同的默认构建标签范围，最终 0 issues；`backend-lint-verified.log` |

依赖审计没有被描述为“全部清零”：production 扫描为 high 2、moderate 12、low 2；两项 high 来自既有 xlsx，其他涉及 mermaid/uuid/yaml/colord/katex。全量含开发依赖为 critical 4、high 37、moderate 41、low 4。当前 vue-i18n 11.4.25 与 DOMPurify 3.5.1 未出现在这些告警中；锁文件差异仅 i18n 链，未擅自迁移其他工具和依赖。详见 `audit-prod.json` / `audit-all.json`，告警数量会随公告库变化。

Go 保留提示：GO-2026-6974（OpenTelemetry 包级）、GO-2026-6975（OpenTelemetry 模块级）、GO-2026-5932（x/crypto 模块级）。符号扫描未匹配到对应调用，不代表动态行为或未知漏洞已获安全证明。扫描使用未剥离符号的同配置二进制，没有把 stripped binary 的模块级结果当作符号级结果，也没有运行高内存源码调用图扫描。

构建产物只用于本地验证；未注入最终 Git commit 和构建日期，`-version` 中这两项为 unknown，未发布或部署。

Go 数量按 `go test -json` 的具名 pass/skip 事件统计（包括父测试与子测试）；不同轮次存在覆盖重叠，不把它们相加当作独立用例总数。unit 跳过包括依赖独立环境或显式开启的外部/插件检查；integration 唯一跳过为既有 `TestConcurrencyCacheSuite/TestGetAccountsLoadBatch`。没有做真实上游模型、真实支付或生产规模压测。

资源限制：重编译任务串行，Go 包并发 1 / GOMAXPROCS=2，前端单 worker；未清理用户缓存、Docker 镜像、容器或数据。本地 mock/隔离服务验证不等价于真实 OpenAI、Gemini、Ollama 或支付端到端验证。

### 资源样本

200 ms 单轮基准、GOMAXPROCS=2，输入为重复 ASCII 的高可压缩合成 JSON；不代表真实长历史/图片的压缩率或生产吞吐。`B/op` 是每次累计分配，不是常驻内存。下表采用最后一次直接运行已编译测试二进制的结果（`bench-runtime.log`）。

| 请求量级 | zstd 时间 / 分配 / allocs | 最终压缩正文 | canonical hash 时间 / 分配 |
|---|---|---|---|
| 64 KiB | 0.069 ms / 149,379 B / 22 | 68 B | 0.328 ms / 352 B，5 allocs |
| 1 MiB | 1.284 ms / 2,126,988 B / 22 | 181 B | 2.331 ms / 352 B，5 allocs |
| 4 MiB | 6.268 ms / 8,406,915 B / 22 | 517 B | 20.490 ms / 352 B，5 allocs |

压缩后的 GetBody 缓冲按这份实际出站正文长度分配；原请求本身仍按已有生命周期持有，编码临时副本和目的缓冲在函数结束前退还预算。上表不含长期共享 encoder、Go 分配器及 HTTP 传输自身的全部开销。

4 MiB framing 样本（约 5.33 MiB base64）的审计解码检查为 38.33 ms、2,440 B/op、4 allocs；它测的是有界格式头尾检查，不是完整图片解码或最终审计模型耗时。

大请求 bridge 仍包含完整 JSON 转换/回放构造，不能用单个 canonical hash 的低分配概括全链路。16 MiB bridge 用例在补充 race 中曾超过测试自身的 10 秒等待；测试等待改为 30 秒，生产超时未改，失败运行不计为通过。

`go test -bench` 整条命令含链接/工具进程的最大 RSS 约 1.54 GiB，不能当作该请求运行时峰值；race 整条编译+测试命令的最大 RSS 约 3.86 GiB。race 编译峰值时机器可用内存约 0.9 GiB，随后恢复，没有 OOM；不把 `GOMEMLIMIT` 当作进程硬内存上限。

单独运行已编译的基准二进制，最大 RSS 为 **103,552 KiB，约 101 MiB**，包括测试数据、共享 encoder、Go 运行时和基准自身，不是单个请求额外占用量。本机不是独占压测环境：首轮 4 MiB zstd 为 4.14 ms，复跑为 6.27 ms；以分配/持有边界作为可重复验收点，不以这些单次耗时承诺生产延迟。

## 6. 最终状态

实现和报告保留在 `merge/upstream-v0.2.28-codex174`。main / origin/main 仍为 `a31837464fce974866be228a9c6ec9b4af1b5a24`；本轮没有 push、创建 PR 或操作部署。

代码合并提交为 **`fbaa3ec8a2896cae0605a2406b6c4ce4f956427e`**，两个父提交分别是上述 fork main 与上游 `aa5d53fe81509314f371d53e3b3aa6495ac88b00`；已验证 v0.2.28 是该合并提交的祖先。后续仅用文档提交补齐此准确标识，应用代码不再变化。

解决 28 个文本冲突，并检查自动合并后的运行态字段、协议转换、计费快照、模型目录及资源生命周期衔接。`git diff --check` 通过，未留下冲突标记。所有本轮新建的 PostgreSQL/Redis 测试容器已回收，既有用户容器未修改；日志和验证产物留在上述 `/tmp` 目录，不加入仓库。
