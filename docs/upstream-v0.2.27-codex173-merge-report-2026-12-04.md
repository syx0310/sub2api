# v0.2.27 合并及 Codex 0.173 适配报告

日期：2026-12-04。状态：实现与验证完成，代码及报告均提交在专用分支；未合回 main、未 push。

## 1. 范围

- 专用分支：`merge/upstream-v0.2.27-codex173`。
- 起点为已推送自己的 main：`bb05d0bc6ff92104ecad12e708afe79539ff08a9`。
- 固定上游 release：v0.2.27，实际 commit 为 `4f41f253f4422753ce7ba16f7ad7ab5d0bdf05e5`；`bf6ede462a9d8c4a499a45df7340625b80571756` 是 annotated tag 对象，不是 commit。版本文件同步为 0.2.27；不包含 release 之后的 55 个 main 提交。
- 实现合并提交：`e5c936a27f9b9cbb175d7bc8c2e5ba076b98c3ac`；两个父提交分别是自己的 main 与上述上游实际 commit。
- 客户端参考：稳定 `rust-v0.173.0`，及已拉取 main `9a02cfab4a2dfc574174b9b4ceff7aa2e6943575`。默认身份用稳定 0.173.0，不用 alpha。
- 按用户最新修订：不新增安全审查详情脱敏；生成客户端配置启用 workspace-write 网络权限；其他新功能采用上游行为，保留已有 fork 自定义功能。
- 本轮不合回 main、不 push、不建 PR、不部署、不构建或推送 Docker 镜像，不做真实付费模型请求、充值或自动消费验证。

## 2. 用户指定的两项变化

### 审查详情保留

没有启用 v0.2.27 删除 `error.misalignment` / `response.error.misalignment` 的逻辑。HTTP/SSE、HTTP→WS、原生 WS ctx_pool / passthrough、WS→HTTP bridge 延续本地转发行为；没有留下一个名为 strip 的空函数或第二套配置。

- 原生响应中保留上游详情，包含公开的说明、steer、review_target 及合法未知字段。
- 本地既有合成错误/compact 白名单仍保留，不借此放开所有鉴权头或任意内部字段。
- 政策拒绝依然是失败终态，不替用户确认、不自动生成 steer、不换号规避拒绝。
- 因为不新增脱敏，上游提出的共享 OAuth 账号详情归属风险也没有被本轮消除；不能声称已验证不存在跨用户信息风险。
- 上游的跨路径测试被改为验证保留详情，而非简单删除全部测试；补 event-only SSE 和未知详情字段的保持测试。

### workspace-write 网络配置生效

OpenAI/Codex 的 HTTP 与 WS 配置模板改为：

```toml
[sandbox_workspace_write]
network_access = true
```

同时删除废弃的 `disable_response_storage`、顶层 `network_access = "enabled"` 和 `windows_wsl_setup_acknowledged`。这会在客户端实际采用 workspace-write 沙箱时允许网络访问；不是代理端网络配置，也不强制把其他沙箱模式切成 workspace-write。已有客户端配置文件不会被后台批量修改，需重新复制/下载或手动更新。

## 3. 采用上游的新行为

