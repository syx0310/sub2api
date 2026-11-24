# v0.2.25 / Codex 0.172.0 合并与适配报告

日期：2026-11-24，Asia/Shanghai。实施依据为同目录 `upstream-v0.2.25-codex172-merge-plan-2026-11-24.md`。

已完成实现与验证，保留在专用合并分支。代码合并提交为 `6d9ffeb96a72558b2aeedb8a5fe9c81bf56caea3`；VERSION-only 上游祖先合并提交为 `c3809426d64daca05ac2af13096f29ef0f6434bb`，后者没有额外代码树差异。

## 1. 范围与固定基线

- 分支：`merge/upstream-v0.2.25-codex172`，从 main `5da36c4ef666ca201bd33aa27c4cbbe7ec24c2c5` 创建。
- 已合入：v0.2.25 `348997267d756eab5729bb6b78a275a15d18796a`，包含 v0.2.24 的更新；再纳入仅修正 VERSION 的 `0f6671457132425d1b84f3d80536b53e02942424`。tag 自身 VERSION 为 0.2.24，本分支最终应用版本为 0.2.25，已运行发布二进制 `-version` 确认。
- 目标尚未进入原 main 的提交为 124 个，其中非 merge 76 个；解决 33 个文件的合并冲突，没有整文件使用 ours/theirs 覆盖自定义功能。
- 客户端已于本轮计划阶段 `pull --ff-only`：main `f64f003d985ae59e82b4c63b37fe8c494d203ce9`；稳定版 `rust-v0.172.0` 为 `3d86e43b075adeba2193ec5c22ac92f55afd82e6`。以下区分稳定版行为与 main-only 前向兼容，不将 main 的全部功能冒充稳定版。
- 不合回 main、不 push、不建 PR、不发布镜像、不部署；不改一键升级/回滚、安装脚本和更新源。
- 收尾核验 main 与 origin/main 仍为 `5da36c4ef`；两项固定上游提交均是本分支祖先。Dockerfile、.dockerignore、安装脚本、update_service 和 VersionBadge 相比原 main 没有改动。

## 2. 采用的上游更新

### 请求与账号安全

- 采用请求重复字段检查，覆盖 HTTP JSON/multipart、WS 首帧/后续帧及 session.update。在准入、模型映射、调度和计费前拒绝歧义；同名重复即使值相同也拒绝。保留 schema 自由键空间的精确大小写语义，不递归解析字符串正文或内嵌 turn metadata 来推断权限。
- gorilla/websocket 更新至 `v1.5.4-0.20240701034025-d67f41855da4`，纳入 masking key 随机源修复；不替换现有 WS 架构。
- OpenAI OAuth 刷新成功后采用有界、取消隔离的 CAS 保存。已经轮换成功的凭据不能因可选补全超时而丢失；并发重新授权/换代理/账号编辑仍按最新持久化状态处理。保留本地超时判断、母/影子账号边界和授权状态。
- 普通账号编辑接口采用上游 `AccountBillingSettingsUpdate`，补回本地显式 credits 授权指针；行锁内同时保护 credits 耗尽锁定、余额快照、授权恢复时间与上游分组同步字段。省略名称/备注不回写旧值。

### 转发、资源与 provider

- 采用请求根对象单次扫描、namespace 定位处理、schema/image-intent/cache-TTL 快速判定、审计预览优化，以及输出缓冲重建。保留本地 RequestBodyRef 所有权与预算，异步记录的小字符串独立持有，不保活完整大正文。
- Chat 转 Responses 的 input 在序列化后释放；后续转发/重试使用已经生成的独立正文，未删除其历史。
- 调度缓存不再展开 Groups/AccountGroups 的关系对象，仍保留分组 ID、成员优先级、代理、credits 和调度配置；兼容旧实例写入的缓存。
- 首输出前 408/容量错误可进入既有有限 failover；已有真实输出后不重放。alpha/search 工具级 403 不误处罚整个 OAuth 账号；Antigravity 单次裸 429 不沿号池逐个冷却。
- 采用 hosted 搜索来源输出、Claude Code ToolSearch 转换、Grok 搜索计费/多图校验、DeepSeek thinking、Kimi 动态工具、Gemini 工具结果修正，以及 Claude 5.5/TypeSafe 测试请求适配。均保留各 provider 的协议边界，不全局加提示词或新增工具权限。
- 新增 Exa 可选搜索 provider；保留 Tavily-Hikari、自定义 APIBaseURL、URL/SSRF 校验和配额回滚。未配置 Exa 不产生请求。

