# v0.2.23、Codex 0.171.0 适配及去广告修改报告

日期：2026-11-20。工作分支：`merge/upstream-v0.2.23-codex171-noads`。

已完成实施及本地验证。成果保留在专用分支，未合回 main、未 push。

## 范围与基线

- 合并上游 `v0.2.23@5af9afb588c4b014b3df9db7d4073af1f8ae01b6`，同时补齐 VERSION 为 0.2.23。
- 基线 `main` / `origin/main` 为 `95855fd10715a6adfdcb4b4822f91ce43db13e2d`；本轮仅在专用分支实现，未合回 main、未 push、未开 PR。
- 客户端对照：稳定版 `rust-v0.171.0@ccf9be8cc458bd6b8336fe84d68d8893f2691a5e`；本地客户端 main 已在方案阶段快进到 `10ca17496f5c934b9cf4baacda95c4a785f95630`。
- 用户明确排除的一键升级/回滚、更新源防护、安装脚本均不修改。未发布镜像、未部署、未操作生产数据库。

## 1. 上游合入内容与实际逻辑变化

### 缓存用量与扣费

采用上游缓存统计和转换主体，贯穿 Anthropic 原生、Responses/Chat 转换、兼容供应商及最终 usage 记录：

- 保留 5m/1h cache creation 明细、总量及字段是否出现的语义。缓存晚到或局部更新不再把完整 prompt/total 计数覆盖为子集。
- 缓存创建总量大于已分类明细时，未分类差额进入默认创建桶；强制 TTL 配置覆盖完整创建量。
- 本地 OpenAI 30m/12h 写入桶独立保留，包括 typed Chat 的 `cache_write_tokens_details`。没有把两家供应商不同的 TTL 混成同一套桶。
- 计费与落库共用 token 分解；保留 frozen `PricingAt`、prewarm 和 cyber 补记逻辑。采用上游统一结算入口，移除重复旧路径。

行为影响：修复漏计后，某些新请求的缓存写入费用会高于旧错误结果；不回写历史账单、不修改管理员配置的售价。

### 渠道 Ultrafast 倍率

- 新增上游迁移 `252_channel_pricing_ultrafast_multiplier.sql`，为渠道模型价格增加可空倍率。
- 配置贯通数据库、管理 API、渠道 UI、resolver 和账号成本统计。
- 空值沿用模型默认；显式设置覆盖默认 Ultrafast 倍率，不改变 Standard/Fast/Flex，也不套用 free-Fast。
- 服务层拒绝 0、负数、NaN 和 Infinity；正常正小数可以使用。
- 保留本轮冻结计费时点以及 6.2 优惠时间边界，避免跨截止时刻预占与结算不一致。

### 流式稳定性和请求改写性能

- idle deadline 按最后一次上游读取续期；首输出前切换共用有限预算。
- keepalive 注释不等于模型输出；已输出正文/工具内容后不静默换号重放。
- 原生 Chat 在等待下一次上游读取前 flush，EOF 最终 flush；区分输出前失败和输出后中断。
- DeepSeek reasoning 占位和 Ollama reasoning 回填采用上游单遍 JSON 改写，保留异常位置回退。

### 6.2 目录、套餐和权限

- 本地 6.2 descriptor 与 Codex 0.171.0 及所检查 main 完全一致，继续使用该稳定客户端基线，不引入另一账号目录中的全局音频或 access-program 默认权限。
- 去掉自动合并产生的重复价格 JSON、重复模型/descriptor 声明；复用已有价格和别名 helper。前端采用上游公共 Sol/Astra 配置对象，保留本地模型边界。
- 修正旧离线条目与 6.2 的 priority 冲突，按稳定客户端排序：6.2 Sol、6.2 Astra、6.1 Terra、6.1 Sol、6 Astra、6 Sol、6 Luna；不覆盖实时/运营者明确 priority，也不改用户已经选择的模型。旧提示词快照内容保持不变。
- 缺少 `service_tiers` 时，OAuth Pro 200 可为 6.2 Sol、Pro 500 可为两模型提供套餐兜底。
- 明确的空/null/Fast-only 或格式异常的账号快照不被套餐覆盖；Enterprise/Edu 不由通用套餐标签推导授权。
- EU 限制同时用于目录和强制 tier 校验，避免目录展示 Ultrafast 而实际强制策略不允许。缺失与明确否定不是同一状态。
- 修复官方目录补全覆盖实时视觉能力的问题：明确的仅文本/空能力/false 不被默认图像能力覆盖；针对客户端不可为 null 的字段，把显式 null 转为 []/false，而不是擅自增加能力。Spark 既有只允许文本的规则保留。
- 不合入“6.2 OAuth 一律长上下文豁免”，保留本 fork 的计费边界和开关。

## 2. 客户端语义适配

### 默认身份

默认版本更新为 0.171.0：

```text
codex-tui/0.171.0 (Ubuntu 24.4.0; x86_64) xterm-256color (codex-tui; 0.171.0)
```

