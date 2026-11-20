# v0.2.23 / Codex 0.171.0 合并、客户端适配与去广告计划

核查日期：2026-11-20。用户已批准实施，但明确排除一键升级/回滚及更新源防护；第 4.5 节仅保留为审计记录，不实施。实际执行与验证结果以同日期修改报告为准。

下文仓库状态及“尚未执行”的描述为制定方案时的快照，保留用于对照；不代表实施完成后的分支或验证状态。

## 1. 已完成的仓库操作与固定基线

- 现有成果分支 `merge/upstream-v0.2.22-gpt62` 已 fast-forward 合并到本地 `main`，并推送到自己的 `syx0310/sub2api`。
- 本地 `main`、`origin/main` 及 GitHub 实际 `refs/heads/main` 均为 `95855fd10715a6adfdcb4b4822f91ce43db13e2d`。
- 原工作区干净；已有代码和报告已经提交，没有制造空提交。当前仍在 `main`。
- 上游只 fetch/read，没有推送、PR、发版、镜像发布、部署或生产数据库操作。
- Codex 客户端仓库 `/home/siyixuan/codes/codex` 已从 `b8f6787e95a5006d91bc712f59d72af32ef9b205` 快进到最新拉取的 `main`：`10ca17496f5c934b9cf4baacda95c4a785f95630`，增加 176 个提交，工作区干净。

| 对象 | 核查结果 | 本次采用方式 |
|---|---|---|
| sub2api 最新稳定 release | `v0.2.23`，2026-11-18 11:51:33 北京时间发布 | 固定 tag，而非直接合并持续变化的 main |
| 上游 tag commit | `5af9afb588c4b014b3df9db7d4073af1f8ae01b6` | 合并基线 |
| 上游 main | `2af3f1e15c98c893a89255a037f551046883b8c0` | 相比 tag 仅补 `backend/cmd/server/VERSION` 为 0.2.23；单独纳入此版本号修正 |
| Codex 最新稳定 release | `rust-v0.171.0`，2026-11-20 08:44:47 北京时间发布 | 默认身份版本与稳定客户端兼容基线 |
| Codex release commit | `ccf9be8cc458bd6b8336fe84d68d8893f2691a5e` | 与最新 main 分开记录，不把 main-only 改动称为稳定版功能 |