### 管理界面

- 账号 API Key 请求头可使用 `{{user_id}}`、`{{api_key_id}}`、`{{group_id}}`、`{{request_id}}`，含预览与脱敏诊断。只在管理员开启后生效；OAuth 不发送内部用户身份，后台探针/共享目录剥离用户作用域，WS 握手不使用逐请求 request_id。
- 上游分组名称/备注可手动同步；自动同步默认关闭，开启后复用既有 billing probe，不新增高频轮询。启用后可能覆盖账号名称/备注，保留显式开启边界。
- 采用用量窗口估算、运维模型平均 Token/s、模型 ID 复制、手动刷新风险提示、批量透传显式 opt-in、新用户默认平台限额等；估算不是上游 credits 余额。

## 3. 客户端适配及可感知逻辑变化

| 场景 | 本次最终行为 |
|---|---|
| 默认身份 | UA、version header、UI 同源更新到 `0.172.0`；管理员显式配置仍优先，最低兼容版本未提高。 |
| 容量/限流错误 | 不再把 `server_is_overloaded` / `slow_down` 无条件改成 `server_error`；保留实际错误码和合法 Retry-After，由客户端决定重试。 |
| compact 心跳已提交 200 后失败 | 发唯一的 `response.failed`，保留 type/code/param、允许的公开 misalignment 和真实 Retry-After；不把失败伪装为成功，不泄露任意错误扩展/敏感头。 |
| reasoning 记录 | requested effort 保留客户端的 `none`，effective effort 仍按既有模型/分组规则处理（包括本地 none→low）；不把原始选择与最终生效值混在一起。 |
| WS→HTTP bridge | 先记录每轮原始 requested effort，再由本地状态模型覆盖需要继承的情况；避免合并时漏记 high/xhigh。 |
| configuration_update | format-only 不清空 effort；明确 null/非法 effort 不猜回顶层旧值；compaction 后不越过摘要继承旧配置。 |
| IDE / proposed_plan | 识别原生 agent 外部上下文，保留结构、顺序与内容，不统一改成 user 文本。允许客户端合法的空 untrusted_content 和纯空白计划分块。 |
| 加密 SessionStart hook（main-only） | 窄识别无 call_id、MCP namespace/name、encrypted_content 数组；有大小限制，不放行普通孤立工具结果。不解密、不转文本、不补造调用。 |
| invalid_encrypted_content + hook | 不把含糊错误归因给同包 reasoning 后删历史重试；错误交给客户端。私有 connector metadata 授权仍独立，不因识别 hook 而放宽。 |
| 原生 compact schema | 6.2 compact 的 text.format/configuration_update schema 保留；没有统一删除 final-output schema。 |
| 输出精简协商头（main-only） | 放行已核实的两种头及其显式子集；不为旧客户端注入。未知排除项、超长或控制字符明确拒绝，不能省掉总 usage/最终历史。 |
| WS 连接复用 | 两种精简头的规范化值进入连接兼容键，与现有线程、凭据、身份变量隔离叠加；不放宽连接总上限。 |
| 目录修订提示（main-only） | HTTP/下游 WS 使用最终可见目录的本地 ETag；没有适用缓存即省略，不为握手拉目录。不转发单账号的目录 ETag；流内提示同样替换/剥离。 |
| 音频能力 | 不采用上游“OAuth 6.2 Sol 默认支持 audio”的猜测；必须有账号目录证据并走原生 Responses。转换成 Chat/Anthropic 时不谎报音频支持。 |
| 实时目录明确否定 | []/null/false 不被离线 descriptor 或旧同步快照补成支持，包含 API Key 标准 /models 转换路径。Spark 保持文本限制，多账号按安全能力交集。 |

协商头允许值：

```text
x-codex-exclude: tools,usage.attribution
x-codex-exclude-stream-fields: delta.sequence_number,reasoning.added.encrypted_content
```

