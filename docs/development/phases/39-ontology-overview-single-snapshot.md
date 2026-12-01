# Phase 39：Ontology Overview 单次快照读取与内存构建优化

**状态：in_progress。** 本阶段独立于 Phase 37 的 Binding 写入优化；不依赖 Phase 37 完成，也不改变其现有工作树与验收证据。

## 目标

修复 MCP Ontology Overview 为构建一份只读模型文档而反复解码同一 immutable State、逐 Domain 查询和重复读取 Definition 的问题。实现 Full Snapshot Once → In-Memory Processing，并在完成正确性优化后复用现有 Preview Cache，避免相同 Branch/Head 集合重复构建。

生产 v0.3.23 的历史基线：一次成功完整概览约 10.532 秒、292 次 Lithograph 调用、其中数据库 Span 累计约 10.281 秒。该基线用于前后对照，不是所有生产请求的固定保证。

## 设计输入与范围

- Ontology 公共合同：[Ontology 渐进式读取](../../design/ontology.md#渐进式读取)、Domain/Definition 聚合与 1..100 Ref batch 保持不变。
- 工程映射：[Implementation](../../design/implementation.md#ontology-overview-单次快照物化与缓存)。
- 当前实现基线：internal/kernel/read.go、snapshot.go、snapshot_internal.go、snapshot_schema.go；internal/MCP Server Preview implementation、server.go、view_doc.go。
- 只修改 KG OS Kernel/MCP 内部读取与预览构建、相应测试及设计/开发文档。
- 不修改 Lithograph、SQLite Schema、公共 MCP Tool、SDK、Plugin、OAuth、Knowledge 数据、生产库或其他 Phase 的未完成工作。

## Feature 与验收

| Feature | 工作内容 | 验收条件 |
| --- | --- | --- |
| P39-01 Kernel Snapshot projection | 新增内部只读 Snapshot View；一次固定 Commit、读取 Commit 元数据、调用现有完整 Snapshot decoder 一次；投影 Domain、Definition、直接 Includes、canonical Object Value | decoder 完整性校验保留；返回 State 与请求 Commit 一致；canonical YAML、Summary、From/To、Domain 成员与现有公共 Read 结果一致；非法 Ref/缺失成员/取消均失败，不返回部分结果 |
| P39-02 MCP 内存构建 | 删除逐 Domain ReadOntology、重复 ReadObjectTexts/ReadObjects 路径；从完整 Snapshot 直接构建有序 Domain/Definition 索引、关系图和 Markdown | Domain 数量不再影响数据库调用次数；每个不同 Commit 只调用一次 Snapshot projection；多父级、循环 Domain、未归类 Definition、跨 Domain Relationship 和原有排序/转义行为保持 |
| P39-03 同 State 去重 | 单次 Overview 中按 Commit State 复用 Snapshot projection | 多个 Branch 指向同一 Commit 时只加载一次；Branch 名称、Head、Commit 元数据仍分别正确呈现 |
| P39-04 简单版本指纹缓存 | 复用 previewCache，以 principal + SHA-256(Default Branch 与排序后的 Branch 名称/Head 集合) 命中完整 Markdown；相同 identity 并发冷请求共享一次构建 | 同身份重复请求不再解码/渲染；Head、Branch 增删/改名或 Default Branch 变化会 miss；旧 ViewRevision 仍返回原冻结页；TTL、容量、淘汰、principal 隔离、取消等待均正确；服务重启后无持久缓存假设 |
| P39-05 资源与失败边界 | 保留 item、canonical source、Markdown 预算及全有或全无结果 | PreviewMaxItems 默认 50,000、最大 1,000,000；逐对象在 Snapshot 投影时提前执行 32 MiB JSON+YAML source budget，最终 Markdown 另受 32 MiB 上限；超限、Snapshot 错误、Branch Head 无效时不缓存、不输出残缺文档 |
| P39-06 Review 与性能验收 | 增加 Kernel/MCP 单元与真实 Lithograph 集成测试，重复审核、修复并重跑；记录 Snapshot DB 调用数、端到端耗时和 source/Markdown 资源上限 | 唯一 Commit 数 = Snapshot projection/decoder 次数；小模型与 102 Definition / 7 cyclic Domain 模型的 Snapshot DB 调用数相同；暖缓存命中不执行 Snapshot decoder；Go Race、相关覆盖率、完整 pnpm validate 通过 |
| P39-07 Linux 与远端门禁 | 使用 OpenClaw 独立临时 Instance/Volume，正式 Dockerfile 在 Linux amd64 构建并测试；最终精确 SHA 的公开 CI | 1 GiB/no-swap 下 Docker Smoke、MCP/Ontology 正确性、缓存命中/失效、重启清空、清理均通过；公开 Ubuntu Validate + Docker CI 仅以实际运行成功的精确 SHA 记为通过 |

## 实施顺序

1. 先实现 Kernel Snapshot View：固定 Commit，读取 Commit metadata，完整解码一次，生成有序的只读投影。
2. 以 Snapshot View 重写 Preview Builder：从内存构建 Domain/Definition、canonical YAML、Relationship graph 和 Markdown；移除逐 Domain 与重复 Object read 路径。
3. 在一次 renderPreview 内按 Commit State 去重，所有 Branch 仍按自己的名称和固定 Head 渲染。
4. 将 Branch Head 集合规范化并计算指纹；在现有 Preview Cache 增加 principal-scoped fingerprint lookup 和并发冷构建合并。保留 ViewRevision 的原分页/冻结语义。
5. 增加正确性、资源边界、缓存失效、并发、重复 State、性能与真实 Lithograph 集成测试。
6. 执行 Go Race、覆盖率、完整 pnpm validate、OpenClaw Linux Docker 实测、Review 修复和最终 diff 检查；同步实际证据与阶段状态。

## 资源、安全与兼容边界

- 每次 Branch 列表读取后固定 immutable Commit Head；构建期间 Branch 移动不会混用不同 State。下一次请求根据新的 Branch Head 指纹自然 miss。
- Snapshot decoder 现有 Graph Type、Internal Binding、Constraint、Index 和一致性校验必须保留；不得通过仅读取 Binding 节点或跳过 Schema 读取来换取速度。
- Domain/Definition 的公共 Read、Object Read、canonical YAML、MCP Tool 参数和分页响应结构不变。
- Cache 仅存储现有完整 Markdown 行和 principal/expiry/revision 元数据；不持久化、不跨实例共享、不新增后台刷新或新依赖。
- ViewRevision 请求优先使用原缓存页，不因当前 Branch Head 改变而重新解析；缓存过期/淘汰仍返回 VIEW_EXPIRED。
- 超限或任一 Branch Snapshot 失败时整份 Overview 失败，不缓存部分文档。
- 不增加并发数据库读取；相同 identity 的并发冷请求合并到同一构建，等待者可响应自身 context cancellation。

## 验收命令与环境

| 命令/环境 | 目的 |
| --- | --- |
| pnpm test:go | Mac 原生 Go 单元/集成测试 |
| pnpm test:go:race | Go Race |
| pnpm test:go:coverage | Go 语句覆盖率与既有门槛 |
| pnpm validate | 完整仓库门禁 |
| Lithograph smoke 集成测试（Kernel 与 MCP Server） | 使用仓库正式 Lithograph 扩展验证真实 Snapshot/Preview；依赖已配置的扩展路径 |
| OpenClaw Linux amd64 + Dockerfile.unified | 独立临时 Instance、1 GiB/no-swap、MCP/Ontology/缓存 Smoke |
| 公开 kg-releases Ubuntu Validate + Docker CI | 最终提交 SHA 的独立 Linux 构建与制品验收；未推送的工作树不能冒充已通过 |

## 当前实现与验收证据

### 已实现（Mac 本地工作树，尚未提交）

- P39-01：Kernel `ReadOntologySnapshotView` 只接受 immutable Commit；读取 Commit metadata 后调用现有 `decodeResolvedSnapshot` 一次，复用 Graph Type、Binding、Constraint、Index 与一致性检查，并投影有序 Domain、Definition、直接成员、canonical Object Value 和 Relationship endpoints。
- P39-02/P39-03：MCP Preview 已移除逐 Domain `ReadOntology`、重复 `ReadObjectTexts` / `ReadObjects` 与单独 `EvolutionGet` 路径；Domain/Definition、关系图与 Markdown 从内存 Snapshot 构建；按 Commit State 去重，多 Branch 共用一次投影。
- P39-04：现有 Preview Cache 增加 principal + Branch Head 指纹、同指纹冷构建合并；覆盖 Head/Branch/default 变化、旧 ViewRevision 冻结、principal 隔离、TTL、容量淘汰、失败不缓存和等待者取消。
- P39-05：source budget 在逐对象投影时提前检查；JSON 超预算后不再渲染该对象 YAML；最终 Markdown 保留独立 32 MiB 上限，任何失败都不缓存部分文档。

### 真实 Lithograph Trace（2026-12-01，Mac darwin-arm64，Lithograph v0.3.7 fixture）

- 小模型：110 行 Markdown；每个唯一 Commit 的 `kernel.ontology.snapshot_view` operation 内 13 次 `lithograph.execute`；冷请求 13.68 ms。
- 大模型：102 Node Definition + 1 Relationship Definition + 7 个互相引用的 cyclic Domain（含多父级与未归类 Definition），3,176 行 Markdown；Snapshot operation 仍为 13 次 `lithograph.execute`；冷请求 71.32 ms。
- 暖缓存：8.87 ms；两次 Branch 指向同一 Commit 时只出现一个 Snapshot projection；暖缓存后 projection span 数没有增加。13 次计数只包含 Snapshot projection operation 内的数据库调用，不包含 Overview / BranchList 指纹读取。
- 这组 fixture Trace 证明 DB 调用数不随 Domain / Definition 数增长；它与生产 v0.3.23 的 10.532 秒 / 292 次调用历史基线不是同一数据与环境，不作直接时延倍率承诺。

### 尚待完成

- 本地 Mac 全仓 Go Race、Go 语句覆盖率门禁与完整 `pnpm validate` 已于 2026-12-01 通过；Linux amd64 正式 Dockerfile/1 GiB/no-swap 验收及最终精确 SHA 公开 CI 仍待完成。
- 在 OpenClaw Linux amd64 上用正式 `Dockerfile.unified`、1 GiB/no-swap、独立临时 Volume 完成 Docker/MCP/Ontology Smoke 与清理。
- 最终提交 SHA 的公开 Ubuntu Validate + Docker CI 尚未执行；Commit / Push 未获本轮单独授权，不以未推送工作树声称 CI 通过。

## 完成条件与状态证据

只有 P39-01～P39-07 的实际验收证据齐全、Review finding 已修复并复验、最终工作树 diff/文档链接检查通过，才可标记 done。Commit、Push、CI 和 Release 仍分别遵循用户授权与仓库门禁；没有授权推送时保留 in_progress，并明确记录尚未执行的远端精确 SHA CI。不得以预期调用数或设计公式代替 Trace 实测。

## 实测与 Review 证据

2026-12-01，Mac darwin-arm64 / Go 1.27.4，真实 Lithograph v0.3.7、官方 Jieba 扩展；源码为 `6b69300` 基线上的 Phase 39 未提交工作树。

- 已实现单次 Snapshot projection、同 Head 去重、内存渲染与 principal 隔离的版本指纹缓存。已修复 JSON 尾部换行测试比较、canonical Ref 排序、取消与异常构建清理、source bytes 提前预算检查。旧 ViewRevision 在有效缓存期内仍冻结；Branch 增删、Head 前进、TTL、容量淘汰、不同 principal 的回归通过。
- 定向真实扩展 Race：25 项测试实际运行并通过。102 个 Node Definition、1 个 Relationship Definition、7 个含循环的 Domain，两个相同 Head 的 Branch 共 3,180 行；与空模型对照均为每个唯一 State 13 个 Lithograph execute Span，缓存命中不执行 Snapshot projection。该记录对应补充最终 Trace 断言之前的工作树，最终质量门禁另行取证。
- 同输入 A/B：临时测试直接提取基线 Commit 的 Preview 构建器，在同一隔离 runtime 写入 80 个 Node Definition（各一个 STRING 属性）、6 个含环 Domain，创建四个不同 Head（另外三个通过显式空增量 State 保持相同 Ontology）；旧、新分别读取固定的同一 Branch 集合。实际完整 Markdown 4,909 行、97,383 bytes，逐行一致，诊断丢失为 0。基线 526 次 Lithograph execute、1,978.080 ms、Go 累计分配 81,512,680 bytes；优化后 54 次、201.236 ms、累计分配 14,400,200 bytes；暖缓存 2 次元数据 execute、7.258 ms，四份唯一 Snapshot 各解码一次。临时对照测试文件已删除。计时为一次受控实测而非 P95；累计分配不是峰值 RSS，不替代 Linux 内存验收。
- Linux 前检：OpenClaw 在线，长驻 Dev 容器健康；宿主对 github.com、deb.debian.org、go.dev、npm Registry 的 DNS 查询全部失败。未重复已知失败的 Docker 构建，不修改宿主网络；已在现有 Docker Smoke 补充相同 Head 命中、Branch 变化与旧 revision 冻结、重启清空断言。Linux 1 GiB/no-swap 实测及最终公开 CI 尚未完成，Phase 39 保持 in_progress。

### 最终专项复验与阻塞

- 最后一轮真实扩展定向 Race 共 25 项，通过；测试前后本阶段 12 个代码及 Smoke 文件的 SHA-256 一致。3,176 行模型本次冷读 124.13 ms、暖读 10.17 ms，空模型与大模型均为每个唯一 State 13 次 execute，诊断 Trace 无丢失。MCP 文档 31 方法、76 类型、134 页一致性、Markdown、拼写、Smoke 语法/格式和 Git diff 检查通过。
- 共享工作树同时出现其他 MCP 传输诊断改动，保留原内容，不将其算作 Phase 39 交付。全仓覆盖率实测 89.8%，低于 90% 门槛；尚不能把下降归因于某一组改动。前两轮完整 Validate 在文档格式或拼写门禁停止，已修正并复验文档，最终完整 Validate 仍未通过。
- 隔离验收工作树已创建，但临时目录执行被 Nexum 权限拒绝，未绕过限制，未取得独立全仓结果；该临时工作树仍待获准清理。原仓库无 Commit/Push/Release/部署，保留 Phase 37 和传输诊断的无关改动。

因此 Phase 39 保持 in_progress；仅本阶段已测功能和性能结果通过，不以其他阶段的测试、理论结果或部分门禁替代最终验收。

### 全仓门禁后续修复与复验（2026-12-01）

- `TestPhase39InvalidSnapshotNeverPublishesPreview` 原夹具通过 `PatchOntology` 提交空 `properties`，被当前本体合同正确拒绝（Definition 至少包含一个 Property），因此没有真正到达后续 raw Graph 破坏快照的测试步骤。夹具现先创建一个合法 STRING Property，再用原测试中的 raw Graph 操作移除 Definition Binding，仍然验证无效快照不能发布或缓存。该测试在全仓 Race 与覆盖率门禁中通过。
- `previewBuilder.snapshot` 的 Domain/Definition 两段重复 JSON/YAML 序列化与 source-budget 检查已提取为 `renderPreviewObject`；预算计算及渲染结果保持一致。`pnpm check:duplicates` 从发现 1 处 clone 变为 0 clones。
- 最终完整 `pnpm validate` 退出码 0，覆盖 Go 检查、Race、覆盖率、安全、MCP 合同、Web 测试及 `check:diff`。本地通过不替代尚未执行的 Linux Docker 和公开 CI；Phase 39 继续保持 `in_progress`。