UA、version header 和既有生效版本展示继续同源。管理员显式覆盖和同步设置的优先级保留，不把最低兼容版本抬到默认版本。

### 缓存键与提示词、历史策略解耦

上游自动缓存键开关同时被旧提示词补充、历史裁剪和自动续接逻辑使用；直接扩大到 6.2 会带来未经请求的行为变化。本次拆开了缓存标识与历史策略：

- 已发布 GPT-6 模型可在 Chat/Messages 转换路径获得缺失缓存键补全。
- 不覆盖调用方已有缓存键，不扩展到普通 Responses/原生 WS 的普遍注入。
- 新增缓存键支持不会开启旧 Todo 提示词补充、滑动历史裁剪或自动 `previous_response_id` 续接；旧 GPT-5/6 Astra 的既有兼容范围保持。
- 完整转发回归覆盖两种 6.2 模型、OAuth/API Key：首轮保留调用方 instructions 与 30 条历史；API Key 后继轮即使缓存已有旧响应锚点，也不附加锚点，保留全部旧历史和本轮新增输入。缓存命中提示不等于允许代理用锚点替换历史。
- 维持 `none/minimal -> low`、多代理 `ultra -> xhigh`、system/developer/instructions、configuration_update、compaction 边界及每轮有效 effort 统计。

### 明确策略拒绝不因消息文本被重试

对照最新客户端的 statusless error 分类，对 `cyber_policy`、`bio_policy`、`misalignment_policy_violation`、`invalid_prompt` 使用精确的不可重试代码集合：

- 即使错误的通用 type 是 server_error/rate_limit_error，或 message 包含“请重试”“websocket unsupported”，也不把明确拒绝当成可切换账号或 SSE fallback 的错误。
- 既有错误帧、终态结算、连接清理继续保留；不把其他策略错误记为 cyber。
- 容量和配额错误不进入此内容/请求拒绝集合，沿用各自既有的有界处理。
- 保持错误 code/message/相关元数据的透传；回归覆盖 HTTP 流式和 HTTP→WS，原生 WS 继续复用公共分类与 bare-error 清理规则。
- HTTP 与 WS bridge 的裸错误合成共用公开元数据规则，保留 Retry-After、param、misalignment；不复制 Authorization/Cookie 等任意上游头，重试提示拒绝换行及超长值。

### 不扩大客户端授权或协议范围

- 不改写 ThreadContextIds 分配的 item/window/request 标识，不折叠子代理身份。
- 实时 `available_access_programs.daybreak_availability` 和未知字段保留，不向离线目录虚构 Daybreak 授权。
- 新客户端的私有 connector tool_result 受账号和目标地址授权约束；没有为代理放宽该授权，也没有取消自定义 provider 的内部 metadata 清理。
- 不启用此前暂缓的 zstd 请求体压缩。客户端 reqwest 压缩 feature 不能当作上游接受压缩请求体的证据。

## 3. 广告清理

- 删除 `ProxyAdBanner.vue` 和指向 `sub2api.io/proxyip` 的硬编码推广。
- 删除新增代理、新建账号、编辑账号三处渲染/import，删除中英文文案和测试 stub；保留代理选择和表单操作。
- 删除三种 README 的全部 sponsor 区域，共 29 个推广主体；完整主体/域名清单见同日期合并计划。
- 删除 `assets/partners` 下 41 份素材，3,183,090 字节，含已失去引用的旧赞助素材。
- 同时删除 Trendshift、Star History 和求 Star 文案，明确其属于项目宣传而非商业广告。
- 许可证、版权、法务文档、项目正常资源、实例自己的返利/优惠码/支付/公告和功能性外链均保留。

新增针对已识别推广标记的构建期防回归检查：覆盖前后端生产源码、静态资源、内置迁移、README 及前端构建产物；测试/audit 文档不作为广告内容误报。接入前端 CI 和 build，不增加运行时请求或扫描开销。未来上游引入的新推广主体仍需在合并审计中识别，并补充检查标记。

没有访问或删改生产数据库里的用户自定义首页/公告，没有重写 Git 历史。被删除源码和素材均可从 Git 恢复。清理作用于当前 fork 和新构建产物，不代表旧的已部署程序已自动更新。

## 4. 保留的其他本地能力

credits 显式授权、历史正余额尝试调度、被动观测及耗尽锁定、普通编辑防覆盖；catalog 60/300 秒可配置缓存及大目录缓存；Pro/Spark 合并；ctx_pool/passthrough、加密 compaction、HTTP 完整重放、steer 审计；device 默认开启与 session/full 默认关闭；ingress/IP CIDR 与 Peer 标签；移除 turn-state 长度记录；Usage Token/s、首页 $/min 与 TPM 同行；pN 版本和插件兼容；Docker 法务构建、自有 CI 及已完成的依赖安全升级。

没有重新设计 Key 并发接口或增加用户此前取消的专项并发压测。

## 5. 验证记录