容量码变化不是新增无限重试：0.172.0 的 overloaded/policy-capacity 属于服务端指示的重试策略，没有有效提示时可以结束；slow_down 使用客户端有界退避。旧客户端可能仍将原码视为致命，但代理不再伪造重试意图。

目录修订提示缓存是进程内最多 512 项，仅存 ETag，不存目录正文；按 API Key、分组及其更新时间、客户端版本、平台范围隔离，最长 300 秒且不超过组配置的最大缓存时长。推理/WS 握手只做本地查找；源目录继续使用原有可配置 60/300 秒策略和 singleflight。多实例未命中时省略提示，不新增共享缓存或后台拉取。

已重新比对本地 `codex_gpt62_sol.json`、`codex_gpt62_astra.json` 与稳定 0.172.0 的 models-manager/models.json，对应对象完全一致；本次未虚构模型、价格、上下文窗口或提示词模板。

客户端主要依据：

- `codex-api/src/sse/responses_error.rs`、`protocol/src/error.rs`、`http-client/src/retry_after.rs`：容量与重试语义。
- `context-fragments/src/additional_context.rs`、`core/src/session/approved_plan.rs`：外部上下文。
- `core/src/hook_runtime.rs`、`hooks/src/engine/mcp_runner.rs`：加密 hook 结构与 40,000 字节预算。
- `core/src/client.rs`、`codex-api/src/endpoint/responses_websocket.rs`：协商头及目录修订提示。
- 本地 client main 的 final schema、per-subagent tier、背压/pong、write error 后读终态变化只对照网关边界，不移植客户端内部功能或自动开启子代理 tier。

## 4. 明确保留的 fork 功能

- credits 管理员显式授权、历史正余额允许尝试调度、握手后复检、被动观测和耗尽后手动重新授权；不充值，不新增主动余额轮询。
- Pro/Spark 目录并集、账号/分组能力隔离、EU tier 边界、大目录单正文缓存、冻结 PricingAt 与计费时长分类。
- system/developer/instructions 本地策略、typed/opaque ID、previous_response_id 和 HTTP 完整历史边界、搜索历史兼容、ctx_pool/passthrough 的逐轮权限和计费。
- device 默认开，session/full 默认关；子代理 thread 独立、steer 审计、bare error 结束与释放、预热不生成、不重复计费。
- ingress 多 IP/CIDR 配置、Peer 展示、客户端 IP 原行为；不恢复 turn-state 长度列。
- Usage Token/s、首页 $/min 与 TPM 同行同频；未重做之前取消的并发统计性能专项。
- pN 版本比较、插件兼容、自有 CI、Docker 法务文档构建、现有依赖安全升级。
- 已删除的推广组件、README 赞助区和 partners 资源保持删除；不误删实例自己的支付/公告/返利功能。

## 5. 测试、性能与风险

验证目录：`/tmp/sub2api-v025-verify.9uRRnS`。Go 1.27.4 / Node 24.22.3；Go GOMAXPROCS=2、-p 1、-parallel 2、GOMEMLIMIT=1800MiB，前端单 worker，重型构建分批执行。

| 检查 | 结果 |
|---|---|
| 最终完整后端 unit | 32,005 项通过、42 项跳过、0 失败；含子用例，日志 `unit-final.jsonl`，未修改既有跳过条件。 |
| 前端完整测试 | 393 文件、3,256 项通过、0 失败，单 worker；日志 `frontend-unit-final.log`。 |
| 前端类型检查 / lint / 生产 build | 通过；build 同时重跑 vue-tsc 与 i18n，构建产物广告扫描通过。既有大 chunk 等提示保留。 |
| 去广告源文件检查 | 4 项通过。 |
| Go 模块完整性 | `go mod verify` 通过。 |
| 发布及部署静态检查 | release matrix 11 项、Docker runtime resources / Compose security / gateway env / simple-mode env 共 4 个脚本通过；没有部署。 |
| PostgreSQL 18 / Redis repository 集成 | 1,743 项通过、1 项既有跳过、0 失败，日志 `integration-repository-verified.jsonl`；覆盖 credits 编辑竞争、调用方事务提交/回滚及上游分组同步。 |
| WS / 协议层及 service 定向 race | 协议层 1,182 项、service 86 项，共 1,268 项通过，0 失败、无 race 告警；含本次客户端兼容、reasoning 继承、WS owner/preemption 等。 |
| Go 漏洞检查 | `govulncheck ./cmd/server` 完成，退出码 0，发现 0 个可达漏洞；见下方限定。 |
| CI Go 静态检查 | 与仓库 CI 相同构建标签范围的 golangci-lint 2.14.0 完成，0 issues；日志 `golangci-ci.log`。 |
| embed | CGO_ENABLED=0 / trimpath / release 构建通过，实际版本 0.2.25；web/server 的 unit+embed 测试 138 项通过。未运行或发布容器镜像。 |