| 功能 | 原行为 → 本轮行为 / 注意事项 |
|---|---|
| 出字前 reset 重试 | 普通 OpenAI Forward 遇到适用的连接 reset/EOF，未输出且请求可重建时同号重试一次。按上游默认生效，没有新增默认关闭开关。次数状态属于一次 Forward，不能宣称整个外层换号链只有一次或具有幂等保证。 |
| reset 的费用边界 | 上游可能已经接收、执行和计费；客户端没看到输出不能证明未消费。重发可能增加上游费用，最终只能按实际观测到的 usage 归因。 |
| reset 与本地 credits | 补齐额外重试前的既有准入检查，防止第一次响应已报告套餐/credits 耗尽后仍绕过授权重发；只在候选重试时检查已有状态，不新增主动余额拉取。测试覆盖禁用消费、余额耗尽、授权正余额和仍有套餐额度。 |
| thinking budget | Responses→Anthropic 使 max_tokens 至少高于启用的 thinking budget，必要时设为 budget + 1000。按用户要求采用上游逻辑，包括显式较小上限也可能被提高，例如 8192 → 11240。不是所有 provider 都受影响。 |
| Retry-After | 明确上游 429 和有可信持久化冷却信息的全池失败提供有限提示；默认最大 300 秒。换号耗尽出口不再为容量型 503 或普通 5xx 附等待提示。已发 SSE 心跳的 429 仍通过终态 error.headers 传达。该容量失败兜底原有的合成 server_error 保持不变，不等同于改写原始上游 error 帧。 |
| WS HTTP bridge 历史预算 | 单连接保留历史 64 MiB、进程 512 MiB。超额、collector 溢出或回合结束 resize 失败使历史不可重放；下一次依赖该历史的增量请求要求重连发送完整 input，不截断历史生成。当前自包含请求仍保留正常 failover 能力。 |
| Codex WS string input | 仅在发往 Codex 协议上游的副本中转为 message 列表；不改变客户端原始 payload 的回放/身份依据，不强制改变普通兼容 API 的请求形态。 |
| 隐藏自动模式 | 分组新增保留上游已隐藏 `codex-auto-*` 的开关，默认关闭；开启时保留原始 hide 条目，不自行制造模型，不修改实际请求准入规则。 |
| ETag | 网关生成目录改为弱 ETag，兼容反向代理压缩；继续使用 fork 的最终目录 revision 隔离，不叠加上游 group-only 全局 registry。长 WS 每次 metadata 事件读取同一不可变隔离范围内的最新有效 revision，过期就移除提示，不永远使用握手旧值；没有额外网络/数据库读取。 |
| 内容审计排除账号 | 只有配置排除账号时延迟到选账后判断；其他权限/额度控制仍生效。同步快路径增加有界 clean-result cache 与 singleflight；重试时按当前输入重建待审状态。 |
| 审计生命周期 | 采用上游 Stop，并补接到应用 cleanup、重新生成 Wire，确保不是只有可调用方法而生产退出不调用。 |
| 调度缓存 | 比较 full/meta，跳过相同 payload 的写入；保留缺失补写、读取失败回退和 revision 变化。保留本地 credits/影子账号摘要字段，新增 Grok tier 摘要。 |
| Chat X-Session-ID | API-key 账号可显式开启隔离 session header，默认关闭；不改变 OAuth 的 device/session 指纹默认值。 |
| Antigravity system | 按上游保持中途 system 的历史位置并以 system-reminder 形式兼容，而非统一提到开头；这会改变该适配器的角色表示。原生 Codex system/developer/instructions 策略未跟着改。 |
| 计费 | 内置 Gemini 4 Argon/Carbon 输入、输出、缓存读取价格更新至 4/20/0.20 美元每百万 token，Priority 为 1.8 倍；Cyber 变体的标准价不变、补齐 Priority。这里只描述合入的价格表，不代表本轮独立核验所有商业报价。 |
| 手动 reset | 优先消耗最早到期的重置卡；仍然手动触发，不启用自动充值、自动重置或自动重新授权 credits。 |
| Tavily | 官方及自定义 Tavily 入口使用 Bearer，移除 body 中的 api_key；保留 Hikari facade 的 URL、响应兼容和校验。只支持旧 body-key 的第三方入口可能需要适配。 |
| 搜索 failover | alpha search 的适用 API-key 400 可换号，但先保留参数/政策等既有分类；耗尽时透传最后响应，不按成功搜索计费。 |
| 管理与用量 | 吸收停调阈值表单/导入修正、用量异步请求关联、图片费用 Excel 数字列、映射 Gemini 价格同步及搜索诊断。 |
| 依赖与发布 | x/image 更新为 0.45.0；采用 tag/VERSION 一致性检查和 Compose 环境透传。无新增生产数据库迁移；前端另外按用户批准升级 DOMPurify，见下文。 |

上游说明：[v0.2.27 release](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.27)。上表以实际代码为准，不把 release 标题当作完整行为定义。