来源：[sub2api v0.2.23](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.23)、[Codex 0.171.0](https://github.com/openai/codex/releases/tag/rust-v0.171.0)。

上游 `v0.2.22..v0.2.23` 共 32 个提交，其中 20 个非 merge 提交；90 个文件，+5,251 / -453 行。其中存在本 fork 已实现的同功能代码，不能把全部差异都算作新功能。只读 `git merge-tree` 预演发现 24 个冲突文件，未触碰工作区/index。

建议获准后新建：`merge/upstream-v0.2.23-codex171-noads`。本次方案未创建该分支。

## 2. 上游更新逐项处理

### 2.1 缓存用量与计费正确性：采用上游主体，保留本地完整用量语义

涉及 Anthropic 原生、Anthropic ↔ Responses/Chat 转换、原生 Chat fallback、流式用量快照及最终计费。

计划纳入：

1. 保留 Anthropic cache creation 的总量及 5 分钟/1 小时明细；区分字段缺失、null 与显式 0，避免转换后丢失真实 TTL。
2. authoritative 总量、分桶明细、缓存读取别名分别处理。缓存增量晚到、只包含缓存字段的事件不能把之前完整的 prompt/total 计数覆盖为局部计数。
3. 总创建量大于已分类明细时，未分类差额按上游约定进入默认创建桶；5m/1h 强制 TTL 覆盖作用于完整创建量，修复部分缓存写入漏计。
4. 保留本地 OpenAI 30 分钟/12 小时写入桶、缺失与 0 的区别及分桶独立价格；不可把 Anthropic 5m/1h 与 OpenAI 30m/12h 混成同一套字段。
5. 入站预占、usage 落库、最终扣费采用一致 token 分桶；保留每轮冻结的 `PricingAt`、分组价格及 cyber 异常补记参数。

逻辑影响：部分以前漏计的缓存写入将在后续新请求中正确计费，不修改历史账单，不趁此重置管理员售价。重点检查总输入/读取/写入互斥，避免修漏计时制造重复扣费。

### 2.2 渠道级 Ultrafast 自定义倍率：新增采用

- 纳入 `252_channel_pricing_ultrafast_multiplier.sql`、数据模型、repository/DTO、渠道编辑界面与价格解析链路。
- 新字段 `ultrafast_multiplier` 为空时沿用模型默认；设置时须为有限正数。数据库正数约束、API 校验及前端校验同时验证。
- 显式渠道设置覆盖模型默认 Ultrafast 倍率；不能连带修改 Standard/Fast/Flex，不能把 free-Fast 配置误用到 Ultrafast。
- 保留本地时间冻结：跨优惠截止点的同一轮不能预占按一个倍率、结算按另一个倍率。
- 官方目前区分套餐内消耗与 credits/PAYG：6.2 套餐内 Ultrafast 为 6×；符合条件的 credits/PAYG 在 2027-02-28 前为 3×、之后 6×。API 价卡、订阅消耗和本地渠道售卖价不能混用。[官方价格说明](https://learn.chatgpt.com/docs/pricing)
- 本地已有 6.2 模型默认价格与优惠时间处理，等价实现去重，不能再次套乘优惠倍率。

迁移为可空列新增；确认本地迁移序列没有重号。先在测试数据库验证，不对生产执行迁移。

### 2.3 转发稳定性：采用上游修复，但限制重放边界

- 流式 idle deadline 改为按最后一次上游读取时间精确续期，避免 ticker 边界拖延或误判。
- 首次有意义输出前的 idle failover 共用既有首输出切换预算，不能形成额外的无限换号循环。
- SSE keepalive 注释不当作模型已输出；真实正文、工具参数等已输出后不能静默换号重放。
- 旧上游响应及时关闭；并发槽、计费预占、credits 准入和取消清理都要配套，不能只改读取 timer。
- 原生 Chat 流式透传在等待下一次上游读取前 flush，EOF 做最终 flush，降低逐片 flush 开销但不缓冲到整轮结束。
- 区分首次输出前 EOF 与输出后中断；不伪造成功终态，不漏记已发生用量。
- 这些修改不能覆盖本地原生 WS bare error 结束/废弃连接规则，也不能重新放宽失败后的上下文重放条件。

### 2.4 请求改写性能：采用上游单遍方案

DeepSeek reasoning 占位和 Ollama Cloud reasoning 回填改成按 JSON 位置单遍改写，减少多次全量复制。保留异常位置回退与无关字段原样；不把兼容逻辑套到 Codex OAuth 历史、密文或 `configuration_update`。

### 2.5 GPT-6.2 重叠实现：以等价性决定去重，不直接覆盖

可以采用上游主体并减少重复 helper/测试的部分：已发布的 Sol/Astra 模型注册、基础价格、正常别名路径、前端默认示例与白名单。保留本地额外边界用例。

必须保留/改造的差异：

- `none/minimal -> low` 及客户端多代理 `ultra -> xhigh` 的既有策略保留，不改成上游直接拒绝 none/minimal。
- 只识别确认发布的模型名和允许的别名；未知 6.2 Terra/Luna/Pro/日期后缀不能被模糊匹配成 Sol/Astra。
- 不把新增 6.2 模板注入真实请求。不改本地 system/developer/instructions 策略；客户端已发出的 instructions 和层级关系保持原义。
- `configuration_update`、`context_management`、format-only 继承、compaction 边界、每轮实际 reasoning effort 统计保持本地实现。
- 上游扩大的自动 prompt-cache-key 补全只在确需的 Chat/Messages 转换路径评估；不覆盖已有客户端值，不合并子线程身份，不普遍给 OAuth/原生 WS 加字段。
- UseKey 示例可随稳定目录默认选择 Sol，但不覆盖用户已选模型、管理员显式配置或已有客户端配置。

### 2.6 6.2 权限与长上下文计费：本次重要语义冲突

**Ultrafast 套餐规则本身有官方依据，但不能覆盖账号的实时限制。**

官方目前允许 Pro $200 使用 6.2 Sol Ultrafast，Pro $500 使用 Sol/Astra；Enterprise/Edu 还受工作区授权约束。上游新增按 `plan_type` 补能力，即使旧目录没有 ultrafast 也可能补入。[官方账户说明](https://help.openai.com/en/articles/20001275-chatgpt-work-and-codex)

计划：

1. 套餐 fallback 与实时账号目录分层。实时目录中的显式空数组/null、缺少该 tier 的明确能力集合及工作区限制，不能被通用套餐标签覆盖。
2. 仅在能力信息确实缺失、且能确认账号套餐来源时使用官方规则兜底；无法区分真实账号能力与离线默认值时先保持保守行为。
3. Pro/Spark 影子账号继续保留本地合并规则；目录显示与实际调度/强制 tier 校验必须使用同一套资格规则。
4. 地区/端点限制独立判断；不能把 US-only 的 API Ultrafast 推断到 EU。权限字段只提供发现信息，不代表成功授权，不绕过上游拒绝。

**不直接采用上游新增的“6.2 OAuth 长上下文一律豁免”。**

本次查阅的官方材料仅明确承诺 6.1 Sol 在订阅内额度的长上下文豁免，并明确 credits、PAYG、API 仍遵守各自计费规则；不能由 OAuth 凭据或目录 context window 推导 6.2 豁免。[官方说明](https://help.openai.com/en/articles/20001275-chatgpt-work-and-codex)

- 6.2 保留 fork 现有长上下文计费开关与价格口径，不随合并自动扩大免费范围。
- 现有 6.1 Sol helper 也是以 OAuth + 模型判断，实施时额外核验它与“套餐内/credits”状态的关系；不能声称当前仅凭 OAuth 的判断已经覆盖官方全部账单边界。若缺少可靠的本轮计费来源，单列限制，不凭套餐名称猜测。
- API Key、credits、账户订阅消耗、本地售卖价、长上下文总开关分别验证；不以响应返回的模型名改变本轮预占口径。

### 2.7 构建、安全依赖与版本

- Go 1.27.4 和 follow-redirects 安全版本约束本地已经等价，不作为本次新增功能重复改动。
- 保留本地 Node 24、前端依赖安全升级、自有 CI、Docker 法务文件复制及构建逻辑。
- 上游 tag 内 VERSION 仍为 0.2.22，纳入后续仅修正到 0.2.23 的版本提交。
- 保留 `pN` 补丁版本比较与插件兼容性判断，不因 upstream 合并回退成仅三段数字比较。

## 3. 客户端适配计划

### 3.1 默认身份和目录

- 默认版本由 0.169.1 更新为 0.171.0，UA、version header、服务端生效版本展示共用同一来源。
- 默认 UA 保持用户选择的 TUI/Ubuntu 格式：`codex-tui/0.171.0 (Ubuntu 24.4.0; x86_64) xterm-256color (codex-tui; 0.171.0)`。
- 保留用户显式覆盖。最低兼容版本不随默认版本一起抬高；模型自身的最低客户端版本另行约束。
- 已逐字段确认，本 fork 的两个 6.2 JSON 与 Codex 0.171.0、最新 main 完全一致：Sol 默认 500k、Astra 默认 272k、上限 872k；Lite、Code Mode、多代理与 reasoning-update 能力不需要再复制一套。
- 上游 v0.2.23 的 descriptor 来自另一份账号目录，额外带 Sol audio、base_instructions、access program 等字段，并有不同 model_messages。不能覆盖稳定客户端基线，更不能把某个账号的权限广告成全站默认。
- 保持实时目录优先：未知字段透传，false/null/[] 不被离线默认值覆盖；60/300 秒可配置缓存、单份正文缓存、账号能力交集、Pro/Spark 目录合并保持。

### 3.2 稳定客户端与最新 main 的协议核对

| 客户端变化/证据 | 网关处理计划 |
|---|---|
| 0.171.0 的 6.2 目录与 Sol 默认选择 | 已具备，保留；不在代理端添加模型提示词 |
| host child preparation 保留 base/developer instructions，恢复线程保留搜索 provider 所有权（#62128/#62144） | 保留消息层级、namespace/additional_tools、搜索压缩兼容；不把客户端普通 `web.run` 当 hosted 搜索历史，不扩大工具可调用权限 |
| main 的 `ThreadContextIds` 集中分配 item/window/request ID（#62633/#62635） | ID 继续视为不透明值；覆盖 UUID/短 ID/typed ID、item_reference、压缩与重放；不重新加前缀或改写引用 |
| main 对无 HTTP status 的明确 policy/quota error 及时结束；过载事件解析 retry-after（#62354/#62356） | HTTP/SSE、HTTP→WS、ctx_pool、passthrough 一致保留 code/message/headers；明确终态及时释放资源，不变成 unknown EOF，也不借换号重试绕过策略拒绝；保留容量错误的正常有界重试语义 |
| main 新增账号/目标地址授权后的 connector tool_result 附件（#62388/#62392/#62474） | 客户端仅向符合精确官方目标、当前账户及 header/query 条件的链路发送私有结果；自定义 provider 被排除。不能为“适配”伪造授权或全面放开 internal metadata；保留本地自定义 provider 兼容清理与不记录敏感正文的边界 |
| main 增加 `available_access_programs.daybreak_availability`（#62499） | 实时目录未知/新增字段原样保留，按账号隔离；不在离线全局目录伪造可用或自动开启 Daybreak |
| shared HTTP client 启用 reqwest gzip/zstd features（#61264，已在稳定版提交集合） | 属于响应压缩协商/解码支持，不等于自动压缩出站请求体；不复活此前暂缓的 sub2api→OAuth zstd request-body 功能。参见 [reqwest zstd 文档](https://docs.rs/reqwest/latest/reqwest/struct.ClientBuilder.html#method.zstd) |

补充边界：新的客户端 workspace、文档/图片预览、remote-control、MCP UI、Guardian 调度等不是本转发器需要移植的功能。main-only 兼容用例不意味着默认 UA 伪装成未发布版本。

默认 device 指纹开启、session/full 等更深层改写关闭保持；显式选择时仍须一对一映射，不折叠子代理 thread 身份。HTTP fallback 必须完整重放，原生压缩的加密摘要不可删除；有效 WS previous_response_id 仅在正确会话范围使用。

## 4. 去赞助与广告：已核实位置和删除清单

### 4.1 实际打包进程序的推广

已确认的链路是 `frontend/src/components/common/ProxyAdBanner.vue:4` 硬编码外链 `https://sub2api.io/proxyip`，通过文案“正在寻找合适的代理 IP？”展示。当前是用户点击链接，并无证据表明这个组件会自动上传请求正文或执行广告 SDK，不能据此称其为恶意后门。

| 位置 | 当前用途 | 计划 |
|---|---|---|
| `frontend/src/components/common/ProxyAdBanner.vue` | 通用代理 IP 推广组件 | 删除整个组件 |
| `frontend/src/views/admin/ProxiesView.vue:420`、import :982 | 代理管理的新增代理弹窗，标准/批量切换附近 | 删除渲染/import，调整空布局 |
| `frontend/src/components/account/CreateAccountModal.vue:3230`、import :4189 | 新建账号的代理选择处 | 删除渲染/import，不影响代理选择 |
| `frontend/src/components/account/EditAccountModal.vue:1924`、import :3450 | 编辑账号的代理选择处 | 同上 |
| `frontend/src/i18n/locales/{zh,en}/admin/resources.ts` 的 `admin.proxies.ad.inline` | 中英文广告文案 | 删除 key，无空占位 |
| `frontend/src/components/account/__tests__/CreateAccountModal.spec.ts:153` | 广告组件 stub | 删除 stub，增加“广告不出现、业务仍可用”验收 |

不是用 CSS 隐藏，也不是保留链接改成默认关闭。检查 lazy-loaded 管理弹窗与构建后 JS，不只检查首页截图。

### 4.2 三种语言 README 的全部 29 个推广主体

删除 `README.md`、`README_CN.md`、`README_JA.md` 的整个 sponsor 区域，包括赞助标题、展开容器、横幅、logo、表格、赞助文案、折扣码、注册/返佣链接和赞助联系入口。三种语言并集为 29 个，日文版少 MaruCode 一项。

下列域名/路径仅作为清理目标，不是推荐或推广链接：

| # | 主体 | 当前推广目标/识别信息 |
|---|---|---|
| 1 | WandAPI | wandapi.com/go/sub2api |
| 2 | CCTK.AI | cctk.ai，aff=SUB2API |
| 3 | OpenModel | openmodel.ai，ref=sub2api |
| 4 | ETok | etok.ai |
| 5 | APIKEY.FUN | 实际链接 apikey.fan，aff=SUB2API |
| 6 | AIGoCode | api.aigocode.dev/invite/SUB2API |
| 7 | CodexEverywhere | codex-everywhere.com |
| 8 | Bestproxy | bestproxy.com，keyword=a2e8iuol |
| 9 | PatewayAI | pateway.ai，ch=1tsfr51 |
| 10 | PPToken | api.pptoken.cc，promo=SUB2API |
| 11 | Veilx | veilx.io，hello/SJRBRVDV |
| 12 | RoxyBrowser | roxybrowser.com/invite/bgGKG7 |
| 13 | Nagora | nagora.ai |
| 14 | 七牛云 AI | s.qiniu.com/u6rQrq |
| 15 | FennoAI | api.fenno.ai/s/dC4k |
| 16 | RapidProxy | rapidproxy.io，ref=sub2api |
| 17 | hao.ai | hao.ai |
| 18 | Swiftproxy | swiftproxy.net，ref=sub2api |
| 19 | AxisNow | axisnow.io |
| 20 | PP.dog | pp.dog，aff=SUB2API |
| 21 | ColaProxy | colaproxy.com，utm/ref=sub2api |
| 22 | Modelflare | modelflare.dev，utm_source=github / utm_campaign=sub2api |
| 23 | 陈局 / Chenju | x.com/chenju_ai |
| 24 | ooko.ai | t.me/AACC8888888 及对应联系文案 |
| 25 | NiuProxy | niuproxy.com，utm/ref=sub2api |
| 26 | SoleAPI | soleapi.com/r/sub2api |
| 27 | MaruCode | api.muteki.site，aff=Sub2 |
| 28 | Massive Tokens | massivetokens.com，ref=SUB2API 及 Telegram 群 |
| 29 | DataEyesAI | dataeyes.vip，promoter_code=9dkfv2r3 |

### 4.3 静态素材、旧残留及项目宣传

- `assets/partners` 当前共有 41 个 tracked 文件、3,183,090 字节，约 3.04 MiB：4 个 WandAPI 横幅 SVG、37 个 logo。
- 除当前赞助商，还包括已经不在当前表格中的 bmoplus、ctok、duckip、fastaitoken、pincc-logo、poixe、runapi、silkapi 素材。引用检查后一起从当前源码删除，不留下无人引用的广告资产。
- 另外移除 README 顶部 Trendshift 远程徽章、底部 Star History 外链图和求 Star 文案。这些是项目宣传，不是已确认的商业广告，单独列出避免混淆。
- 保留技术示意图、产品正常截图、项目 logo、LICENSE、版权和法律声明；Docker 内法务文档继续打包。
- 不重写 Git 历史，不删除历史 tag/旧发布物。删除结果可以从 Git 恢复；目标是本 fork 当前树及新构建产物不再携带这些推广。

### 4.4 不误删正常业务与用户配置

- 保留实例自身 Affiliate/邀请返利、优惠码、充值、付款、公告、客服、首页自定义内容等功能；`?aff=`/`?promo=` 不能全仓库盲删。
- 保留真实模型供应商 endpoint、OAuth 登录、验证码、IP 地理信息、连通性测试、TLS 指纹采集等必要功能链接。
- `tls.sub2api.org` 是指纹采集入口，`iplocation.net`/`tcptest.cn` 是诊断外链，Typesafe/OpenCode 是实际集成；本次没有证据把它们判为广告。它们与“去所有外部依赖”不是同一需求。
- 保留必要上游来源/许可证标识；不改 Go module import path 来做“去广告”。仓库导航链接如调整到 fork，应与原作者署名分开处理。
- 本轮未访问生产数据库，不能宣称清掉了管理员以前填入的广告内容。实施时只识别代码默认值/上游内置种子；用户自定义公告、链接和 HTML 不批量删改。

### 4.5 更新源风险（用户明确排除，本次不实施）

这不是广告本身，而是维护 fork 的相关风险，建议作为独立变更提交：

- `backend/internal/service/update_service.go:33` 的更新来源仍是 `Wei-Shaw/sub2api`。
- `frontend/src/components/common/VersionBadge.vue:654` 的回滚仓库仍是上游，:656 的 Docker 镜像仍为 `weishaw/sub2api`。
- `deploy/install.sh:34` 也使用上游仓库。它们可能在用户点击升级/回滚或复制命令后装回官方版本，丢失本地功能并重新带回广告。
- 后端返回的 release body 当前不等于前端会渲染广告，不能把版本检查本身说成隐藏广告通道。

建议实现：区分“查看上游可合并版本”和“安装本 fork 产物”。保留上游版本信息；可执行升级/回滚只允许明确的自有发布源，缺少 fork release/产物时禁用并说明原因，不回退到官方包。镜像名未核实前不编造自己的镜像地址。安装脚本和复制命令必须同源。

影响：没有自有发布产物时，原有一键更新/回滚不可继续使用；这是避免覆盖 fork 的明确行为改变，最终实现报告需单列。是否实际构建发布不在本次实现范围内。

### 4.6 防回归验收

1. 对生产源码、三种 README、静态资产和新构建的 JS/CSS/HTML 做广告组件、已知推广域名/邀请路径扫描。测试 denylist 与本审计文档作为明确例外，避免检测规则匹配自己。
2. 覆盖新建代理、新建账号、编辑账号的桌面/窄屏布局与正常提交操作。
3. 重新生成嵌入前端；Vite 当前 `emptyOutDir: true`，验证旧 chunk 没有残留，不手动清理用户目录。
4. 保留用户自定义返利/付款/公告回归；证明“删推广”没有禁用自己的业务。
5. 合并上游以后再扫描一次，防止无冲突新增文件绕过审查。无需添加运行时全量扫描或网络请求。

## 5. 现有自定义功能保留清单

- Codex system/developer/instructions、显式工具选择、additional_tools/namespace、typed/opaque ID 与 item_reference。
- compaction/compaction_summary 密文保护、Lite trigger、搜索历史兼容且不扩大普通工具权限、HTTP 要求完整历史重放。
- ctx_pool/passthrough 语义一致、generate=false 预热不生成、bare error 有限结束及连接废弃、多 accepted steer 审计完整且一次归因。
- 子代理独立身份、session 指纹默认关闭、device 默认开启、请求级 metadata 不继承上一轮 compaction 标记。
- credits 显式授权、历史正余额允许尝试调度、握手后复检、被动更新优先、耗尽锁定和手动重新授权、缓存摘要字段、普通账号编辑防覆盖锁定；不增加自动充值或频繁主动拉取。
- Codex catalog 分组 TTL（60/300 秒默认）、大目录单份正文缓存、Pro/Spark 并集与账号权限隔离、Command Code 凭据变更缓存隔离。
- ingress JSONB 与 IP/CIDR 配置、默认不启用入口校验、客户端 IP 原行为、Peer 标签。
- turn state 长度记录保持移除；Usage Token/s、首页 $/min 与 TPM 同行且同刷新频率。
- pN 版本比较、插件兼容、默认 UA 生效版本可观测、自有 CI、依赖安全修复、Docker 法务构建。
- Key 并发聚合现有接口不重新设计，不额外做此前用户已取消的专项性能检查。

## 6. 实施顺序、测试与交付边界

1. 从已推送 main 建专用分支，固定合并 v0.2.23 与 VERSION 单文件修正。
2. 逐个解决冲突，优先 token/cache/billing 数据结构；保留所有本地语义边界用例。上游与本地语义相同才删除重复实现。
3. 完成渠道 Ultrafast、自定义价格/时间、流式 failover、JSON 单遍改写；核对 6.2 权限及不纳入的豁免行为。
4. 更新默认客户端身份，补稳定版及 main-only 协议兼容回归，不增加提示词/默认权限。
5. 单独提交 UI/README/资产去广告，便于审计与回滚。更新源、一键升级/回滚、安装脚本保持不变。
6. 运行针对性测试后执行后端 unit/integration、受影响路径 race、前端 typecheck/lint/unit/build、embed 构建校验；测试环境不调用真实付费模型、不接触生产库。
7. 低内存执行：后端先按 `GOMAXPROCS=2`、`go test -p 1`、`GOMEMLIMIT` 约 1.8 GiB 分批；前端 typecheck/build 与后端重测试串行，单 worker，Node 堆预算按当时可用内存设定。若用户正在 Docker 编译先协调，不自行提高并发。
8. 更新报告必须列出：采用/保留/拒绝的上游逻辑、客户端对照 commit、实际行为变化、迁移、广告删除数量与位置、更新源变化、测试通过数及未验证边界。

必要回归矩阵：

- usage：总量/5m/1h/30m/12h、缺失/null/0、部分明细、late cache snapshot、不同 TTL 覆盖、输出前后 EOF。
- billing：自定义 Ultrafast/默认倍率、优惠边界、冻结价格、长上下文开关、API Key/OAuth/credits、预占/最终结算/cyber 兜底。
- transport：HTTP/SSE、HTTP→WS、ctx_pool、passthrough；首输出前有界切换、输出后不重放、裸错误终止、取消与槽位释放。
- client：6.2 两模型、Lite/标准 Responses、native/local compaction、显式工具选择、子代理和重连、配置控制项、ID/引用、metadata 隔离。
- catalog：完整 descriptor、显式否定值、实时账号权限、Pro/Spark、可配置缓存、大目录、未知能力字段。
- ads：三处弹窗、双语文案、三种 README、41 个素材、构建产物；另确认升级/回滚及安装脚本未改，pN/插件兼容不回退。

本轮没有重跑构建和测试；旧报告的测试结果仅证明 v0.2.22 成果，不可用来声称 v0.2.23 已通过。新方案获准实施后，先在专用分支完成并报告；不自动合回 main/push，不发布镜像、不部署。

## 附录：静态预演的 24 个冲突文件

```text
backend/internal/pkg/apicompat/anthropic_to_responses.go
backend/internal/pkg/apicompat/types.go
backend/internal/pkg/openai/codex_gpt62_astra.json
backend/internal/pkg/openai/codex_gpt62_sol.json
backend/internal/pkg/openai/constants.go
backend/internal/service/billing_inflight_reservation_test.go
backend/internal/service/billing_service.go
backend/internal/service/openai_codex_model_metadata.go
backend/internal/service/openai_codex_models_service.go
backend/internal/service/openai_codex_transform.go
backend/internal/service/openai_compat_model.go
backend/internal/service/openai_compat_prompt_cache_key.go
backend/internal/service/openai_gateway_messages_chat_fallback.go
backend/internal/service/openai_gateway_request_body.go
backend/internal/service/openai_gateway_usage.go
backend/internal/service/openai_gpt62_test.go
backend/internal/service/openai_model_alias.go
backend/internal/service/pricing_service.go
frontend/src/components/keys/UseKeyModal.vue
frontend/src/components/keys/__tests__/UseKeyModal.spec.ts
frontend/src/composables/__tests__/useModelWhitelist.spec.ts
frontend/src/composables/useModelWhitelist.ts
frontend/src/i18n/locales/en/admin/overview.ts
frontend/src/i18n/locales/zh/admin/overview.ts
```