首轮用于发现合并遗漏，不作为最终通过结果；旧容量码断言、桥接 requested effort、配置更新语义及新测试 fixture 已逐项处理。前端一次失败来自上游改为横排同步按钮后，旧测试仍要求 tooltip 带 self-start；更新为实际横排对齐断言，保留安全 URL、rel、目标与显示检查，随后全套通过。类型检查首次 1 GiB Node 堆上限不足，单独以 2 GiB 上限重跑及生产构建通过；没有降低断言或移除测试。

集成测试另补齐 NewAdminService 新增的 quota repository 参数，以及直接调用更新接口时显式修改名称所需的 SetName 标记；管理页实际调用已按上游新契约传入，未为了让测试通过恢复“省略 name 也回写旧值”。唯一跳过是既有 `TestConcurrencyCacheSuite/TestGetAccountsLoadBatch`。测试数据库容器由隔离 harness 创建和清理，未接触生产数据库。

### 性能实测

同一 Go 1.27.4 测试二进制、GOMAXPROCS=2、GOGC=50，对照测试中保留的 legacy 实现与新实现；每项两次 100 ms 微基准。不是对真实模型调用做压测，也不包含完整网关安全判重、调度或网络成本。

| 样例 | legacy | 新实现 |
|---|---|---|
| 1 MiB Responses 根扫描（含语法校验） | 3.86–7.88 ms；216 B / 3 allocs | 3.14–3.15 ms；216 B / 3 allocs |
| 同一已验证正文的扫描 | 仅在调用方已验证同一份字节时适用 | 0.434–0.579 ms；216 B / 3 allocs |
| 8 MiB namespace，无需改写 input | 23.37–26.07 ms；8,396,800 B / 1 alloc | 8.07–8.10 ms；0 B / 0 alloc |
| 8 MiB namespace，删除首项 namespace | 29.64–35.07 ms；25,190,720 B / 8 allocs | 15.96–16.43 ms；8,396,960 B / 4 allocs |

另以同一二进制独立进程、各 20 次执行 8 MiB 首项 namespace 改写，`/usr/bin/time -v` 最大 RSS 为 legacy 154,636 KiB、新实现 146,428 KiB。这是微基准进程峰值，包含运行时及样例构造，不能推导为生产请求的峰值或按比例缩减实例内存；时间样本也存在波动。

调度缓存 fixture 实测，1/10/100/241 个组的展开正文分别为 12,591 / 114,820 / 1,137,677 / 2,741,129 字节，缓存后为 1,345 / 2,329 / 12,412 / 28,627 字节。该样例刻意包含较大组描述，不能当成生产统一缩减比例；字段保留、成员优先级、旧格式读取及不改源对象有断言覆盖。

新增排除头校验有 512 字节预算，只处理有限已知项；目录修订提示查找 O(1)，更新最多遍历 512 项，不存正文、不访问上游。WS 协商不同可能增加连接分桶，但沿用原账号/全局连接上限。安全判重仍有 O(正文大小) 的 CPU/临时存储成本，以上优化不代表这一成本消失。

前端依赖审计未通过：当前锁文件未因本次合并变化，全量 pnpm audit 报告 3 critical / 34 high / 37 moderate / 4 low；`--prod` 报告 0 critical / 2 high / 12 moderate / 2 low。计数是工具告警，不能等同于已复现的可利用入口。critical 位于 Vitest/tinypool 工具链；生产 high 是既有 xlsx 0.18.5。代码中 xlsx 当前用于导出而非导入不可信文件，但不能因此宣称依赖已安全。没有擅自进行 Vitest/Vite 等跨主版本迁移；建议单独处理依赖升级/替换。审计原始输出保存在上述验证目录。