### 额外批准的 DOMPurify 修复

审计发现原有 3.4.17 命中 GHSA-hrxw-jjj6-2g2j。用户批准升级 3.5 修复线并复测；依赖管理器实际锁定 **3.5.1**，包含 3.5.0 的安全修复和后续 WHOLE_DOCUMENT / DOM 输入 / RETURN_DOM 类型修正。package.json 更新最低版本与覆盖规则，锁文件仅改变 DOMPurify 及其引用，没有顺带升级其他依赖。

本项目未发现显式启用该通告特定的 SAFE_FOR_TEMPLATES 配置；本轮确认的是依赖版本告警，不是线上漏洞复现。依据：[安全通告](https://github.com/advisories/GHSA-hrxw-jjj6-2g2j)、[官方 3.5.1 变更](https://github.com/cure53/DOMPurify/releases/tag/3.5.1)。

升级后生产依赖审计为 0 critical / 2 high / 12 moderate / 2 low，剩余 high 为既有 xlsx 的原型污染和 ReDoS。全依赖审计为 4 critical / 35 high / 39 moderate / 4 low，包含开发/测试依赖；没有宣称所有漏洞已修复，也未借本次授权迁移其他工具的大版本。两份完整审计 JSON 留在验证日志目录。

## 4. 客户端及本地功能保留

- 默认 UA 和 version 更新到 0.173.0，保留 TUI/Ubuntu/xterm 身份外形和 UI 生效版本显示；管理员手动覆盖仍优先。
- 稳定版和最新 main 的 models.json 与上一轮相同，因此不重抄目录、不臆测新增 GPT-6.2 能力/价格、不统一加 prompt；保留 none/minimal → low。
- 保留原生 ExternalMessage、Guardian、typed/opaque ID、加密 compaction、搜索历史权限边界、有效 WS 锚点及 HTTP 完整重放要求。上游将 agent context 转成 user 文本的做法没有替换本地原生处理。
- 目录保留可配置 60/300 秒缓存、OAuth 单份正文、Pro/Spark 并集、显式能力证据；兼容最新客户端的空 permission_messages、false 能力字段和未知 metadata，不自动启用 alpha 功能。
- 保留 credits 历史正余额受控试调度、被动观测、握手后检查、耗尽锁定与普通编辑并发保护；没有额外余额轮询。
- 保留逐回合 PricingAt/tier/effort、steer 多输入审计、裸 error 释放和 stream_options 语义。
- 保留入口 Peer/IP/CIDR 配置、旧客户端 IP 解析、turn-state 长度移除、Usage Token/s 和首页 $/min 与 TPM 同行同频率。
- 保留去广告、Docker 法务文档、fork CI、pN 版本比较/插件兼容；一键升级/回滚不处理。
- 未新增 usage_url 月度账单 API，不将下游消费和 OAuth credits 余额混为一谈。

## 5. 性能与资源边界

- bridge 的 512 MiB 是保留重放历史的预算，不是服务总 RSS；活跃请求、解码、审计及 runtime 仍另占内存。
- 调度缓存减少写入但增加比较读取，不能宣称所有工作负载都会更快；没有改成全量 Key 并发压测或增加 Redis 全库扫描。
- 审计命中可减少模型评估，但排除账号的延迟审计会持有输入副本；沿用上游实现，不宣称整个请求零拷贝。
- Go 限制 GOMAXPROCS=2、包并发 2；前端测试单 worker。第一次前端类型检查因手动设置的 1.5 GiB V8 堆限制失败，后续改为与后端重任务错开并提高限额；最终结果见下表。
- 静态检查一度又触发并行编译、使 swap 使用上升，已停止这次检查自己的进程组，改为重任务串行且后续包编译并发为 1；没有停止其他应用。中断的检查不计作通过。
- 没有清理用户 Docker 数据、既有容器、源码或编译缓存；测试只使用隔离资源。

## 6. 验证结果

日志目录：`/tmp/sub2api-v027-verify.l3dp83`。

| 检查 | 本轮实际结果 |
|---|---|
| 后端全量 unit | 32,706 通过、42 跳过、0 失败；63 个包通过，日志 `unit-clean.jsonl` |
| PostgreSQL / Redis repository integration | 1,758 通过、1 跳过、0 失败；隔离容器已回收 |
| 前端全量（DOMPurify 3.5.1） | 399 文件、3,320 用例通过 |
| 前端 typecheck / lint | 升级前后均通过；最终日志为 `frontend-typecheck-dompurify.log` / `frontend-lint-dompurify.log` |
| 前端生产构建 | 通过，附加 locale 3 项通过；保留既有大 chunk / Browserslist 提示 |
| 前端定向 | 6 文件、133 用例通过 |
| 去广告 | 源文件检查 4 项、最终生产产物检查均通过 |
| release / 部署静态检查 | Python 13 项；runtime / Compose security / Gateway env / simple-mode env 四项通过 |
| Wire / 模块完整性 | 已重新生成；go mod verify 通过 |
| 最终 Go 静态检查 | 与 CI 相同的默认构建标签范围，0 issues；日志 `backend-lint-final.log` |
| 定向 race | 5 个包、212 项通过，无数据竞争报告；日志 `race.jsonl` |
| unit + embed | web/server 两包、138 项通过 |
| 发布形态二进制 | CGO_ENABLED=0、embed、trimpath、`-s -w` 构建通过；`-version` 确认 0.2.27 |
| Go 漏洞扫描 | 同源码/标签/CGO 设置的保留符号二进制扫描退出 0，未报告匹配的漏洞符号；另有 1 包级 + 2 模块级提示，见下文 |

未匹配用例的定向测试包、跳过项、中断的静态检查和最初失败的测试运行均没有按通过计算。unit 的跳过项包括需要独立环境或显式启用的外部/插件验证；integration 跳过为既有 `TestConcurrencyCacheSuite/TestGetAccountsLoadBatch`。没有进行真实模型端到端验证。

全量首轮的容量 Retry-After 旧预期已按用户采用上游行为的决定重新定义，新增 429 心跳后仍传达提示的独立回归；不是通过删除检查掩盖失去所有重试提示。

### 扫描范围与遗留项

govulncheck 使用 v1.8.0 的 binary/symbol 模式，扫描 149 个模块与 Go 1.27.4。验证符号产物仅省去 `-s -w`，其他源码、embed、CGO=0、trimpath 和版本配置与发布形态产物一致；没有把剥离符号后的模块级结果说成符号级证明，也没有运行高内存源码调用图扫描。

保留提示为 GO-2026-6974（OpenTelemetry 包级）、GO-2026-6975（OpenTelemetry 模块级）、GO-2026-5932（x/crypto 模块级）。扫描未匹配到对应漏洞符号，不代表所有生产路径和未知漏洞均已证明安全。前端遗留项与审计计数见 DOMPurify 小节，开发/测试 critical 涉及 Vitest、tinypool 和 cross-spawn；没有擅自迁移这些工具。

二进制用于本地构建验证，未注入最终 Git 提交号和构建日期，`-version` 中这两项为 unknown；未将其发布或部署。构建产物及日志留在 `/tmp/sub2api-v027-verify.l3dp83`，不加入 Git。

## 7. 最终状态

- 实现留在 `merge/upstream-v0.2.27-codex173` 的合并提交 `e5c936a27`，报告在后续文档提交中补齐准确的提交标识；采用固定上游 tag，未整批合入上游 main。
- 解决 27 个文本冲突，并审查了无文本冲突但改变行为的重试、thinking budget、配置模板和审计接线。
- main / origin/main 保持 `bb05d0bc6`，本轮没有推送或创建 PR。
- `git diff --check` 通过；前端锁文件只变动 DOMPurify 及其引用，内置价格 JSON 只变动 Gemini 4 Argon/Carbon 条目，既有 GPT 定价未改。
- 原有 6 个业务容器未动，集成测试临时容器已回收。没有部署、Docker 镜像构建/推送、真实模型消费或自动充值。