验证目录：`/tmp/sub2api-v023-verify.ORuA4m`。Go 1.27.4、Node 24.22.3；低并发运行，前端 typecheck/build 与重型后端编译错峰。

| 验证 | 结果 |
|---|---|
| 最终完整后端 unit | 30,830 项通过、42 项跳过、0 失败；包含离线 priority 和最后的自动续接隔离修正，日志 `unit-verified.jsonl`。 |
| PostgreSQL 18 / Redis repository 集成 | 1,738 项通过、1 项跳过；新增倍率迁移、旧值保留、重复迁移、创建/更新/清空与失败回滚均通过。 |
| 迁移静态测试 | 54 项通过。 |
| Node 24 前端完整测试 | 392 个文件、3,198 项通过；单 worker。 |
| 前端类型 / lint / build | 全部通过；生产构建通过广告残留扫描。存在既有的大 chunk、Browserslist 数据陈旧及工具弃用提示。 |
| 去广告防回归 | 4 项通过，含业务功能外链不误报及 Docker 前端阶段不含根 README 的构建场景。 |
| 发布/部署静态辅助检查 | 11 项 release matrix 测试通过；Docker runtime resources、Compose security/gateway/simple-mode 检查通过，未部署服务。 |
| 定向 race | service 流式 idle/WS/错误清理等 114 项，以及 WS relay/API 转换/OpenAI 工具层 1,032 项通过，共 1,146 项，无 race 告警。 |
| Go 依赖完整性 | `go mod verify` 通过；本次未改依赖锁文件。 |
| Go 静态检查 | 最终续接修正后重跑 golangci-lint 2.14.0，通过，0 issues。 |
| embed 构建及测试 | `CGO_ENABLED=0` release 二进制构建通过，web/server 的 113 项测试通过。未覆盖 `main.Version`，实际从仓库 VERSION 读取到 0.2.23。 |

已确认的测试适配：上游新增 Chat 流式用量用例需要显式请求 `stream_options.include_usage=true`，直接调用内部方法时补齐本地参数；保留所有用量/计费断言，不改回“未请求也输出 usage”的旧行为。

Go 数量包含子用例；跳过不计入通过。repository 集成唯一跳过项为仓库既有的 `TestConcurrencyCacheSuite/TestGetAccountsLoadBatch`，源码已有 CI 返回值不稳定的 TODO；本轮未改其跳过条件，也未扩展此前取消的并发接口专项检查。

收尾复测曾出现一次既有 `TestGeminiTextDeltaIncrementalAllocationsStayLinear` 断言失败（113 次、阈值 100），相关实现及测试均与原 main 一致。使用同一个已编译测试二进制，在独立进程重复 20 次全部通过。该测试读取进程级分配计数，现象与同进程后台任务干扰相符，但未确证唯一原因；未调整断言阈值。失败日志保留在 `unit-final-continuation.jsonl`，隔离复测记录为 `gemini-alloc-isolated.log`。待静态检查和构建结束后，完全串行重跑完整后端测试，最终 30,830 项通过、42 项跳过、零失败，记录在 `unit-verified.jsonl`。

## 6. 限制与交接

- 未调用真实付费模型；本地 mock/测试不能证明实际 OAuth 账号当前获得某项模型、tier 或服务端压缩授权。前端完成组件测试及生产构建，未在真实浏览器或已部署实例逐页人工验收。
- 现有 6.1 Sol 长上下文 helper 仍以凭据类型和模型判断，缺少可靠的本轮“套餐内/credits”结算来源。本次没有把这一限制扩大到 6.2，也没有凭余额快照推断付款来源或改写历史账单。
- 一键升级/回滚及更新源风险按用户明确要求不处理，相关文件保持原状。
- 代码合并提交 `57fbaed91`；去广告提交 `e429f2d9f`；上游 VERSION 修正祖先合并 `b3707f7d4`。最后一次祖先合并没有改变代码树，仅纳入 `2af3f1e15`，减少后续合并的 VERSION 冲突。
- 收尾续接隔离修正提交 `59e073339`，同时增加模型切换后旧锚点不影响完整历史的回归断言。
- 验证二进制：`/tmp/sub2api-v023-verify.ORuA4m/sub2api`，显示 `Sub2API 0.2.23 (commit: 59e073339168d66301fa6c1272ba92d9e00c1dbe, built: 2026-11-20)`；仅执行过 `-version`，未启动为服务或部署。
- 二进制 SHA-256：`de03c66350f1474df35fba7ce59a55e7b4b43ddc3561b84510ebce2683cd623e`。日志与构建产物留在上述临时目录，未提交到 Git。
- 测试使用的临时数据库容器已清理；原有六个容器未被本轮停止、替换或删除。
- 源码及计划/报告提交到 `merge/upstream-v0.2.23-codex171-noads`；交接时 tracked 工作区干净，无未完成的 merge。`main` / `origin/main` 仍为 `95855fd10715a6adfdcb4b4822f91ce43db13e2d`，GitHub 自有仓库的 main 亦已只读核对，未 push、未开 PR。