Go 模块级扫描命中 8 条已有依赖记录（OpenTelemetry、x/image、x/crypto），升级后的 gorilla/websocket 不在其中。随后生产入口源码调用链扫描正常完成，报告 0 个可达漏洞，并注明 1 条在已导入包、7 条在依赖模块，但没有检测到当前代码调用受影响函数。这是工具对当前构建的结论，不是不存在未知漏洞的保证。

使用 `-s -w` 的发布二进制扫描也打印了上述 8 条：已核对 govulncheck v1.8.0 的 `internal/vulncheck/binary.go:107`，对没有可提取符号的裁剪二进制会退回 go.mod 精度，并列出该模块已知受影响符号，不能将其当成 8 条实测调用链。随后仅移除 -s/-w，保持同一源码、CGO=0、embed、trimpath 及其他 ldflags，重链一份验证文件；保留符号的二进制扫描同样完成并返回 0 个可达漏洞。发布配置没有因此修改。日志分别为 `govulncheck-binary.log` 与 `govulncheck-symbols.log`。

源码扫描曾达到约 3.7 GiB RSS、另有约 1.5 GiB 进程换出内存，超过 1.8 GiB Go 软预算；为避免挤占本机资源准备停止时，它已自然完成（退出码 0，停止指令未命中进程），不是被中断后当成通过。没有同时叠加大型前端构建。

额外的 `golangci-lint --build-tags unit` 检查报告 99 条告警，全部在测试文件，包含既有代码及上游新增测试的非规范 header key 检查等；没有生产源文件告警。此命令比仓库 CI 多启用了 unit 标签，不能冒充 CI 结果。没有修改检查规则或批量屏蔽这些问题，CI 原命令结果单独列出。

验证没有调用真实付费模型，没有在真实浏览器里逐页人工验收，也不证明某个实际 OAuth 账号已获得音频、模型、tier 或私有 connector 授权。加密 hook 仅原样转发并保护历史，不能保证一个账号解密另一个账号生成的密文。

## 6. 容器构建缓存检查与磁盘处理

按用户追加要求只读检查 Docker，确认主要是持久构建缓存，而不是运行容器里积累的大量临时业务文件：

| 项目 | Docker 报告大小 |
|---|---:|
| BuildKit 构建缓存总计（163 项） | 12.92 GB |
| 其中非共享、可回收缓存 | 9.925 GB |
| 与镜像共享的构建内容 | 2.993 GB |
| sub2api Go 编译 cache mount | 1.325 GB |
| sub2api Go modules cache mount | 1.698 GB |
| sub2api pnpm store cache mount | 690.8 MB |
| 两份依赖安装层 | 各 763.6 MB |

来源对应 Dockerfile 第 33 行 pnpm cache mount、第 77/88 行 Go 模块 cache mount、第 89 行 Go 编译 cache mount。缓存刻意跨构建保留以加快下次构建；依赖安装层随锁文件/构建参数变化也会保留多个版本。这些构建阶段文件不会整体复制进最终运行镜像。

另有镜像总计 43.63 GB、工具报告可回收 13.52 GB；不能把镜像和构建缓存的数字直接相加当成实际可释放磁盘。既有容器可写层合计仅约 16.38 kB，数据卷不属于可随意删除的编译缓存。

已按用户明确授权执行宿主机 `go clean -cache`，清理的是 `/home/siyixuan/.cache/go-build` 的可重建编译缓存，原占用约 12 GiB；未删源码或 Go 模块下载缓存。文件系统回收逐步显现，之后可用空间曾恢复至约 9.6 GiB；测试会重新生成缓存。不承诺逻辑缓存大小等于物理空间释放量。

没有清理 Docker 构建缓存、历史镜像或既有数据卷，没有停止/删除既有业务容器。后续如要清理，应单独确认范围；本轮合并验证不需要因此修改 Dockerfile 或部署。

收尾抽样：根分区约 7.6 GiB 可用，内存约 4.1 GiB available；测试会重建宿主机编译缓存，因此与清理后瞬时值不同。原有六个运行容器仍在，验证临时数据库已清理。验证日志和本地构建文件留在上述 /tmp 目录，不进入 Git，也不是待发布镜像。
