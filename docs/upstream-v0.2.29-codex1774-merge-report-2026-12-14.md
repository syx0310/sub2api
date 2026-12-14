# v0.2.29 / Codex 0.177.4 合并报告（2026-12-14）

## 基线与范围

- 合并分支：`merge/upstream-v0.2.29-codex1774`，从本 fork 的 `main@b086ea1c444bbdaf17b42b64bf74cd772e1aa3a4` 建立。
- 合并目标：[v0.2.29](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.29)，实际提交 `b0d97176144fddc6e860a011bb43e10397650165`，不追随浮动 main。
- 与 v0.2.28 相比：23 个提交，88 个文件；与 fork 重叠 59 个文件，31 个冲突文件（后端 22，前端 6，README 3）。
- 客户端：[0.177.4](https://github.com/openai/codex/releases/tag/rust-v0.177.4) 对应 `50c90d2e9294930c2a5ee77eb106498f1e2a096e`，另核对客户端 main `8b7448bd1489ccff187abb4d59a35809f9fd020d`。未安装或替换用户的 CLI。
- 账号设置继续存入现有 Extra，本轮无 SQL 迁移或 Ent schema 修改。不创建 PR、不部署、不推送此次合并。

## 目录、身份及模型选择

- 内置 TUI 版本 `0.177.1 → 0.177.4`，同步默认 UA / version 头。保留管理员覆盖、版本自动同步优先级及 UI 有效版本信息。稳定版 0.177.3 已内置 GPT-6.3，0.177.4 不再让 composer predictions 自动继承来源轮次的特殊访问计划；本 fork 不替客户端造权限。
- 对照 [Codex 的推理档位解析](https://github.com/openai/codex/blob/50c90d2e9294930c2a5ee77eb106498f1e2a096e/codex-rs/protocol/src/openai_models/reasoning_effort.rs)：Persistent 在客户端是预设，在请求里是 `disabled`；6.3 Ultra 解析为 xhigh。客户端 main 新增的 /persistent、/goal、当前线程试用和默认模型选择不由网关模拟。服务器不强行更改客户端选定的模型。
- 沿用一份内嵌的 GPT-6.3 Astra 元数据、白名单、映射及 OpenCode 配置。保留 272k / 872k 的客户端目录窗口、完整 model_messages 和客户端预算。API 的总上下文 1,050,000 不用于改写 Codex 窗口。
- 显式日期后缀按 6.3 家族识别能力和回退价卡，转发保留固定版本名，不将日期填成 effort，也不在列表中猜测上游是否存在某个快照。账号实时目录、分组限制、Pro/Spark 并集及 60/300 秒可配置缓存不变。
- 仅补全目录时替换空值或与已知旧模板完全一致的 Astra instructions_template；自定义内容、其它字段和实际请求的 system/developer/instructions 保留。OAuth 及第三方音频需要目录证据，官方 API 原生 Responses 才能在缺少信息时按模型能力补齐；显式空声明仍优先。API Key 上游与混合路由不宣告 Codex 私有 Persistent 预设。

## 额度、重置卡与中转结算

- 仅 OpenAI OAuth 母账号可配置自动使用已有重置卡。总开关仍默认关；已开启但没有窗口字段的历史账号按 5h / 7d 双选，勾选窗口按各自阈值独立触发，至少保留一个。未选择窗口不因有卡而越过普通暂停。保留查询期间再次核对管理员配置、账号状态、周期与卡片幂等键，以及失败退避。
- 达到已启用窗口的用卡阈值时先停调并通知既有异步检查队列，即使没有额外 credits 授权也能触发重置检查。只检查、暂停或等待，不因重置卡可用而授予 credits 消费权。没有新增余额轮询、购买、自动充值或充值后处理。
- 未选窗口达到 100%：额外消费需管理员授权、有时间有效的正余额证据且无耗尽锁。正余额可来自历史快照，不假设仍有实账余额；更低的普通暂停阈值仍生效。保留手动恢复标记、母账号授权、被动更新及握手/后续请求准入。
- 新增 OpenAI API Key 自定义中转选项「忽略上游 default 档位降级」，配置键 `openai_ignore_default_service_tier_downgrade`，默认关闭。仅对自定义中转地址生效，开启时针对 default 回显保留最终出站档位；flex 仍降档，响应不会反向升档。官方 API 地址保持原逻辑。创建、编辑、批量、导入和同步路径纳入校验；地址变化时不静默沿用旧选择。缓存摘要补全该开关和两个用卡窗口标志。
- 账号冷却同时识别映射键和实际出站模型，透传以当前请求真正发送的模型记录。保持模型权限、计费模型、上游实际模型之间的区分。
- 采用 [GPT-6.3 Astra API 价卡](https://developers.openai.com/api/docs/models/gpt-6.3-astra) 的基础价格，保留独立回退价卡、Fast 2×、不启用 Ultrafast，以及逐轮冻结的计费时间。没有采用上游对 Terra / 6.2 / 6.3 的无条件订阅豁免。fork 将附加费作为显式运营配置：仍由账号及分组开关控制，6.1 Sol 原豁免不变。这不是宣称 [ChatGPT 登录的 Codex](https://help.openai.com/en/articles/20001415-chatgpt-rate-card-enterprise-token-based-pricing) 按 API 长上下文收费。

## 推理和请求转发

- `max` 默认按原值处理，仅明确列出的 GPT-5 旧型号及其对应变体归一为 xhigh；避免未来模型、供应商名称和自定义别名误降档。GPT-6 的显式 none/minimal 仍按 fork 策略转 low，不为缺少 effort 的请求新增该字段。
- 继续区分 Codex 的 `reasoning.effort=disabled` 与 [公开 Responses 的 Persistent](https://developers.openai.com/api/docs/guides/persistent-reasoning)。未配置上限时不互转，不补 clock、deadline、background，不新增轮询，也不承诺网关保持 24 小时连接。
- 分组有上限时，6.3 Persistent 按超过固定档位处理：deny 拒绝；downgrade 变为指定上限。支持顶层与 input 中的配置更新（包括公开 API 的续期对象），保留无关 experimental 设置、格式和工具。只匹配真正的控制项，已被替代的历史不因分组降档而重写。无法安全恢复公开续期时要求重发，不伪造续期。
- 客户端可能为缓存复用而保持顶层 low，把真正的本轮选择放入 configuration_update。沿用本地 WS 接受后才记忆的有界摘要、previous_response_id 隔离、压缩成功后重建基线和已接受 steer 的归因。WS 用原始别名匹配一次映射，用实际账号模型判断 Persistent。HTTP 覆盖原生、透传、Chat 路由和组合账号池；Compact 同号回退检查目标策略。已经提交 SSE 头时通过失败事件通知客户端，避免重复写 JSON。
- 原生 Clock/Video 调用与回执保留不透明 call_id，不做前缀转换、截断或凭 id 补造。代理不执行工具，不下载或解码媒体。涉及原生历史的 6.3 请求不得静默降级到丢失信息的 Chat；可重选时按请求能力换号，不惩罚账号。

## 与上游测试的差异及额外回归

- 把双方同名的 6.3 测试按主题合并。模板断言检验真实目录输出，不要求默认提示词注入；none/minimal 在最终出站时断言 low；非法型号、收费及能力以 fork 的既有边界为准。对未改动的原模型、第三方端点和管理配置保留回归用例。
- 完整回归发现两个问题：原生 / 透传的 6.3 还会泄漏顶层 logprobs；合并 max 标准化后，非 GPT-6 原有 ultra 用量字段可能为空。公共规范化已修复。用最终编译的测试二进制定向复查 184 个具名用例（含子项）通过，覆盖两种 WS 模式无上限及 high 上限、HTTP 续期及别名、旧档位、重置卡、区域端点、新中转开关。与完整检查有重叠，不累计为独立用例。
- 相比上游多做两项中转边界保护：后端和前端均将官方区域 API 主机视作官方地址；使用账号摘要结算时也能读到同一选择。只对 default 回显选择性覆盖，不把普通请求升档。
- 现有 fork 的设备指纹、分组缓存、并发观测、用量统计、入口及客户端 IP 分离、版本后缀比较、插件检查、去推广、Docker 法务文档及 workspace-write 模板未回退。未恢复 turn-state 长度记录，也未改动一键升级/回滚。

## 资源与性能边界

- Go 1.27.5 自动工具链，GOMAXPROCS=2，包并发 1。大编译、前端生产打包与 lint 分阶段执行，测试二进制运行时利用余量准备依赖。未清理用户缓存、镜像、容器或数据。
- 仍用已有的 WS 有界推理摘要和自动用卡通知队列。新增档位判断不引入独立轮询、Redis 全量扫描、额外持久化历史或媒体解码。策略降档需要改写请求体，并非整个请求无分配。
- 本机 200ms/组的 `BenchmarkGPT63ResponsesOnlyFeatures`：64 KiB 0.338 ms/op、1 MiB 5.77 ms/op、4 MiB 10.35 ms/op，均为 0 B/op 和 0 allocs/op。样本为预制 JSON，计时只覆盖 Chat 降级前的原生能力识别。它不包含正常 Responses 主路径、网络和构造样本，也不代表堆常驻量或生产延迟保证。

## 验证记录

- Go 1.27.5，`go mod verify` 通过。六个包的 unit 复跑退出 0：共 30,469 项通过，30 项条件跳过，0 失败（含子测试）。初次开发期运行在测试名称及接口正在变更时生成了旧入口，最终以重新编译后的完整运行结果为准。
- 跳过项包括独立 PostgreSQL 环境、真实 API、内容审核、插件及通知等原有条件测试。本轮未运行全仓 integration、未访问真实付费模型、未进行余额购买、重置卡兑换或实账核对。
- 前端使用 Node 24、Vitest 单 worker。关键集 31 文件 / 652 项通过；补齐官方区域地址后重跑相关 6 文件 / 321 项通过（两组重叠）；改动文件 ESLint、生产构建含 Vue 类型编译、i18n 自检 3 项及去广告扫描通过。保留已有的 Browserslist、Node 弃用及大 chunk 提示。
- 生产依赖审计仍有 2 high / 12 moderate / 2 low；两项 high 为已登记的 xlsx@0.18.5（GHSA-4r6h-8v6p-xvw6、GHSA-5pgg-2g8v-p4x9），仓库 CI 的例外校验通过，不宣称零漏洞。未改动 package.json 或前端锁文件。
- 部署脚本检查：Compose 安全、网关环境、简单模式环境、Docker 运行资源和 Caddy 缓存 / SSE 共五项通过。未运行 Docker 镜像构建或交付操作。
- 仓库 CI 的发布矩阵测试 13 项及 `release-images.sh` 语法检查通过；版本不一致的负例只使用测试数据，合并后的 VERSION 与 v0.2.29 一致。

| 后端包 | 通过 | 跳过 |
| --- | ---: | ---: |
| internal/pkg/openai | 163 | 0 |
| internal/pkg/apicompat | 878 | 0 |
| internal/service | 24,659 | 10 |
| internal/repository | 1,296 | 18 |
| internal/handler | 2,570 | 1 |
| internal/handler/admin | 903 | 1 |

### 并发、构建与检查

- `-race -tags unit` 相关用例 389 项通过（service 385、repository 2、handler 2），0 跳过，0 数据竞争报告。范围包括 GPT-6.3、双 WS 路径、配置继承、调度冷却、重置卡状态机、历史 credits、档位结算、调度缓存摘要及组合分组。race 运行关闭重复 vet，前述六包完整 unit 使用默认 vet。
- `codex_gpt63_astra.json` 与上游 v0.2.29 逐字节一致，与客户端 rust-v0.177.4 的 `codex-rs/models-manager/models.json` 中对应条目经 JSON 排序后完全一致。
- linux/amd64、`CGO_ENABLED=0`、`go build -tags embed -trimpath` 的带符号和 `-s -w` 两种 release 构建均通过。精简产物 `-version` 报告 Sub2API 0.2.29；本地验证未注入提交和构建时间。`go version -m` 确认 Go 1.27.5、x/net v0.64.0 和 x/crypto v0.60.0。
- 对带符号的构建运行 `govulncheck -mode=binary -scan=symbol`，扫描 149 个模块和标准库，未命中已知受影响符号。详细输出另列 OpenTelemetry 1.44.0 的包级 GO-2026-6974 和模块级 GO-2026-6975；保留提示，不将符号检查通过解释为依赖全部无风险。
- 后端全量 `golangci-lint 2.14.0 run --concurrency 1 --timeout 12m` 采用 CI 默认 build tags，退出 0，0 issues。`git diff --check` 通过，无未解决冲突。

## 最终状态

- 代码合并提交 `3959fc3b7ee88b4357e80a10b70f1fcb8acc80da`，已验证第一父提交为原 main `b086ea1c4`，第二父提交为 v0.2.29 `b0d971761`。相对原 main 修改 79 个文件，其中 25 个测试文件。此报告单独提交。
- 仅保留在本地分支 `merge/upstream-v0.2.29-codex1774`。本地 main 和 origin/main 仍为 `b086ea1c4`；未向上游或 fork 推送本次更改。
- 本机测试日志和构建产物暂存于 `/tmp/sub2api-029-verify.ztT2G613`，不纳入仓库；临时目录不保证长期保留。
