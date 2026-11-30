# 架构决策记录

<!-- cspell:words Buildx SKOS CIDOC CLIF TPTP Diátaxis -->

本文件记录 KG OS 架构决策的**决定、依据、备选、取舍与被替换基线**。具体运行行为仍由对应职责设计文件拥有；本文件不建立第二份操作合同。

当前运行架构以 [D65 Go runtime](#d65-go-runtime)、[D66 SQL-only](#d66-lithograph-v030-sql-only)、[D75 TypeScript Client](#d75-typescript-client)、[D77 explicit Instance Root](#d77-explicit-instance-root)、[D78 operation-scoped Branch](#d78-operation-scoped-branch)、[D79 stale daemon recovery](#d79-stale-daemon-recovery)、[D80 official Jieba](#d80-official-jieba)、[D93 Unified MCP](#d93-kgosd-unified-mcp) 和 [D99 Docker-only](#d99-linux-amd64-docker-only-distribution) 为准：Go 保留 daemon / Kernel / Database Host，TypeScript SDK/Web 保留源码职责；此后官方只交付 Linux amd64 Docker，不再发布 npm/六平台 Runtime。[D100 自描述文档](#d100-mcp-self-describing-docs) 的版本固定机制由 [D102](#d102-mcp-tool-taxonomy-and-batch-docs) 调整为独立批量 `kgos_docs`，当前 Lithograph 依赖按 [D103 v0.3.3](#d103-lithograph-v033-upgrade) 对齐。D76 的 npm/npx 分发、D66 的初始 v0.3.0 artifact 版本、D101 的 v0.3.1 升级及其验收均保留历史依据，不再作为当前交付目标。

## 底层架构替换背景

以下记录的是**早期底层架构替换时**的历史判断：当时 KG OS 尚无业务实现。这不代表当前源码或数据状态；当前已实现能力与交付基线仍以各 owner 的现行合同及 Development 证据为准。

旧基线：

```text
CLI / SDK / Web / Skill (TypeScript / npm)
→ kgosd (Rust local daemon)
→ 自定义 Ontology Schema / JSON Schema / unique / cardinality
→ 自建 Graph Engine（GraphQLite fork）+ FTS5 / sqlite-vec
→ SQLite
```

当前目标基线（含 D65 / D66 与 D75–D77）：

```text
@kgos/cli / @kgos/sdk / Browser / Skill (TypeScript)
→ kgosd (Go，--root + 内置 Web + HTTP API + Kernel)
→ Object / Graph / Evolution + Ontology / Knowledge semantics
→ Lithograph public capabilities
→ SQLite
```

底层替换保留 KG OS 的产品核心：AI-first、Graph-first、调用方定义领域模型、Agent 在 Kernel 外部，以及“一切皆可被定义”。通用数据库能力回归 Lithograph，KG OS 聚焦知识库语义、编排与交互。`kgosd` 本地 daemon 的职责边界继续保留；D75 只替换 D65 的 CLI 语言部分，Go Runtime / Kernel / SQLite Host 继续有效；Web 与 API 继续由同一 daemon 交付和运行。

本次 Ontology 交互基线修正见 D46；以下决定为修正后的当前结论，不将早期讨论中的提案自动视为已确认行为。

## 关键设计决定

### D1 Lithograph 是 KG OS 的数据库核心

- 决定：KG OS 的图、Schema、Search 与 versioned-state mechanism 统一依赖 Lithograph 公开能力。
- 依据：这些能力已经属于独立通用数据库 Lithograph 的产品边界，KG OS 不应复制实现。
- 备选：继续维护 KG OS 自建 Graph Engine。
- 取舍：KG OS 明显简化，但实现进度受 Lithograph 对应公共能力的实际可用性约束。

### D2 Ontology Structure 只有一个持久真源

- 决定：Lithograph Schema 保存结构事实；KG OS 提供自己的 Domain / Definition 逻辑 aggregate 和正反向 compiler，不保存第二份可独立写入的 Schema。
- 依据：唯一持久真源与统一公共编辑模型可以同时成立；数据库 resource 拆分不是调用方工作流。
- 备选：照搬底层 Schema resource API，或并行持久化一份完整 KG OS Schema。
- 取舍：KG OS 承担类型/required/unique/from/to/Constraint/Index 到公开数据库能力的映射，实际约束执行仍由 Lithograph 完成。

### D3 Ontology 上层语义作为普通图数据

> 后续调整：[D59](#d59-cypher-passthrough) 将 Knowledge Graph View 隔离限定于 Object / Ontology 高层能力；公共 Graph 不注入该过滤。

- 决定：Definition / Property 的 `title` / `description` 由稳定的 KG OS internal Binding Record 承载；Domain / `INCLUDES` 直接组织这些 Binding Record；Binding Record 通过 Snapshot-scoped Schema Locator 指向同一 Snapshot 的 Lithograph Schema element。全部仍是 Lithograph 中的普通 versioned graph data。
- 依据：Cypher 25 Graph Type 当前没有通用 description annotation，也不负责 KG OS 业务组织；普通图数据可以在不修改 Lithograph 的前提下承载上层语义并自动版本化。
- 备选：给 Lithograph 增加 KG OS 专用 Schema annotation。
- 取舍：KG OS 需要维护 Binding Record 与 Schema Locator 的一致性，并通过 Lithograph Graph View 在普通 Knowledge 访问中隔离自身 internal graph；内部 graph 同时受完整 Lithograph Schema / Constraint 约束，因此需要同一 Schema 中的 reserved internal Schema resources。

### D4 Definition 是读取与 mutation aggregate

- 决定：Node / Relationship Definition 一并呈现和编辑属性、说明、约束与索引，复用统一 Object Patch 编排所有底层变化。
- 依据：AI 应修改一个完整局部模型，而不是分别拼接数据库资源操作。
- 备选：只做读取聚合，写入仍要求逐 Property/Constraint/Index 操作。
- 取舍：compiler 需要共享资源归并和依赖分析；不增加第二份 Definition 存储。

### D5 Evolution 只映射 Lithograph 的统一状态历史

- 决定：Ontology、semantic metadata 与 Knowledge 共用同一个 Lithograph Commit DAG；KG OS 把 Commit 解释为 State，把 Branch / Tag / Commit Data 分别解释为演进路径、状态标签与 State Data，但不建立第二套 State storage、identity 或 history。
- 依据：Schema 与普通 graph data 已经进入 Lithograph canonical history，且 Lithograph 已提供 Commit Data / Tag 等通用 state sidecar/ref 能力。
- 备选：KG OS 单独维护 State、Tag、annotation 或 Ontology version。
- 取舍：状态身份与数据库 history 统一；KG OS 需要提供业务化 Evolution view，并严格区分 immutable State Snapshot 与 mutable State Data / refs。

### D6 SQLite 是 Host，不是 KG OS 数据接口

- 决定：KG OS 只为 Lithograph 使用 SQLite connection / extension loading / transaction boundary，不直接维护知识业务表。
- 依据：避免绕过 Lithograph 的 Schema、版本和数据完整性合同。
- 备选：KG OS 在同一 SQLite database 中直接维护并查询业务表。
- 取舍：所有持久化知识能力必须能通过 Lithograph 公共接口完成。

### D7 Domain 是弱约束的业务组织图

- 决定：Domain 通过 `includes → Domain | Definition` 组织 Ontology，不要求 tree / DAG，不产生 namespace、Schema scope、权限或数据隔离。
- 依据：Domain 的当前需求是帮助 AI / 人按业务语境浏览和理解模型，而不是重新定义模型结构；Lithograph 已经承担真实图和 Schema 约束。
- 备选：建立强层级 Domain tree、独立 Domain Schema 或 Domain-local namespace。
- 取舍：调用方可以表达多父级、跨领域和 cycle；KG OS 的递归读取必须 graph-safe，但不替调用方判断业务组织是否合理。

### D8 Ontology 通过全局地图与明确引用渐进加载

- 决定：Ontology read 提供全局 Overview、可选 Domain 展开与 Definition 详情；每个导航项有语义说明和准确 Ref。Ontology 不提供 search，Object 也不承担 Ontology discovery。
- 依据：来源是已知、可导航的模型，不需要用巨型 Markdown 的文本检索替代模型组织。
- 备选：旧 Object list/search 拼资源方案，或全库可编辑文档/虚拟文件系统。
- 取舍：Overview 只读；详情可取得 canonical YAML 后用共享 Patch 编辑。无 Domain 时直接导航 Definition，大结果保持有界与显式 continuation。

### D9 共享 Object / Graph / Evolution 与 Ontology 读取体验

- 决定：Object 维护业务 aggregate；Graph 负责直接 Cypher；Evolution 负责统一历史。Ontology 提供聚焦模型理解的 read surface，编辑复用 Object read/patch，不复制 CRUD。
- 依据：统一的是数据修改合同，不是要求所有读取任务只能使用同一种低层资源列表。
- 备选：为每类数据库资源建 API，或用统一文件抽象隐藏所有图数据。
- 取舍：新增的 Ontology 阅读入口不增加独立 mutation、identity 或版本引擎。

### D10 Object Patch 使用 canonical YAML + Git Extended Diff

- 决定：Object `read` 的 editable representation 是稳定 canonical YAML；Object `patch` 接收基于该 YAML 生成的普通 two-way Git Extended Diff（`git diff -p`）Patch，并覆盖 Add / Update / Delete / Rename / Restructure。KG OS 不自定义 Patch section / hunk / pathname-quoting grammar；多 Object 使用多个 `diff --git` entry，新增 / 删除 / rename 复用 Git 标准 extended headers 与 `/dev/null` 语义。一个请求可以修改多个明确 Object；已有对象使用 owner-backed Object Ref，新增对象只使用 request-local alias。Patch 对 `baseState` canonical YAML 精确应用，不 fuzzy match；Add/Update/Delete/Rename 不做隐式 upsert / no-op。KG OS 不使用 JSON Patch、JSON Merge Patch 或 `op/path/value` mutation DSL 作为公共 Object mutation 模型。系统分配的 identity 不能由调用方直接重写，但业务结构变化可以导致底层 replacement / data rewrite，并通过 Ref transition / Evolution diff 暴露结果。
- 依据：AI 天然擅长读取稳定文本并生成文件式局部 Patch；Git Extended Diff 已经提供成熟、广泛实现的修改、新增、删除、rename、多目标和 pathname quoting 文本语法，没有当前需求要求 KG OS 再发明一套 Patch grammar。同一 Object mutation 模型可以维护 Definition（含 Property/Constraint/Index）、Domain、Knowledge Node / Relationship，避免 `mutate`、Ontology CRUD、Domain CRUD 等重复写接口。Lithograph 已经把标准 Cypher 25 定义为正常 graph / Schema / Index mutation language，并提供 explicit transaction 作为多 query 单 Commit boundary；KG OS 只负责把业务 Object target change 编译到这条底层路径，不再发明数据库 mutation engine，也不把 Lithograph Structural Patch 扩成第二套 CRUD API。
- 备选：自定义 KG OS textual Patch framing；使用 RFC JSON Patch / Merge Patch；使用 operation-oriented JSON mutation DSL；Object Patch 只做 Update 而 Create/Delete/Rename 使用独立 API。
- 取舍：KG OS 必须维护 canonical YAML renderer、标准 YAML parser，并解析 / 应用本文冻结的 Git Extended Diff profile，再把业务 target change 编译成 Lithograph 实际 graph / Schema / Index mutation；Object Ref / alias target 与 logical Patch request/result 已由 D36/D37 冻结，剩余复杂度集中在 logical slot 到 Lithograph public mutation 的实现映射。Git blob hash、file mode、filesystem / index 行为不会成为 KG OS 业务语义，unsupported Git patch form 也不会因为 Git 支持就自动进入 KG OS v1。

### D11 Binding Record 提供语义连续性，Schema Locator 只负责定位

- 决定：KG OS 不要求 Lithograph 提供永久 `SchemaElementId`。每个调用方可见 Definition / Property 在 KG OS-valid State 中都恰好有一个稳定内部 Binding Record，即使没有任何 `title` / `description`；Binding Record 保存 Snapshot-scoped Schema Locator，Locator 只在目标 Commit 的 Schema 中确定性定位 element type / Property。调用方可见 Schema element 与 Binding Record 之间必须保持双向一一覆盖，reserved internal Schema element 例外。
- 依据：KG OS 当前需要的是 metadata、Domain membership 与显式 rename/history 的连续性，而不是把 Lithograph Schema 自身改造成带永久对象 ID 的另一种模型。Binding Record 已经能承担 KG OS 的连续性需求；结构事实仍由 Lithograph Schema 唯一拥有。
- 备选：仅以名称字符串同时承担跨版本连续 identity；要求 Lithograph 新增跨版本永久 Schema element identity；在 KG OS 再建立一份独立结构 Schema。
- 取舍：KG OS 为没有自然语言语义的 Definition / Property 也维护一个轻量 Binding Record；换取稳定 rename/history continuity 与确定性 Domain target。通过 KG OS 执行的 create / rename / delete 必须原子得到合法目标 Snapshot并维持双向一一覆盖；绕过 KG OS 的直接 Schema 修改可能产生 consistency error，KG OS 不做无依据自动修复。

### D12 Evolution 不镜像 Lithograph Version Procedure

- 决定：KG OS 当前 Evolution 只提供 `overview/get/ancestry/history/diff`、State create/data、Branch lifecycle、Tag lifecycle 与 merge；不因为 Lithograph 有 patch/rebase/squash/reset/revert/gc/checkout 就全部复制为 KG OS 公共能力。
- 依据：KG OS 的产品职责是知识世界的状态演进，不是通用数据库版本控制客户端；直接复制底层接口会扩大公共合同并泄露 internal semantic graph / connection-local 机制。
- 备选：一比一包装 Lithograph Version Procedure。
- 取舍：KG OS 公共能力更小、更稳定；高级数据库版本操作仍可由 Lithograph 提供，未来出现真实 KG OS use case 时再按业务语义提升。

### D13 State 引用显式且所有状态写入返回最终 State

> 后续调整：[D59](#d59-cypher-passthrough) 保留请求的 State / 默认 Branch 上下文；语句内部显式 target、checkout 与 procedure 执行按底层合同，不由 KG OS 解析限制。

- 决定：Ontology / Object / Graph Read 直接使用 State / Branch / Tag reference；Branch / Tag 在 operation 开始时解析并 pin 到 immutable State，不再建立独立 `State Context` 抽象。Object Patch / Graph Execute 显式指定目标 Branch，不暴露 checkout；任何创建新 State 的 KG OS 操作成功后都返回最终 State identity，多步编排不要求调用方理解内部 Commit 数量。
- 依据：Git-style ref 已足以表达“读取哪个 Snapshot / 推进哪个 Branch”，无需再增加一层状态对象；同时 AI 与并发调用不应依赖 connection-local 隐式状态。
- 备选：建立独立 State Context request object；依赖 Lithograph checkout；或仅返回业务 mutation result 不返回 State。
- 取舍：公共模型更小；State / Branch / Tag 的 canonical StateRef 已由 D35 冻结，CLI / SDK / HTTP 只需要做 adapter mapping，不再创建第二套状态身份或引用格式。

### D14 Object Ref 定位业务 aggregate 或原生 Knowledge

- 决定：公共 Object Ref 只包括 node:/relationship:/domain: 与 Lithograph 原生 n:/r:。Property、Constraint、Index 在 Definition 内定位，不作为独立 CRUD Object。
- 依据：调用方需要精确引用，但不需要学习全部底层 Schema resource 地址。
- 备选：继续提供 graph-type:/property:/constraint:/index: 顶层对象，或引入新 UUID。
- 取舍：顶层 rename 改 Ref；内嵌内容在 Definition 的字段位置报告。连续性仍由内部 Binding/原生 element identity 提供。

### D15 Definition / Property 删除不隐式级联 Knowledge

- 决定：Definition / Property delete 必须对整个 Object Patch 的目标 Snapshot 做 dependency 校验。若目标状态仍有依赖则 reject；KG OS 不自动删除、改写或保留 orphan Knowledge，也不在 v1 提供 `force` / `cascade` / `preserve_orphan` 模式。调用方可以在同一个 Object Patch 中**显式**改写 / 删除依赖 Knowledge 后再删除结构，只要最终 Snapshot 合法。成功删除同时清理对应 Binding Record；删除 Definition 时同时清理其 Property Binding Records 与 Domain `INCLUDES` membership。历史 State 不受影响。
- 依据：Schema 生命周期操作不应隐式触发大规模业务数据丢失或替调用方做数据改写决策；同时 Object Patch 应能原子表达调用方已经明确给出的完整目标变化，不强迫拆成多个请求。
- 备选：删除 Definition 时级联删除相关 Knowledge；允许删除结构后保留无法由当前 Ontology 解释的 orphan Knowledge；提供 `force` 参数让单个操作选择行为。
- 取舍：调用方必须显式声明依赖 Knowledge 的改写或删除，不能只要求“强制删结构”；这些变化可以放在同一个 Object Patch 中原子完成。换取的是无隐式数据损失、没有 orphan 状态，也无需维护多套删除模式。

### D16 Object Patch 使用 strict base State

- 决定：Object Patch 必须基于调用方实际读取到的 immutable `baseState`，并显式指定目标 Branch；执行开始时目标 Branch head 必须仍等于 `baseState`，执行期间目标 Branch 再次移动也必须按 Lithograph branch-head compare 失败。KG OS 不把旧文本 Patch 自动套用到新 State，不自动 rebase / merge。
- 依据：textual Patch 的语义来自调用方看到的 canonical YAML；在不同 Snapshot 上“尽量应用”会把文件 Patch 模型变成隐式 merge，并产生难以预测的 AI 写入结果。Lithograph 已提供 Branch head compare 与 `BRANCH_HEAD_MOVED` 底层并发保护。
- 备选：即使 Branch 已前进，只要 Lithograph raw patch 的 before condition 仍满足就继续应用；自动 three-way merge / rebase。
- 取舍：并发写发生后调用方需要重新读取最新 Object 并重新生成 Patch；换取明确、可重复的 mutation base 和更简单的冲突语义。

### D17 Definition rename 执行语义保持的 Knowledge data rewrite

- 决定：Definition / Property rename 不是只修改 Schema 名称与 Binding Locator；KG OS 必须同步更新依赖的 Schema / Constraint / Index references，并完成保持已有 Knowledge 业务含义所必需的**同次 mutation 内数据改写**。Node identifying Label rename 改写受影响 Node 的 Label；Property rename 只作用于 owner Definition 按 Lithograph Schema coverage 覆盖的 element，不全图修改同名 key，并且不得静默覆盖已有新 key value；如果同一 physical property 同时承载其它 Definition 的语义且无法无损局部改写则失败。Relationship Type rename 在底层不能原地修改时重建受影响 Relationship 并产生新的 element identity。任何不能安全得到合法目标 Snapshot 的 rename 整体失败。这个 semantic-preserving data rewrite 是显式 rename 的组成部分，不是独立 migration job，也不属于 D15 禁止的“Delete 隐式级联数据删除”。
- 依据：Definition 是当前 Knowledge 的模型解释；只 rename Schema 而留下旧 Label / Type / Property key 会使同一成功操作产生结构与数据脱节的 State，这与 Object Patch“描述目标 Object 变化并由 KG OS 编排底层实现”的合同冲突。
- 备选：rename 只改 Definition，要求调用方另行逐项改写全部 Knowledge；禁止 rename，只允许 create + manual rewrite + delete。
- 取舍：rename 可能是高成本批量操作，Relationship Type rename 还会改变大量 Relationship Ref。只有调用方直接寻址修改的 Object 承诺 Ref transition；Definition-level 批量 Relationship replacement 不承诺可永久恢复的一对一 oldRef→newRef 映射，调用方通过新 State 的 Graph 重新发现对象，并通过 bounded Evolution diff/history 审计集合变化。

### D18 Object 删除不隐式 DETACH Knowledge Node

- 决定：Object Patch 删除 Knowledge Relationship 只删除该 Relationship；删除仍存在 incident Relationship 的 Knowledge Node 时 reject，除非同一 Object Patch 已显式删除或重构这些 Relationship。Object Patch 不把 Node delete 自动提升为 `DETACH DELETE`。
- 依据：Object Patch 的价值之一是让 AI 明确表达目标对象变化；静默 DETACH 会因为一个 Node delete 隐式删除其它有独立 identity 的 Relationship Object，违背无隐式数据损失和明确 Object mutation 原则。
- 备选：所有 Node delete 默认 DETACH；为 Node delete 增加 cascade flag。
- 取舍：删除连接度高的 Node 需要调用方明确处理 incident Relationship；需要大规模条件删除时仍可用 Graph `execute` 明确表达 Cypher `DETACH DELETE` 等集合 mutation。

### D19 Object History 使用 aggregate anchor State 与 Ref

- 决定：History / Diff 按 anchor State + 公共 aggregate Ref 定位；Property/Constraint/Index 的变化在 Definition 内呈现。不能用同名字符串猜测跨 drop/create 生命周期。
- 依据：聚合编辑后，历史也应在相同业务模型里解释变化，而不是让 AI 重新认识底层对象。
- 备选：把底层 Schema 每个资源的历史都暴露为独立对象。
- 取舍：公共 Ref+path 与底层 continuity 分开，shared Index 只归并展示一次，仍保留真实资源名和完整作用范围。

### D20 Knowledge replacement 不建立持久 Ref alias

- 决定：当直接 Knowledge Relationship Object Patch 因 type / endpoint 变化必须 replacement 时，成功结果可以返回旧 Ref → 新 Ref transition，帮助调用方继续本次工作；KG OS 不把该 transition 持久化为第二套 Knowledge identity / alias，也不让后续对象级 History 自动跨两个 `r:<id>` 合并生命周期。
- 依据：Lithograph Relationship identity 独立且 type / endpoint 变化通过新 Relationship 表达；持久保存 replacement continuity 会重新建立 KG OS 自己的 Knowledge identity mapping，与“直接复用 Lithograph element identity”冲突。
- 备选：为所有 replacement Relationship 建立 KG OS stable knowledge ID；把 Ref transition 永久记录进 semantic graph。
- 取舍：持有旧 `r:<id>` 的调用方必须使用当次 mutation result 更新引用，Definition-level 批量 replacement 后则重新 Graph query；换取不引入第二套持久身份和历史真源。

### D21 重叠聚合按显式 logical delta 归一化

- 决定：同一共享资源出现在多个 Definition 中可以正常读写；相同 slot 相同显式目标合并一次，不同目标或删除/修改竞争整体冲突。未修改的副本只是上下文。
- 依据：展示聚合不是存储复制；按读取重叠直接拒绝会把内部复杂度再次推给 AI。
- 备选：旧 parent/child 或多视图一律拒绝，或按 entry 顺序覆盖。
- 取舍：compiler 必须先辨识资源与真正变化再执行；冲突定位到聚合字段，不要求调用方切换底层 API。

### D22 无有效 Object delta 不创建新 State

- 决定：Object Patch 在解析、归一化并比较 target Object set 后，如果没有产生任何 Ontology / Knowledge Snapshot change，则不执行 Lithograph mutation，不创建 Commit，成功结果的最终 State 仍是 `baseState`。需要内容不变但创建新 State 的调用方必须显式使用 Evolution `state.create`。
- 依据：Object Patch 表达对象状态变化，而 KG OS 已经有专门的 `state.create` 表达业务上的 empty-delta State；让普通 Patch 因无效编辑产生空 Commit 会混淆两种意图并污染历史。
- 备选：所有 syntactically valid Object Patch 都创建 Commit，即使 effective delta 为空，完全继承 Lithograph mutating-query write-intent 语义。
- 取舍：Object Patch 的 write-intent 不单独记录空状态；需要这种历史事件时调用方多一步显式 `state.create`，换取更可预测的 Object mutation history。

### D23 Object Patch 内已有对象引用统一按 base State 解析

- 决定：Object Patch 中所有指向 baseState 已存在 Object 的引用，无论出现在 entry target 还是另一个 Object 的内容中，都使用并解析 baseState Object Ref。若同一 Patch rename 该 Object，KG OS 依靠已解析的逻辑对象连续性把引用带到目标 Snapshot；同一 Patch 不使用 rename 后尚未产生的新 Ref 重新定位它。本次新建 Object 则使用 request-local alias。
- 依据：strict base-State textual Patch 来自调用方实际看到的 base canonical YAML；要求 AI 在同一 Patch 中混用“现在的 Ref”和“未来的 Ref”会增加不可验证的引用时序，并使结果依赖 entry 顺序。
- 备选：允许 old/new Ref 混用并由 KG OS 猜测；要求 rename section 先执行后其它 section 才能使用新 Ref。
- 取舍：同一 Patch 中引用正在 rename 的已有 Object 时继续写旧 Ref，看起来不是最终展示值；换取所有引用都能在执行前确定解析，target Ref 只作为结果产生。

### D24 公共聚合边界不等于底层 ownership

- 决定：Domain 编辑自身组织；Knowledge 编辑自身图数据；Definition 可以统一编辑其属性、约束、索引与解释，即使底层由多个资源承载。
- 依据：一条逻辑需求可能合理地涉及多个底层 owner，KG OS 的价值就是确定性编排。
- 备选：旧 owner-only 规则禁止 Definition 内编辑 standalone resource。
- 取舍：读取摘要与 editable body 仍明确分离；无关对象内容不成为隐式写目标，shared resource 服从 D21。

### D25 Ontology 不镜像数据库资源目录

- 决定：Ontology 一级编辑入口为 Domain、Node Definition、Relationship Definition；图类型组织和底层 Schema resource 管理由 compiler 承担。当前 profile 之外的数据库管理能力不自动成为 KG OS 公共 API。
- 依据：完整覆盖用户模型需求不等于一比一包装所有数据库管理能力。
- 备选：旧规则要求所有 versioned Schema resource 都有独立公共 Object。
- 取舍：必须在现有聚合中表达已承诺的类型/关系/复合约束/多目标索引；不能借 profile 或 ownership 把常见操作退给调用方。

### D26 公共目标变化由 compiler 实现而非原地操作限制

- 决定：Patch 定义 KG OS 目标语义；compiler 可使用公开 DDL/DML staged replacement 实现逻辑更新。系统分配 Knowledge identity 不可任意改写，既有无隐式数据损失边界保留。
- 依据：底层缺少一个原地 ALTER/rename 不意味着 AI 要手工编排资源。
- 备选：把原生操作的一对一限制当作公共编辑模型。
- 取舍：不能实现合法无损目标时清晰报错；不能为模拟操作绕过约束或删除未授权数据。

### D27 Graph Type 是 compiler 管理的结构组织

> 后续调整：[D59](#d59-cypher-passthrough) 允许 Graph 执行底层 Schema / Graph Type Cypher；本条只限定 Ontology / Object 的聚合表达，不禁止直接 DDL。

- 决定：KG OS 从公共 Definition 集合合成需要的 Graph Type mutation，并保持未修改的结构和 reserved internal Schema。Graph Type 不成为另一个可全量编辑 Definition 的公共 Object。
- 依据：避免再次产生整图与局部 Definition 两套写入模型。
- 备选：完整透传 Graph Type AST，或要求 AI 先编辑独立 Graph Type。
- 取舍：真正图级管理能力需要实际使用需求再进入 KG OS 设计，不以底层存在为依据扩充 API。

### D28 Constraint 与 Index 纳入 Definition 编辑

- 决定：单字段规则放在 Property 附近，多字段规则放在 Definition；多 Definition 索引展示完整 targets，可从任一参与聚合修改。真实索引名称对 AI 可见，底层独立资源由 compiler 管理。
- 依据：用户需要一次读写完整局部模型；standalone 是底层组织，不是强制公共 CRUD。
- 备选：旧规则只允许 Constraint Object / Index Object 修改，或把 Index 隐藏为抽象 Search Boolean。
- 取舍：KG OS 负责确定命名、来源归并、作用范围、冲突与必要 rebuild/maintenance，不新增 Index UUID/owner registry。

### D29 聚合变化可以派生引用维护

- 决定：Definition / Property rename 由 compiler 同步更新 Domain、关系端点、约束与索引的引用，并保留未请求的配置与真实 Index name。
- 依据：调用方已表达完整逻辑目标，不应为保持同一引用重复编辑所有关联资源。
- 备选：所有引用者要求逐个 Patch，或 rename 顺带重置其它配置。
- 取舍：显式 delta 与派生变化不一致时整体冲突，支持同一 Patch 的多对象组合。

### D30 Evolution merge 必须保持 KG OS-valid Snapshot

- 决定：KG OS whole-Knowledge-Base merge 不以“Lithograph 没有 raw slot conflict”作为唯一成功条件；target/source 在 `merge.start` 前先解析并通过 KG OS consistency check，再用 Lithograph `expectedHead` CAS 保证 Session 实际 pin 的 target 不发生 check-then-use 漂移；候选 merge result 还必须满足 KG OS 的 Binding coverage、internal graph / Schema isolation 等 consistency invariants。KG OS 在 Lithograph Merge Session 的**固定 revision**上完成 candidate validation，再把同一 revision 交给 `merge.finalize`；Lithograph finalize 同时检查 session revision 与 target Branch pinned head，因此 validation 后 resolution 或 target head 任一变化都会拒绝提交。fast-forward source/candidate 无效时同样不得移动目标 Branch。
- 依据：Ontology semantics 与 Lithograph Schema 是同一 State 的两个组成部分，底层按独立 logical slots 合并后仍可能组合成 KG OS 无法解释的状态；公共 Evolution 不能主动生成一个随后 Object read 就报 consistency error 的 State。
- 备选：完全透传 Lithograph merge，只在后续 Object read 时发现 KG OS inconsistency；让 Lithograph 调用 KG OS callback；在 merge 后自动猜测并修复 Binding；先提交 invalid Merge Commit 再自动 revert。
- 取舍：KG OS merge 比 raw Lithograph merge 多一层业务一致性验证和一次 candidate read；换取不把 KG OS 语义写入 Lithograph、没有长 writer transaction，并保证所有通过 KG OS finalize 的 State 满足当前 KG OS 设计不变量。

### D31 Invalid Lithograph Snapshot 只允许 Evolution 诊断，不继续演进

> 后续调整：[D59](#d59-cypher-passthrough) 取消 Graph 对 KG OS-invalid Snapshot 的执行限制；本条仍约束 Object / Ontology 和高层 Evolution，不禁止直接 Cypher 诊断或修改。

- 决定：绕过 KG OS 产生且不满足 Binding / internal Schema 等 invariants 的 Lithograph Commit 保留在底层历史中；KG OS Evolution topology / metadata read 可以标记并诊断它，但 Object / Graph data capability、business History/Diff 和所有会创建新 State、推进 Branch 或创建 / 移动 Tag 到目标 Snapshot 的 KG OS mutation 都拒绝使用 invalid base / target。History 在 invalid / pre-KGOS ancestry boundary 终止，不跨边界猜 continuity。Commit Data set/clear 与 Branch/Tag delete 只修改 sidecar/ref cleanup，可以作用于 invalid State。KG OS v1 不自动修复这种 Snapshot。
- 依据：底层 immutable history 不能被 KG OS 静默改写；但允许正常公共写继续基于 invalid state 会让 inconsistency 扩散到更多 Commit / refs，并使“KG OS public write 产生可读 State”不再成立。
- 备选：所有能力一律完全拒绝看 invalid Commit；允许 Graph 继续查询/写普通 Knowledge；自动重建 Binding 或跳过异常 internal metadata。
- 取舍：Evolution 仍能提供排障所需 topology / metadata，但业务数据访问需要先回到一个 KG OS-valid State 或由外部底层维护显式修复；换取不会通过 KG OS API 传播坏状态。

### D32 Textual Patch 只把 base→patched 差异视为显式 target change

- 决定：Update / Rename / Restructure entry 应用 textual Patch 后，KG OS 将 patched YAML 解析得到的 Object Value 与 base canonical YAML 对应的 Object Value 比较，只把实际变化的 logical slots 作为调用方显式 target delta；Rename entry 的 old/new target 另外提供顶层 identifying locator 的显式 rename delta。未改变字段是 Patch context，不具有“锁定旧值”的 PUT 语义。Mandatory rename-derived rewrite、locator rewrite 和当前操作所需 consistency change 可以更新这些 untouched slots；若派生变化与显式 delta 同时写同一 slot 且目标不同则 conflict。
- 依据：文件 Patch 天然表达局部编辑。若把 patch 后整份文本当成 full replacement，任何 Definition rename 都会与同时修改相关 Knowledge Object 的无关字段产生伪冲突，因为它们的 base 文本仍显示旧 label / type / property ref。
- 备选：Object Patch 等价完整 PUT；要求 AI 在每个受影响 Object entry 中手工同步所有派生字段；按 entry 顺序最后写入者获胜。
- 取舍：compiler 必须执行 canonical parse + logical diff，而不能只 parse final text；换取真正的 Git Extended Diff 局部修改语义、可组合多 Object mutation 和确定的冲突检测。

### D33 KG OS v1 只 bootstrap 空 Lithograph Knowledge Base

> 后续调整：[D59](#d59-cypher-passthrough) 允许启动完成后的 Graph 直接访问底层 Snapshot，不再把 pre-KGOS / invalid 历史一律限定为 Evolution 诊断；[D68](#d68-reserved-ontology-schema) 进一步冻结 bootstrap 的 exact reserved Graph Type，并明确空 Ontology 不创建 sentinel / Domain / Binding data，因此本条“semantic graph 初始状态”只表示允许为空的内部数据状态。空库 bootstrap 与不自动 adoption 的规则不变。

- 决定：KG OS v1 只在 Lithograph empty Root State 上 bootstrap 自己需要的 reserved internal Schema resources；空 Ontology 的 internal semantic graph可以为空。bootstrap 必须在一个 Lithograph explicit transaction 中以 Root Commit 为 `expectedHead` 完成，并只产生一个新的 KG OS-valid Commit。KG OS 从该 State 开放公共业务能力；不自动 adoption 已经存在调用方 graph / Schema history 的任意 Lithograph database。正常 v1 bootstrap 不产生 durable intermediate invalid Commit，pre-KGOS Root 只按 D31 诊断可见。
- Bootstrap Commit metadata：system bootstrap不传 `author/message`、不写 State Data，最终首个 KG OS-valid Commit 的 `author/message` 为 `null`；不使用 OS user、host、daemon version或固定伪用户填充调用方 metadata。
- 依据：Definition / Property Binding coverage 与 reserved internal Schema 是 KG OS-valid State 的硬不变量；自动接管已有数据库必须决定如何为既有 Schema 生成 Binding、如何解释已有业务语义和历史连续性，这不是启动时可以确定性猜测的事情。
- 备选：首次打开时自动为所有已有 Schema element 创建 Binding；允许没有 Binding 的 Schema 逐步懒迁移；直接把现有 database 一律视为有效 KG OS State。
- 取舍：任意已有 Lithograph 数据库不能由 KG OS 自动补 Schema/Binding后“挂载”为 KG OS，需要未来显式 migration / import 设计；但 v1 不保存 provenance sentinel，若一个已有 `main` Snapshot 已经由外部工具显式构造成完全满足当前 KG OS-valid persistence invariants，启动只做 validation并可按既有 KG OS State打开，不需要也不执行 adoption。bootstrap 会短暂持有 Lithograph explicit transaction 的 single-writer reservation，但换取所有由 KG OS bootstrap 产生的公开 State 从第一个 Commit 起满足当前一致性不变量。

### D34 Object 使用单一 logical value、canonical YAML 与 JSON representation

> 后续调整：[D73](#d73-object-read-patch-surface) 将通用 Object read 收敛为 batch structured result：HTTP adapter 传输 `ObjectReadResult` JSON，canonical YAML / raw JSON body 由 CLI/SDK 对同一次 read 得到的 Object Value 做 presentation。下文关于单一 logical value、YAML/JSON 两种 serialization 与 YAML 作为唯一 Patch base 的决定继续有效；旧的 per-object HTTP `Accept` negotiation 不再定义当前通用 Object read。

- 决定：每个 Object 在目标 State 中只有一份逻辑 Object Value。v1 对外支持 canonical YAML 与 equivalent JSON 两种 serialization；YAML 是唯一 canonical editable representation 和 Object Patch base，JSON 是同一 Object Value 的等价结构化 representation。KG OS 不定义自己的 YAML 方言：标准 YAML 输入只要能无歧义解析并映射到合法 Object Value 即可接受，后续读取再由 KG OS renderer 规范化为 canonical YAML。调用方 presentation 不增加 `representation.mode/format` 之类业务字段；SDK 中的 structured Object 只是 JSON / Object Value 的语言内解析结果，不是第三种 wire format。
- 依据：YAML 对自然语言长文本和 AI 局部编辑更友好，Git Extended Diff 需要唯一稳定文本基线；JSON 则是程序、SDK 与 Web 的成熟结构化交换格式。把二者都映射到同一 Object Value 可以同时满足 AI-first 编辑与普通 API 消费，而不建立两套对象模型或要求 Patch 携带 serializer selector。
- 备选：只提供 JSON；让 YAML / JSON 都成为 Patch base；自定义 `representation` request object；定义 KG OS-specific YAML subset / dialect。
- 取舍：KG OS 需要 deterministic canonical YAML renderer，并同时维护 JSON serializer；调用方以非 canonical 标准 YAML 表达同一值时可以写入，但下一次 `read` 会被规范化。HTTP 的具体 route / batch envelope、CLI command 与 SDK method 仍属于 transport contract，不由本决定冻结。

### D35 公共 StateRef 直接复用 Lithograph Version Descriptor

- 决定：KG OS v1 的 StateRef 直接使用 `commit/<64-hex>`、`branch/<name>`、`tag/<name>`；所有 resolved State 一律返回 `commit/<64-hex>`。KG OS 不再设计 `state/...`、裸 Commit ID 或第二套 ref alias。
- 依据：Lithograph 已经冻结无歧义 version descriptor、Branch/Tag resolution 与 pinned Snapshot 语义；再包装只会增加转换而没有新的产品语义。
- 备选：新增 `state/<id>`；只返回裸 Commit ID；为 Branch / Tag 分别建立 KG OS JSON reference object。
- 取舍：KG OS wire 直接暴露 Lithograph 的版本 descriptor 形态，但仍只暴露 KG OS 允许的 Evolution 能力，不因此提升全部 Lithograph Version Procedure。

### D36 公共 Ref 使用 canonical typed string

- 决定：公共业务 aggregate 使用 node:/relationship:/domain:，Knowledge 使用 n:/r:；名称 component 采用 RFC 3986 percent-encoding。new:<kind>:<alias> 只在本次 Patch 中引用新建顶层对象。
- 依据：精准定位不需要为每个 Property/Constraint/Index 增加独立 API 或新的永久身份。
- 备选：裸名猜 kind，或全局 UUID / 文件路径 identity。
- 取舍：Property rename 使用 Definition 内显式输入，不扩充顶层 Ref；字段位置仅用于诊断和 Diff。

### D37 公共 capability 先冻结 transport-neutral logical wire

- 决定：Object / Graph / Evolution 先冻结本文 request/result/error logical shape；HTTP route、CLI command、SDK method 与具体 metadata carrier 只做 adapter mapping，不得改变字段语义或创建 adapter-specific capability。
- 依据：当前产品明确需要 CLI + Skill、SDK/Web 消费，但尚无要求把某一种 transport 变成 Kernel 产品语义；先冻结一个逻辑合同可以避免为 HTTP、CLI、SDK 维护三套接口定义。
- 备选：现在直接冻结 REST path / HTTP header；CLI 与 SDK 各自独立设计；等实现时再临时决定所有 wire shape。
- 取舍：后续 adapter 仍需各自 reference/usage 文档，但它们只能映射已确认逻辑合同，不能重新决定 StateRef、ObjectRef、pagination、typed value 或错误语义。

### D38 `__kgos_` 是 v1 reserved internal persistence namespace

> 后续调整：[D59](#d59-cypher-passthrough) 保留内部持久化名称和 Object / Ontology reserved 检查，但 Graph 不按该 prefix 拦截输入、输出或写入。[D68](#d68-reserved-ontology-schema) 明确 prefix 约束的是 KG OS **显式命名**的 internal identifier；Lithograph 因 reserved Graph Type 自动派生的 dependent Constraint / backing资源按 owner/origin/classification识别，不要求重命名为 `__kgos_`。

- 决定：KG OS 显式命名的 internal graph / Schema identifiers 统一保留 exact UTF-8 prefix `__kgos_`，并使用本文冻结的 marker / Binding / Domain / Relationship / Property key 编码。调用方公共 mutation 不能创建或修改该 namespace；命中时返回 `RESERVED_IDENTIFIER`。这些 KG OS-chosen 名字是持久化格式的一部分，未来改名必须显式 migration。Lithograph 自动派生 resource name 不属于 KG OS-chosen namespace，仍按其公开 ownership metadata 归类。
- 依据：internal Ontology semantic graph 与调用方 Knowledge 共存在同一 Lithograph graph / Schema，需要一个确定、可在 mutation 前拒绝冲突且可由 `graphView` 隔离的持久化 namespace；如果只写“实现时任选内部名”，不同版本会无法稳定解释历史 State。
- 备选：每次启动随机前缀；仅依赖隐藏 element ID；把 internal semantics 放 SQLite side table；把具体名字长期留给实现自行选择。
- 取舍：调用方不能使用 `__kgos_` 开头的 Schema / graph identifier；换取 internal history、Graph View isolation、Schema bootstrap 与 migration 有稳定编码，同时不建立第二套数据库或绕过 Lithograph。

### D39 Object Patch 使用 Lithograph explicit transaction 作为单一 State boundary

- 决定：所有存在有效 target delta 的 Object Patch 都在一个 Lithograph public explicit transaction 中执行。KG OS 在 `tx_begin` 传入 target Branch 与 `expectedHead = baseState`，随后只执行标准 Cypher 25 graph / Schema / Constraint / Index mutation；成功 `tx_commit` 恰好产生一个 Lithograph Commit / KG OS State。任何 query / callback / validation / commit failure 都由 Lithograph fail-closed auto-abort，不留下 intermediate Commit；`BRANCH_HEAD_MOVED` / expected-head mismatch 映射为 `STALE_BASE_STATE`。无有效 target delta 的 Patch 在 strict base check 通过后直接返回 `baseState`，不启动 mutation transaction、不创建 State。
- 依据：KG OS 的一次 Object Patch 是一个上层 logical mutation unit，Definition / Property 的 Structure、Binding semantic graph、必要 Knowledge data rewrite 与 index maintenance 必须在同一个 public State 中共同成立。Lithograph explicit transaction 已把多个标准 Cypher execution 定义为一个 Commit boundary，并在 writer ownership 下提供 `expectedHead` CAS，因此 KG OS 不再需要 raw Structural Patch、caller-owned SQLite transaction 或 hidden intermediate State 来实现这一不变量。
- 备选：继续让每个底层 query 各自形成 Commit；用 caller-owned SQLite transaction 只做 durability atomicity；让 KG OS 构造 Lithograph Structural Patch 作为第二套 mutation API；事后 squash/rewrite intermediate history；建立 KG OS 自己的 transaction/version layer。
- 取舍：Object Patch compiler 必须在进入 explicit transaction 前完成尽可能多的 parse / logical planning / conflict validation，并保持 transaction 短小，因为 Lithograph v1 transaction 持有 single-writer reservation；换取一个成功 Object Patch 与一个 KG OS State 一一对应、strict base 无竞态、History 始终可解释，并继续以 Cypher 25 作为唯一正常底层 mutation language。

### D40 Object mutation 保持单一 Patch surface，新增对象只增加最小 request-local alias 语义

- 决定：KG OS v1 不增加独立 `save` / `create` / `update` / `replace` / `upsert` 核心 mutation capability；Object `patch` 继续统一表达 Add / Update / Delete / Rename / Restructure。所有新增 Object entry 一律使用 `new:<kind>:<alias-component>` 作为 request-local target，同一个 token 可以出现在本 Patch 内其它 Object Ref slot 中；成功后通过 `created` 映射到最终 owner-backed Object Ref，alias 随请求结束失效。`new:...` 明确是 KG OS application semantic，不冒充 Git / YAML 标准，也不是持久 Object identity。
- 依据：`save` 并不能消除“同一请求中新建 Object 尚无最终 Ref、但需要互相引用”的问题，反而必须重新定义 create-vs-update、full replacement、缺失字段、upsert、batch 与并发基线，形成第二套 mutation contract。Git Extended Diff 已经成熟表达新增、修改、删除、rename 与多 target Patch；YAML 1.2 已经表达 Object Value；两者唯一没有定义的是 KG OS 业务 Object 在最终 Ref 产生前如何被同一 Patch 其它 entry 引用，因此保留一个受限 request-local alias 是当前最小必要自定义语义。
- 备选：增加 `save(Object)` 并按 Ref 是否存在决定 create/update；分别建立 create/update/delete API；采用完整 JSON:API Atomic Operations 等另一套 mutation protocol；对 name-backed Object 预测未来 Ref、只为系统分配 identity 的 Object 使用 alias。
- 取舍：公共合同保留一个 KG OS-specific `new:<kind>:<alias>` token，需要 parser / validator / error mapping 明确支持；换取只有一个 Object mutation mental model、所有新增 Object 使用同一定位规则、multi-Object cross-reference 不依赖执行顺序或未来 Ref 猜测，也不引入第二套 CRUD / save / upsert surface。标准覆盖的 Patch/YAML/path escaping 部分仍全部交给 Git、YAML 1.2 与 RFC 3986。

### D41 Evolution Merge 使用 Lithograph Merge Session 渐进解决冲突

- 决定：KG OS v1 的 whole-Knowledge-Base Merge 使用 Lithograph public Merge Session，而不是一次性 `merge(source,resolutions)`。公共 Evolution 暴露 `merge.start/list/get/conflicts/resolve/finalize/abort`：list 用于发现/恢复未完成 Session，conflict 分页读取，resolution 可以跨多次请求逐步提交；resolve/finalize/abort 都使用 expected revision 保护并发 mutation。Session token 只是未完成 merge 的 operational identity，不是 StateRef/ObjectRef。公开 `conflictId` 直接复用 Lithograph opaque conflict identity，KG OS 只负责 conflict slot/value 的业务投影与反向 value mapping，不维护第二套 conflict identity。KG OS 不建立第二套 merge workspace、conflict persistence 或 merge engine。
- 依据：实际 Knowledge Base merge 可能产生远超一次 AI context / API response 能承载的 conflict；要求一次提交全部 resolution 会把可恢复的冲突解决变成全量重算。Lithograph Session 已固定 `ours/theirs`、持久保存 resolution、提供 revision CAS 和 candidate read，因此 KG OS 可以只负责把底层 conflict 投影成 Object/Knowledge 语义并在 finalize 前做业务 consistency validation。
- 备选：一次性 merge + 全量 conflict/resolution；KG OS 自己持久化 conflict session；让 AI 每次重新执行 raw merge 并重传已解决 conflict；通过 Object Patch 直接编辑 merge candidate。
- 取舍：Evolution Merge 从单次 request 变成显式多步 lifecycle，调用方需要保存 `session + revision` 并在结束时 finalize/abort；换取 bounded pagination、断点恢复、AI/人工渐进解决大量冲突、无 intermediate State，以及 KG OS-valid candidate 的原子 finalize 保证。

### D42 KG OS v1 使用 `kgosd` 本地 daemon 与 Rust / TypeScript 分层

> 后续调整：[D63](#d63-typescript-integrated-web) 曾将 kgosd / Kernel 改为 TypeScript + Node.js，[D65](#d65-go-runtime) 又改为 Go；[D72](#d72-local-install-runtime-onboarding) 保留 daemon ownership，但把普通用户 lifecycle 改为业务 CLI 自动确保 Runtime 可用。下列语言与用户 lifecycle 细节只保留历史依据。

- 决定：KG OS v1 采用本地 daemon 形态，`kgosd` 作为统一访问入口并承载 KG OS Kernel。`kgosd`、Kernel、Lithograph host/client、projection/compiler 与 consistency validation 使用 Rust；SDK、CLI、Web 与 Skill / 生态集成使用 TypeScript / npm。上层 client 不直接打开 SQLite 或绕过 `kgosd` 访问 Lithograph。本决定确认 process boundary；具体本地 transport 后续由 D44 冻结。
- 依据：这套分层在 2026-09-08 的已确认技术架构中已经成立；2026-09-10 引入 Lithograph 时，旧 Graph Engine / FTS5 / sqlite-vec 数据库职责被整体替换，但没有后续 decision 否定 daemon 形态或 Rust / TypeScript 分工。恢复这部分可以重新明确 process ownership、数据库访问边界和上层交付生态，同时与 D1/D6/D37 完全兼容。
- 备选：让每个 CLI / SDK / Web client 直接加载 Lithograph 并打开 Knowledge Base；把全部上层产品面改为 Rust；把 KG OS v1 改为必须部署的远程 server。
- 取舍：KG OS 需要维护一个本地服务进程以及 client ↔ daemon transport / lifecycle；换取单一数据库 owner、稳定的 Kernel 边界、各上层 adapter 行为一致，以及 TypeScript/npm 生态可以在不绑定 SQLite/Lithograph ABI 的情况下独立演进。

### D43 kg CLI 提供渐进 Ontology read、batch edit 与 scoped Patch

- 决定：`kg ontology` 输出只读 Markdown 概览/详情并支持多 Ref batch read；`--edit` 同样支持多 Ref，单 Ref输出 canonical YAML，多 Ref输出由相同 canonical bodies 组成的标准 YAML multi-document stream。普通 Ontology 修改使用 `kg ontology patch`，该命令只收窄 target kind，底层继续复用 Object Patch。通用 `kg object patch` 保留给 Knowledge 或 Ontology + Knowledge 原子修改。其余 Object/Graph/Evolution 命令、显式状态、JSON/streaming 和非交互行为保持。
- 依据：让 AI 沿明确来源读取，必要时拿到可被程序精确解析的编辑基线，而非搜索文件或组合低层 CRUD。
- 备选：旧 CLI 只允许 Object list/search/read，或增加每类资源的独立修改命令。
- 取舍：Ontology 是明确的文本输出例外；batch read/edit 需要统一 State 与整体失败规则。Multi-document framing 增加少量 CLI presentation 规则，但不改变任一 Object body，也不建立文件目录或 wrapper schema。`ontology patch` 增加一个职责更清晰的 CLI spelling，但不复制 Patch engine / concurrency / transaction。CLI 参数与完整输出合同由 cli.md 拥有。

### D44 `kgosd` 使用可配置 HTTP bind 与 `~/.kgosd/` 本地运行目录

> 后续调整：[D54](#d54-kg-home) / [D55](#d55-single-token-auth) 曾分别替换固定home与no-auth；[D77](#d77-explicit-instance-root) 进一步删除默认home / `KG_HOME` 与fixed/configured bind，改为显式 Instance Root + CLI-managed `127.0.0.1:0` dynamic endpoint。D44 现在只保留“Web/API 同daemon同origin、HTTP作为client transport”的历史来源。

- 决定：KG OS v1 的 `kg` / SDK / Web 统一通过 `kgosd` 的 IPv4 HTTP 访问 Kernel；`~/.kgosd/config.toml` 同时支持 `server.host` 与 `server.port`，默认分别为 `127.0.0.1` 与 `4765`。`server.host` 是 IPv4 bind address，可以显式配置 LAN address 或 `0.0.0.0`；端口占用时启动失败，不自动切换随机端口。`kgosd` 同时提供 Web 与 API，使 Browser 使用同 origin。daemon home 固定为 `~/.kgosd/`，职责分为 `config.toml`、`kgosd.lock`、`logs/` 与 `data/`。v1 不定义 token、API key、登录或其它 authentication / authorization。
- 依据：默认 loopback 满足本机使用；`host` 配置允许用户明确选择其它 bind address，而不需要新增第二套 daemon/runtime 模式。Web 是正式 Human-facing interface，需要稳定的 configured origin；CLI/SDK/Web 共用 HTTP 可以避免 Unix socket、Named Pipe、gRPC 与 Web transport 多套实现。一个明确 daemon home 让配置、当前运行状态、日志和持久 runtime data 有统一可发现位置。用户明确选择 v1 不引入 token/auth。
- 备选：每次启动随机端口 + runtime descriptor；CLI 使用 Unix Domain Socket、Web 另走 HTTP；gRPC；把配置/运行状态分散到各平台 config/data/run 目录；本地 token authentication。
- 取舍：固定默认端口可能与其它本地程序冲突，因此支持显式端口配置并在冲突时 fail-fast；显式配置非 loopback host 会把同一个**无认证** Web/API 暴露到对应网络，v1 不因此自动增加认证、TLS 或权限隔离。`0.0.0.0` 是 bind wildcard，不作为 CLI connect host；本机 CLI 对该配置使用 `127.0.0.1`。`kgosd.lock` 增加一个极小的 runtime primitive，但避免 PID file / daemon descriptor 与 config endpoint 漂移。`data/` 的 Knowledge Base 布局和一个 daemon 管理一个还是多个 Knowledge Base 仍需后续设计。
- 后续替换：D54 将固定 `~/.kgosd/` 收敛为可通过 `KG_HOME` 选择的单 profile/单 Knowledge Base target，并关闭 `data/` layout gap；D55 用 persistent single-token authentication 取代本条的 no-auth 决定。D44 其余 HTTP bind、固定端口失败与 same-origin Web/API 规则继续有效。

### D45 `kgosd` lifecycle 使用 startup-only config、OS file lock 与显式 CLI 控制

> 后续调整：[D72](#d72-local-install-runtime-onboarding) 已删除公开 daemon-control CLI并改为业务命令auto-start；[D77](#d77-explicit-instance-root) 又把lock作用域改为显式root，并允许locator发布 `pid/endpoint/version`。下文显式start/status/stop/restart、lock不保存PID/version与fixed configured endpoint的描述只保留历史依据。

- 决定：`kgosd` 是 foreground server，不 self-daemonize。每个 `~/.kgosd/` profile 通过 `kgosd.lock` 的 OS-level exclusive lock 保证单实例，并在 active lock 文件中只发布当前本机可连接 endpoint，不保存 PID/version/startedAt。`config.toml` 只在 daemon 启动时读取；运行中修改不 hot reload、不改变 effective config、也不触发自动退出。`kg daemon start/status/stop/restart` 是 v1 明确的 lifecycle commands：start 负责 background spawn 并等待 ready，status 使用 lock ownership + HTTP control 判断真实状态，stop 通过当前 active endpoint graceful shutdown，restart 显式 stop 后重新启动并应用最新 config。普通业务命令从 active lock 解析当前 endpoint，daemon 不存在时失败，绝不隐式 auto-start。
- 依据：只依赖 `config.toml` 无法在运行中配置已改变后找到旧 daemon；保存完整 `daemon.json` 又复制 endpoint、PID 和可过期状态。OS file lock 天然随进程死亡释放，可以把“实例是否 active”交给 OS，同时只保存解决当前定位问题所需的 endpoint。startup-only config 避免为 host/port 引入 listener hot-reload、partial config write、bind rollback 与隐式 shutdown 复杂度；显式 restart 让配置生效边界可观察。
- 备选：`run/daemon.json` + PID；运行中 watch/reload `config.toml`；配置变化自动退出；普通业务命令自动拉起 daemon；通过 PID signal 作为主要 stop channel；为不同平台分别使用 Unix socket / Named Pipe lifecycle channel。
- 取舍：v1 没有 PID-based `--force` stop；如果 lock owner 仍存在但 HTTP control channel 已不可用，CLI 只能报告 unavailable，由用户或外部 supervisor 终止异常进程。`kgosd.lock` 文件在 crash 后可以残留，但没有 active OS lock 时它不表示 running，下一次 owner 会覆盖 stale content。OS service auto-start/registration、background detach 的平台细节与 exact control route 仍是工程实现问题，不改变 lifecycle semantics。

### D46 Ontology 交互基线修正（2026-09-15）

- 决定：保留 Lithograph + KG OS semantic graph 的持久化架构，改为全局/Domain/Definition 渐进读取与 Domain/Definition aggregate 编辑。具体合同以 ontology.md、object.md、cli.md 为准。
- 授权依据：用户明确要求 KG OS 把底层不方便 AI 使用的能力统一起来，再要求整体整理、修正历史问题并写入设计。底层的独立 ownership 不能成为要求 AI 逐个操作资源的理由。
- 被替换：D8/D21/D24/D25/D27/D28 原有 Object-fragment discovery、禁止聚合编辑 standalone resource 和全部底层资源顶层暴露规则；D14/D19/D36/D43 及相关解释同步调整。本文件已就地更新当前决定；旧原文保留在 Git 历史，不再作为并行有效规范。
- 未采纳的讨论：虚拟文件/操作系统磁盘、巨大可编辑 Markdown、Ontology search、隐藏真实 Index 名、把 description 一律改成数据库必填、强制 Domain tree/DAG，均不是本次设计结论。
- 最小工程补充：对共享资源做显式 delta 归并；Property rename 使用 input-only renameFrom；匿名具名资源确定性命名。这些只解决当前实际歧义，不建立新插件、DSL 语法、公共资源类型或持久化 Schema 副本。
- 取舍：编译与反向读取的复杂度由 KG OS 承担。此处更新设计，不宣称 CLI/compiler 已实现；本次不改变 Knowledge Cypher、Evolution transaction/history、runtime、licensing 或 Lithograph 产品合同。

### D47 Ontology 读取/编辑支持 batch，写入提供 scoped patch（2026-09-15）

- 决定：Ontology read / `--edit` 一次可以请求 1..100 个 typed Ref；所有目标共享一次解析出的 immutable State，结果保持请求顺序，任一目标失败则整个 batch 失败。多 Ref `--edit` 使用标准 YAML 1.2 multi-document stream，每个 document body 与单 Ref canonical YAML 相同。普通 Ontology write 使用 `kg ontology patch`，其逻辑语义完全复用 Object Patch，只限制为 Domain / Definition aggregate。
- 授权依据：用户明确确认 `kg ontology patch` 使职责更单一，要求读取支持批量，并随后确认批量 `--edit` 采用标准 YAML multi-document stream。
- 约束：Overview 仍用零 Ref且不可 edit；batch 中每个 Domain 可以返回自己的 continuation cursor，cursor continuation 用对应单 Ref + resolved State 单独继续。`--edit` 不接受 pagination；stream framing 的 state/ref comment 不进入 Object Value 或 Patch hunk。跨 Ontology + Knowledge 的原子显式修改继续使用通用 Object Patch。
- 取舍：AI 可以一次加载或编辑一组相关 Definition，减少调用次数且不会混入不同 Branch head；采用 YAML 标准 document stream 而不是自动拆文件或自定义 wrapper，保持单对象 canonical YAML 与 multi-object Git Patch 一一对应。

### D48 Embedding Provider 是 kgosd 全局运行配置，语义向量由 KG OS 托管（2026-09-15）

> 后续调整：向量生成、参数转换、内部 Property 与写入/合并刷新已由 [D57](#d57-managed-semantic) 替换；全局默认配置与简化 Ontology 的方向延续。

- 决定：`~/.kgosd/config.toml` 必须配置一个 daemon-global embedding service/model/dimension；没有合法配置就不开放 Knowledge Base。Ontology 的 `type: vector` 不再要求调用方定义 embedding Property/model/dimension，而是声明一个或多个 String source fields 需要语义检索。KG OS 使用全局 service 生成 managed vector materialization；查询时调用方继续写原始 Lithograph Cypher `SEARCH`，仅把对应 Graph parameter 写成 `{"$semantic":"..."}`，KG OS 在 adapter 层把该 parameter 转成 Vector 后将**原始 Cypher**交给 Lithograph。v1 的具体 service protocol/config 由 D50 冻结。
- 授权依据：用户明确提出向量模型不应成为外部使用者负担，应由全局 TOML 统一配置，Ontology/调用方不重复声明；D53 进一步确认这份配置只属于 daemon runtime，不保存进 Knowledge Base。
- 边界：Embedding service 是确定性基础设施依赖，不是 Agent；credential 和 service/model config 都不作为 Knowledge Base State metadata 持久化。KG OS 不为此解析/改写 Cypher，也不提供 `graph embed` / `graph search`。`SemanticText` 只是一种 Graph params input marker，不是 Cypher 类型或持久数据；Vector 的公共暴露边界由 D49 统一冻结。SemanticText、semantic Index backfill 与 managed-vector refresh 都直接使用当前 daemon 的 `[embedding]`。修改配置后 restart 不比较历史向量来源、不产生 fingerprint mismatch，也不触发自动迁移；operator 负责保持同一 Knowledge Base 的 embedding semantic config 稳定。Full-text 不依赖 embedding service。
- 取舍：KG OS 必须承担参数预处理、向量生成、source→embedding 一致性、reserved managed data 隔离和 merge/mutation refresh；换取调用方只表达“哪些内容需要语义检索”，不重复管理 model、dimension、内部 vector Property 或 query-vector 生成，同时保持 Lithograph 是唯一 Cypher parser/planner/executor。Vector 的额外 public-profile 收窄与 staged-state 成本见 D49。

### D49 KG OS v1 不公开 caller-owned Vector 数据类型（2026-09-16）

> 后续调整：本条 reserved embedding Property、SemanticText 与 mandatory refresh 由 [D57](#d57-managed-semantic) 替换。[D59](#d59-cypher-passthrough) 进一步取消 Graph 的 Vector / identifier 输入、输出和 commit 前检查；[D69](#d69-ontology-constraint-profile) 又取消了公共 standalone `type` Constraint。当前 Ontology owner只把不可映射的 caller-owned Vector **Schema/Index**视为 Ontology consistency-invalid，不为纯 Knowledge Vector value做 startup全图扫描；Object在实际寻址含Vector的值时按自身profile拒绝。下列旧“整个 Snapshot一律invalid / Graph staged guard”不再是现行合同。

- 决定：KG OS v1 的 caller-owned Ontology / Knowledge / Graph public value profile 排除 Vector。`VECTOR<...>` 不能作为 Property `type` 或 type constraint `valueType`，Object/Knowledge 不能保存 caller-owned Vector value，Graph 不接受 raw Vector parameter，也不返回 Vector result；`type: vector` 只作为 Index type 表示 KG OS 托管 semantic index。Vector 仍由 Lithograph 完整支持，并仅在 KG OS reserved managed materialization 与 SemanticText 解析后的内部 query parameter 中使用。
- 授权依据：用户明确指出 Ontology 中不需要 `VECTOR<FLOAT32>(...)` 这类业务字段，并要求重新整理、优化和深度 review；此前已经确认向量模型与 query vector 不应成为外部使用者负担。
- 一致性边界：Lithograph Graph Type 是 open semantics，仅从 Ontology 禁止 Vector 不能阻止 `graph execute` 向未声明 Property 写 Vector。KG OS 因此不解析 Cypher，而要求 Graph mutation 在 durable commit 前基于确定 candidate / staged changes 完成 caller-owned Vector 与 `__kgos_` reserved-identifier validation，并在 semantic source 变化时把 managed refresh 纳入同一个最终 State；失败整体不产生 Commit。普通 staged validation 可以使用 Lithograph explicit transaction，但 Lithograph 当前合同禁止在持有 single-writer 时等待长时间网络 I/O，因此动态 semantic-source mutation 还依赖能在 writer 外完成 embedding、再以同一 expected base 原子提交的通用 candidate/preparation 能力；在该 readiness 关闭前不能用长网络 transaction 或第二隐藏 Commit降级实现。绕过 KG OS 直接产生 caller-owned Vector 的 Lithograph Snapshot 属于 KG OS-invalid State，按 D31 只允许 Evolution 诊断；Merge candidate 同样必须通过该不变量。
- 备选：继续把 Vector 当普通业务 Property；只在 Ontology 隐藏但允许 Graph 写入；为了拦截 Vector 另做一套 KG OS Cypher parser/rewrite；提交后再用隐藏 Commit 清理/补向量。前两项会形成公共模型旁路，后两项分别重复 Lithograph 查询层或破坏单-State 一致性，因此不采用。
- 取舍：KG OS 的 public value profile 成为 Lithograph value system 的有意子集，并要求 Graph write 具备 staged change inspection；换取外部使用者完全不管理 Vector 数据模型，同时保持 Lithograph 作为通用数据库的 Vector 能力不被 KG OS 产品边界反向限制。未来只有出现明确 caller-owned Vector 业务需求时，才单独扩展 KG OS public profile。

### D50 KG OS v1 只支持 OpenAI-compatible Embeddings API（2026-09-16）

> 后续调整：OpenAI-compatible 协议选择延续；HTTP 执行 owner、wire 映射与认证配置由 [D57](#d57-managed-semantic) 调整，当前只保留 api_key_env，不再支持内联 api_key；[D72](#d72-local-install-runtime-onboarding) 进一步要求 embedding 配置字段完整显式，similarity 不再靠缺失字段取默认，api_key_env 字段必须存在；[D84](#d84-late-bound-embedding-credential) 再把 env value 解析从 init/startup 移到 Provider operation-time，下面“启动时解析”只保留历史依据。

- 决定：v1 不提供 `provider` 配置、provider registry 或插件系统，唯一远端 embedding protocol 是 OpenAI-compatible Embeddings 子集。`[embedding]` 必填 `base_url / model / dimensions`，`similarity` 缺省 `cosine`；认证可用 `api_key` 或 `api_key_env`，二者互斥，也允许都不配置表示无认证。`api_key_env` 在启动时解析为非空环境变量；任一方式得到 credential 后使用 `Authorization: Bearer <credential>`。
- Wire 子集：KG OS 向 `${base_url}/embeddings` 发送 JSON `model + input`；`input` 支持 String / Array<String> 以便内部批量生成。v1 不发送 `dimensions/user/encoding_format` 或 provider-specific options。响应使用 `data[].index + data[].embedding`，每个 embedding 必须是 finite numeric array 且长度严格等于配置 `dimensions`；其它 OpenAI response 字段不是 correctness source。
- 授权依据：用户明确要求 v1 先只支持 `openai-compatible`，随后确认写入设计，并要求同时支持 `api_key_env` 与直接 `api_key` 配置。
- Secret / State：inline `api_key` 是支持的本地 secret 配置，`api_key_env` 是推荐的减少 secret 落盘方式；secret 不回显、不进入 State/Commit Data。KG OS 也不把 `base_url/model/dimensions/similarity` 复制或摘要成 State fingerprint/generation；它们只作为当前 daemon 的 runtime config 使用。
- 取舍：用户必须显式知道 model 的实际 output dimension，因为 KG OS 在无远端 health/probe 的启动设计下不能可靠自动发现；换取 config 可离线验证、底层 Index dimension 在首次远端调用前就确定，并避免为了未来假设中的其它 Provider 提前增加 provider 抽象。

### D51 SQLite Extension 统一由 startup source resolver 装配（2026-09-17）

> 后续调整：[D63](#d63-typescript-integrated-web) 曾将宿主改为 TypeScript / Node.js；[D65](#d65-go-runtime) 曾将服务端 / CLI 改为 Go；[D75](#d75-typescript-client) 随后只把 Client CLI 迁回 TypeScript而保留Go Runtime；[D66](#d66-lithograph-v030-sql-only) 进一步删除 application-facing Native query ABI / `sqlite3*` 要求；[D76](#d76-npm-distribution) 又把 official Lithograph / Provider source 从 Instance config 移到 platform native Runtime package；[D80](#d80-official-jieba) 再增加Runtime-owned official Jieba，并因FTS5同名registration覆盖语义要求caller additional extensions先加载、official Jieba最终注册。source resolver、content-addressed cache、每 connection加载同一批immutable artifacts与startup-only trust boundary继续有效。下文“Lithograph也必须由config声明”、optional entrypoint与Native ABI描述只保留历史依据。

- 决定：`~/.kgosd/config.toml` 使用 ordered `[[sqlite.extensions]]` 作为 **唯一 SQLite loadable-extension 配置入口**。Lithograph 自身、第三方 FTS5 tokenizer 与其它 SQLite extension 都使用同一机制；KG OS 不再把 Lithograph shared library 内嵌进 binary、写死安装路径，也不为“全文插件 / 向量插件 / Lithograph 插件”建立多套 loader。每个 entry 只表达 artifact source 与 SQLite load 参数，不声明业务 `kind/capability`；全部加载完成后由 `kgosd` 单独验证 KG OS 必需的 Lithograph public capability。
- Source contract：`source` 是 absolute local file path 或 absolute HTTPS URL。Remote source 必须配置 artifact SHA-256；local source 可选配置 expected SHA-256，但 resolver 总会计算实际 content hash。Direct `.so/.dylib/.dll` 直接形成 load artifact；`.tar.gz/.zip` 必须用精确 relative `library` 指出 archive 内要加载的 shared library。`entrypoint` optional，省略时使用 SQLite 标准 resolution。数组顺序就是每个 connection 的加载顺序，所有 entry 都是 required；v1 不增加自动发现、plugin registry、可选插件、任意 download headers 或 package dependency solver。
- Resolution / cache：所有 source 在 daemon startup 先解析为 `~/.kgosd/extensions/<sha256>/` 下的 immutable local artifact；remote 可以跟随有界 HTTPS redirect，但不能降级 HTTP。Archive extraction fail-closed 拒绝 absolute/traversal/symlink/hardlink/special entry，并受下载/解压资源上限约束。有效 content-addressed cache 可以离线复用，cache 删除只触发下次重新 resolve，不改变 Knowledge Base State。`latest` URL 可以使用，但 SHA-256 pin 阻止静默升级；正式可复现部署优先 version URL + hash。
- Connection / capability / security：每个新 SQLite connection 都加载启动时解析好的**同一批 artifacts**，不能因为 source/cache 后续变化让 connection pool 混用 native binary。Extension loading 只在 host C API 初始化窗口开启，加载完成立即关闭；Graph/Cypher 不获得 SQL `load_extension()` 权限。`kgosd` 需要 Lithograph Native ABI，但不通过配置 `kind` 指定它：daemon 从同一批 resolved libraries 自动发现并绑定**恰好一个**完整 Lithograph ABI 1 symbol family；实际 Native 调用仍要求该 library 已在目标 `sqlite3*` connection 上走 SQLite extension-load path 完成注册。Configured extension 是与 `kgosd` 同 OS authority 运行的 native code，配置文件属于 operator trust boundary；业务 API、Ontology 或 Agent 输入不能动态增加 extension。
- 授权依据：用户明确提出插件不应只服务 Full-text，应在统一配置区声明 KG OS 要加载的 SQLite plugins，并要求 Lithograph 自身也通过同一方式加载；随后确认 local path 与 HTTPS Release artifact 都作为 source 支持。
- 备选：把 Lithograph 静态/内嵌进 KG OS；只允许本地路径；按 Full-text/Vector 等功能建立专用插件区；由 analyzer/plugin 名自动下载最新 binary。前两项削弱 Lithograph 独立 SQLite-extension 边界或远程部署便利性，后两项会复制 loader、引入 registry/package-manager/自动执行不受 pin 的 native code，因此不采用。
- 取舍：运行配置变成平台相关，并且首次 remote resolve 需要网络；native extension 仍由 operator 信任，KG OS 不 sandbox。换取所有 SQLite 能力通过一个最小、可复现、可缓存、每-connection 一致的装配机制接入，同时保留 Lithograph 作为独立数据库产品。

### D52 Full-text analyzer 是 kgosd 全局运行配置，Ontology 不暴露分词实现（2026-09-17）

> 后续调整：[D72](#d72-local-install-runtime-onboarding) 保留 Ontology 不暴露 analyzer 与现有 versioned IndexDefinition 语义，并把 `[fulltext].analyzer` 改为初始化时必须显式给出；[D77](#d77-explicit-instance-root) 只把该初始化动作从 `install` 改名为 Instance `init`；[D80](#d80-official-jieba) 又把**新 Instance** 的 `init` 缺省解析改为Runtime-owned `jieba`并仍显式写入最终config。下文“省略整段默认 `unicode61`”、Jieba只能由caller extension提供等内容只保留历史依据。

- 决定：KG OS v1 的 Ontology Full-text Index 只声明真实 `name/targets/properties` 与 `type: fulltext`；不提供 per-index `analyzer/options/eventually_consistent/tokenizer plugin` 字段。Daemon startup config 的 `[fulltext].analyzer` 决定 KG OS **新建或因业务定义变化重建** Full-text IndexDefinition 时写入的 `fulltext.analyzer`，省略整段默认 `unicode61`；`fulltext.eventually_consistent` 固定为 false。Analyzer 是完整 FTS5 tokenizer specification string，但第三方 tokenizer implementation 由 D51 的 `sqlite.extensions` 在每个 SQLite connection 上提供，KG OS 不根据 analyzer 名称查找/安装插件，也不因配置变化覆盖已有 IndexDefinition。
- State contract：analyzer 不进入公共 Ontology，也不另存 fulltext-space fingerprint/generation。Lithograph Full-text IndexDefinition 自己正常保存创建时的 analyzer，这是数据库执行所需的 versioned Schema 内容，不是 KG OS runtime config 的第二份副本。已有 Index 不因 restart/config change 自动改写；KG OS 新建或因业务 targets/properties 变化重建 Index 时使用当前 `[fulltext].analyzer`。因此同一 Knowledge Base 的不同历史 State，甚至同一 State 的不同 Full-text Index，都可能来自不同 runtime analyzer；这种差异本身不是 KG OS consistency violation。
- Runtime / history：每个 connection 在 extensions 加载后、进入可用池前 probe 当前 `[fulltext].analyzer`，用于保证当前 daemon 能创建/重建新的 managed Full-text Index；这个 KG OS 自己执行的 capability probe 可以使用 `FULLTEXT_ANALYZER_UNAVAILABLE`。历史 query 使用目标 State 的实际 versioned IndexDefinition analyzer；当前 connection 没有注册旧 tokenizer 时，只让该次 Lithograph Full-text 操作按其实际公开 category 失败，daemon 与普通历史 read 继续可用。Graph passthrough 不解析 Cypher/message 再猜成 KG OS analyzer code。Remote extension hash 可以固定插件 binary，但 KG OS 无法仅靠 analyzer name 检测第三方插件外部词典/资源被原地替换；这是 operator/runtime reproducibility responsibility。
- Query boundary：KG OS 官方 Full-text 查询不提供 analyzer selector，省略 Lithograph query-time override，从目标 IndexDefinition 取得默认 analyzer。因为 Graph 保留原始 Cypher passthrough，KG OS 不新增 parser/rewrite 去拦截调用方显式写下的 Lithograph `{analyzer: ...}` 低层 query override；这种显式 escape hatch 只影响本次 Lithograph query、不修改 State，也不属于 KG OS managed Full-text 简化接口，AI-facing CLI/Skill/文档不得把它作为常规用法生成。
- 授权依据：用户明确要求 Full-text 像向量一样把底层策略放到全局配置，上层/AI 只表达需要全文检索，不理解 Ontology 中的 tokenizer 配置；随后进一步要求插件加载独立为通用 SQLite Extension runtime 配置。
- 备选：每个 Ontology Full-text Index 暴露 analyzer/options；把 analyzer 与 extension path 绑在同一 Full-text 插件配置；由 KG OS 内置 Jieba/其它分词实现。它们都会把 SQLite/FTS5 运行细节重新推给 AI、复制通用 extension loader，或让 Kernel 变成具体分词实现 owner，因此不采用。
- 取舍：KG OS 不承担 analyzer 配置版本管理或迁移，所以 operator 修改 runtime config 后不会统一已有历史定义；换取 Ontology 与查询心智模型显著简化，也避免为了低频配置升级引入全库重写机制。真实 analyzer 仍由 Lithograph versioned IndexDefinition 保留。

### D53 Full-text / Embedding 只使用当前 runtime config，v1 不做配置迁移（2026-09-17）

> 后续调整：Embedding 现在由实际 versioned IndexDefinition 保存 provider/config，历史 query 不使用当前 runtime 默认值，见 [D57](#d57-managed-semantic)。[D72](#d72-local-install-runtime-onboarding) 进一步把 Full-text / Embedding 定义为初始化后禁止修改；[D77](#d77-explicit-instance-root) 把该动作收敛为 Instance `init`。继续保持“不保存 fingerprint、不检测修改、不做自动迁移”；下文把配置修改视为正常流程的描述只保留历史依据。

- 决定：`[fulltext]` 与 `[embedding]` 只属于 `kgosd` startup runtime config。KG OS 不把它们复制、摘要或冻结到 Knowledge Base，不保存 search-space fingerprint/generation，也不在打开已有库时比较“这个 State/Index/Vector 是由哪套 config 生成的”。配置修改后 restart 正常启动并直接使用新值，不返回 config-space mismatch。
- Full-text：已有 Lithograph Full-text IndexDefinition 保留它创建时 versioned analyzer；当前 `[fulltext].analyzer` 只影响以后由 KG OS 新建或因业务定义变化而重建的 Full-text Index。KG OS 不因为 runtime analyzer 改变批量重建历史 Index。
- Embedding：SemanticText query vector、semantic Index backfill 与 managed-vector refresh 都使用当前 `[embedding]`。已有 Lithograph Vector IndexDefinition 保留创建时的 actual dimension/similarity，只有新建或因业务定义变化重建的 semantic Index 取当前配置；已有 managed vectors 也不因为 endpoint/model/dimensions/similarity 改变而自动重算。v1 不检测新旧向量是否属于兼容空间。真正发生 query/index dimension、Schema 或 provider 错误时按现有错误合同失败，但 daemon 本身不因历史配置未知而拒绝启动。
- Ownership：配置语义稳定性属于 operator responsibility。正常使用预期是在项目初始化阶段选好 analyzer / embedding service 并长期保持稳定；如果 operator 主动修改，KG OS 不承诺已有搜索结果与新配置语义兼容，也不提供自动 migration/rebuild/cutover。
- 授权依据：用户先明确希望采用简单实现、不为后续 Full-text / Vector 配置升级建立迁移系统，随后进一步确认已有 Knowledge Base 与新配置不一致也“照常启动”，最后明确配置无需初始化或保存到 Knowledge Base，运行时直接使用配置文件。
- 被替换方案：此前讨论过“把配置身份写入 State 并阻止 mismatch”、以及“创建新库后重放完整 Commit DAG 的可恢复全历史迁移”。两者都为当前不存在的配置升级需求引入显著状态机、历史重写和运维复杂度，因此不采用。
- 取舍：v1 无法防止 operator 把已有 managed vectors 与新的 query embedding 配到不同语义空间，也不会统一历史 Full-text analyzer；这是刻意接受的简化。换取 runtime、State、Evolution 与 daemon lifecycle 都不需要配置版本管理。

<a id="d54-kg-home"></a>

### D54 `KG_HOME` 是单 runtime profile 与单 Knowledge Base target（2026-09-17）

> 后续调整：单Instance、单daemon、单 `kgos.db` 的决定延续；目录中的独立cache.db已随[D57](#d57-managed-semantic)取消；[D77](#d77-explicit-instance-root)删除 `KG_HOME`与默认 `~/.kgosd`，改为每次CLI显式 `--root`定位同一组config/auth/lock/db/cache状态。下文环境变量/default profile部分只保留历史依据。

- 决定：KG OS v1 使用环境变量 `KG_HOME` 选择完整 runtime profile；未设置时默认当前 OS 用户 home 下的 `~/.kgosd`。一个 effective `KG_HOME` 同时最多一个 active `kgosd`，并固定只承载 `$KG_HOME/kgos.db` 这一个 Knowledge Base；**不增加 `data/` 中间目录**。profile 根目录同时拥有 `config.toml`、`auth.json`、`kgosd.lock`、`kgos.db`、`cache.db`，以及 `extensions/`、`logs/`；其中 `cache.db` 的 derived cache 语义由 D56 负责。`KG_HOME` 不写入 `config.toml`，因为它负责定位整个 profile。v1 不建立 Knowledge Base name/registry/selector，不提供 `base list/use`、`--base` 或单-daemon多库切换。
- 授权依据：用户明确决定“`kgosd` 就打开一个库”，并要求默认 home 为 `~/.kgosd`、同时允许通过 `KG_HOME` 指定其它 profile。
- 生命周期：`$KG_HOME/kgos.db` 不存在时，daemon 按既有 Lithograph init + KG OS bootstrap 创建第一个 KG OS-valid State；存在时直接按当前 public capability/consistency contract 打开。切换 Knowledge Base 等价于启动另一个 `KG_HOME` profile，不在运行中 daemon 内切换 target。
- 被替换：D44 中“daemon home 固定 `~/.kgosd`”与“`data/` layout / 单库还是多库待设计”的部分。其它文档或旧决定中出现 `~/.kgosd/...` 时，若没有特指历史方案，现行语义均为 `$KG_HOME/...`，默认 profile 才实际落在 `~/.kgosd`。
- 取舍：同一进程不能同时服务多个 Knowledge Base，跨库聚合/切换需要多个独立 profile/process；换取 target identity、文件布局、lock、config、credential 与数据 ownership 全部天然一致，不引入额外 registry、selector、命名冲突和跨库 lifecycle。

<a id="d55-single-token-auth"></a>

### D55 `auth.json` + `KG_TOKEN` 提供持久单 Token 实例认证（2026-09-17）

> 后续调整：[D72](#d72-local-install-runtime-onboarding) 保留 single-token Bearer服务端认证并增加本地auth fallback；[D77](#d77-explicit-instance-root)继续保留每Instance唯一 `auth.json`与Bearer认证，但删除 `KG_TOKEN`和 `KG_HOME`，CLI只读取显式root自己的token并与同root endpoint组合。下文env/profile client onboarding只保留历史依据。

- 决定：每个 `KG_HOME` 有且只有一个 server credential，保存在 `$KG_HOME/auth.json` 的 `token` 字段。首次 daemon startup 缺文件时用 CSPRNG 生成至少 256 bit entropy 的 opaque token并原子写入；后续 restart 复用，不自动 rotate。已有 `auth.json` malformed/unreadable/empty 时 fail closed。v1 不提供 user/password、role/scope、refresh token、OAuth、多 token registry 或 rotation API。
- Client contract：所有 `kgosd` data/control HTTP request 使用 `Authorization: Bearer <token>`。CLI 只从 `KG_TOKEN` 环境变量取得 credential，不读 `auth.json`、不提供 `--token`；SDK 由调用方显式提供 token；Web 也必须取得相同 token 后访问 API，不存在 credential-free data/control 旁路。`kgosd` 自身 startup，以及当前 profile **没有 active daemon 时**首次/后续 `kg daemon start` 的本地 process spawn，不是 HTTP request，因此可以先创建 server credential；该 local start 以 child 成功取得 lock 并在完成 startup validation + HTTP bind 后发布 endpoint 作为 ready signal，不调用 credential-free health API。一旦 active daemon 存在，`daemon start/status/stop/restart` 的 control HTTP 与其它客户端调用一样必须认证。后续客户端由 operator 把该 secret 放入 `KG_TOKEN` 或其它 SDK/Web 输入。
- Failure / secret boundary：missing/malformed/wrong Bearer 都映射为统一 `AUTHENTICATION_FAILED`，HTTP 为 401，不通过错误差异泄露 token validity。`auth.json` 是 runtime secret，不进入 Knowledge Base/State/Commit Data/lock/log/error；POSIX 创建权限固定 `0600`，其它平台使用等价 current-user-private ACL。CLI 缺/空 `KG_TOKEN` 在 dispatch 前用同一 code 本地失败；token 值不得出现在参数、URL、stdout/stderr 或日志。
- Network boundary：认证不等于加密。默认 `127.0.0.1` 继续是 v1 推荐部署；显式 non-loopback bind 仍允许，但因为 v1 不内置 TLS，在不可信网络上传输 Bearer token 不安全，由 operator 承担。TLS、多用户授权与远程 identity 属于未来独立设计。
- 授权依据：用户先提出 `auth.json` 在启动时生成 token、后续操作都必须持有该 token，随后明确 CLI 同样使用 token 并通过环境变量传递，最终确认采用 `KG_TOKEN` + Bearer 方案。
- 被替换：D44 的 “v1 不定义 token/authentication/authorization” 与 `runtime.md` 原 “本地模式不做认证”。保持 D44 的 HTTP/same-origin 结构，不新增第二 transport 或账号系统。
- 取舍：本机调用增加一个 credential 配置步骤，首次初始化后 operator 需要把 `auth.json` 中的 secret 提供给客户端；换取 CLI/SDK/Web 与本机/LAN caller 共享一个一致的认证边界，并避免因为 CLI 与 daemon 同机而获得隐藏旁路。

### D56 `cache.db` 是默认开启、4 GiB 上限的 Embedding result cache（2026-09-17）

> 后续调整：本条独立 cache.db、LRU、文件收缩与 KG OS cache key 已由 [D57](#d57-managed-semantic) 替换；[D72](#d72-local-install-runtime-onboarding) 又删除公开 `cache.enabled` 与缺失字段默认行为，当前 cache 始终启用且 `path/max_size_mb` 必须显式配置。下文旧 cache surface 只保留历史依据。

- 决定：KG OS v1 在 `$KG_HOME/cache.db` 使用独立标准 SQLite 保存 **embedding result cache**。`[cache]` 只提供 `enabled` 与 `max_size_mb`：省略整段等价 `enabled = true`、`max_size_mb = 4096`，即默认开启、默认 4 GiB。cache path 不可配置；`[cache]` 不控制 D51 的 `extensions/` artifact cache。
- Identity：每个最终 provider input 独立缓存。key 由固定 cache/protocol format version、canonical embedding `base_url`、`model`、`dimensions`、KG OS input-framing version 与 exact provider input bytes 共同决定并 SHA-256；credential 不参与，`similarity` 因不改变 embedding 输出也不参与。缓存不持久化原始业务文本，Provider success 只有经过 finite/exact-dimension validation 才能写入；negative result 不缓存。
- Eviction：cache 启用时在 daemon startup 与新写入后检查容量；超过 `max_size_mb` 时按 least-recently-used 顺序清理最久未使用 entry，直到实际 SQLite 文件经 page reclamation 回到上限内，因此降低 max 后 restart 也会收缩旧 cache。hit 与新写入都会更新最近使用顺序。单个 entry 自身超过上限时正常返回 embedding 但不缓存。v1 不增加 TTL、第二种 eviction strategy、compression 或 path 配置。
- Correctness boundary：`cache.db` 是纯 derived runtime data，不属于 Knowledge Base、State、Commit Data、Search Index truth 或配置 migration。文件不存在就创建；entry 损坏、cache schema/version 不兼容或整个 cache 损坏都允许丢弃后重新生成；cache read/write/eviction failure 必须退化为 miss/bypass，而不是让本来可以通过 Provider 完成的业务操作失败。删除 `cache.db` 不得改变任何权威 State、Commit 或公共合同；需要的 embedding 只是在当前 runtime config 下重新请求 Provider。若同一外部 Provider 在相同 config/input 下自身改变输出，仍属于 D53 已接受的 provider/runtime stability 边界，不由 cache 承诺修正。
- Runtime：`enabled=false` 时完全绕过 cache，但不主动删除已有文件；修改 enable/max 后 restart 生效。embedding config 变化自然产生不同 cache namespace，不扫描/迁移旧 cache，也不触发 Knowledge Base migration。Object/Ontology Patch 即使后来因 stale base 未提交，已经成功产生的 input→embedding cache entry 仍可保留供 retry 使用。
- 授权依据：用户明确要求向量处理增加专用 `cache.db`，随后要求在 runtime config 中提供 cache 配置，最终确认默认开启、默认最大 4 GiB、超过后清理旧数据，并确认 `kgos.db` 与 `cache.db` 都直接位于 `KG_HOME` 根目录、不保留 `data/` 层级。
- 取舍：每次 cache hit 需要维护 LRU metadata，达到上限时需要 SQLite page reclamation；换取 SemanticText、Backfill、refresh、retry 与 Merge 等重复 embedding 输入可以避免重复远端 I/O、成本与延迟，同时不污染 Knowledge Base 历史。

<a id="d57-managed-semantic"></a>

### D57 托管语义检索交给 Lithograph（2026-09-19）

> 后续调整：[D59](#d59-cypher-passthrough) 取消 Graph 的语句 / Vector / identifier 限制与相应 guard 待办；[D60](#d60-automatic-embedding-cache) 以正常查询自动持久填充替换本条 query miss 仅进内存、rebuild 填充与预热入口待定的旧规则；[D61](#d61-single-field-semantic) 确认首版只支持单字段；[D66](#d66-lithograph-v030-sql-only) 再把 text -> Vector persistent cache ownership 从 Lithograph Core 下沉到具体 Embedding Provider；[D67](#d67-ontology-index-profile) 明确首版公共 Index 不暴露 `filterProperties/options`。联合检索可组合及托管接口的具体限制以 [Ontology 当前范围](ontology.md#语义索引的首版范围)为准，下列历史“待定”文字不再作为首版设计确认清单。其余职责与配置决定继续有效。

- 决定：KG OS 保留 `type: vector` 的简化本体声明，编译为 Lithograph Managed Semantic Index。向量生成、缓存和检索由 Lithograph / OpenAI-compatible Provider extension 承担；KG OS 不实现 Embeddings HTTP client、reserved 向量 Property、source framing 或写入/合并后的向量刷新。
- 配置与调用：`[embedding]` 作为新建 / 必须重建索引的默认值，完整 provider/config/dimensions/similarity 保存到 Lithograph versioned IndexDefinition；已有索引与历史查询使用自身配置。调用方使用 `db.index.semantic.queryNodes/queryRelationships`，参数是普通 String，移除 `SemanticText` / `$semantic` 转换，不增加 Search DSL。
- 凭证：用户最终选择只保留可选 `api_key_env`，省略表示无认证；不再接受内联 `api_key`。数据库只保存环境变量名称，secret 留在 kgosd 进程环境，不新增 secret registry 或转接机制。
- 写入与缓存：保存 source、创建索引、merge 不以远端 embedding 成功为提交条件；新增 / 改变索引仍做本地 Provider/config validation。取消独立 `cache.db`，保留 `[cache]` 默认开启与 4096 MiB，映射到 Lithograph 内部 cache 的 payload 预算。缓存算法与持久化边界跟随底层公开合同：FIFO、query miss 仅进 connection-local cache，source 持久填充使用独立 rebuild，不保证数据库文件即时缩小。
- 依据：用户确认职责转移，要求以配置、Ontology YAML、调用代码表达优化方案，并授权写入 / 整理设计；随后明确选择 `api_key_env` 简化凭证。底层依据是 Lithograph Phase 13 的 Managed Semantic / Provider / cache 公开合同，当前 KG OS 仍只有文档。
- 被替换：D48 的 KG OS 自行生成向量与 `SEARCH + SemanticText`；D49 的内部向量 Property / refresh 路径；D50 的 KG OS HTTP adapter 与内联凭证；D53 的 Embedding 查询始终使用当前 runtime 配置；D54/D56 的独立缓存文件和其具体实现。D49 的 caller-owned Vector 限制、D51 loader、D52 Full-text 与 D54/D55 单库认证边界继续有效。
- 取舍与未决：冷查询可能发生 Provider I/O；历史结果还依赖外部模型语义稳定。多字段语义索引、`filterProperties` 不能直接映射 Phase 13，留在 Ontology owner 待定；KG OS 预热入口留在 Runtime owner 待定。Native query guard、staged public-profile validation 与真实 ABI 集成需要工程验证，不因本决定宣称已经实现。
- 当前合同：[Runtime](runtime.md#embedding-配置与索引映射)、[Ontology](ontology.md#托管语义索引)、[Graph](graph.md#graph-公共调用合同)、[Object](object.md#object-公共调用合同)、[Evolution](evolution.md)、[集成验收](implementation.md#managed-semantic-integration-readiness)。

<a id="d58-optional-indexes"></a>

### D58 顶层 indexes 可选，保留复合与共享索引（2026-09-19）

> 后续调整：[D62](#d62-nonempty-definition-properties) 要求 Node / Relationship Definition 的 `properties` 非空；本条末尾对 properties 空集合的旧说明不再适用。[D67](#d67-ontology-index-profile) 将“跨 Definition 共享索引”收窄为当前底层可正确表达的 Full-text / Managed Semantic；Range / Text / Point 保持 Definition-local。`indexes` 可选与空集合规范化、多字段规则放在 Definition 顶层的决定继续有效。

- 决定：只作用于当前 Definition 单个字段的索引放在 Property 内；多字段索引与当前支持的跨 Definition 共享索引保留在 Definition 顶层。顶层 `indexes` 缺省与 `[]` 逻辑等价，canonical YAML / JSON 为空时省略，非空时完整输出。
- 依据：用户提出把索引统一放到字段层；核对已有多字段 Full-text、复合 Range 与共享索引后，用户确认“单字段放字段下、多字段/共享留顶层、空数组省略”的方案并要求写入设计。
- 取舍：减少普通单字段模型的空字段噪声，同时不删除已有多字段能力，也不把一个组合索引拆成多个不等价的索引。只规范化空集合不产生 Schema delta；删除非空声明仍按原共享资源 / Patch 语义执行。
- 当前合同：[Ontology 公共格式与索引组织](ontology.md#公共可编辑格式)、[Object representation](object.md#object-value-与-representation)。`properties/constraints` 的空集合输出规则不变。

<a id="d59-cypher-passthrough"></a>

### D59 Cypher 原样执行，KG OS 只区分读写连接（2026-09-19）

- 决定：Graph `query` 使用只读连接，`execute` 使用读写连接；Cypher 原样交给 Lithograph。KG OS 不解析、重写、按关键字判定语句，不实现 procedure 黑白名单。只读入口中的写操作由底层拒绝，不自动升级到写连接。
- 依据：用户明确决定“任何 Cypher 都不限制”，语句内部交给 Lithograph，随后授权修正设计文件并记录 vlog。
- 直接影响：取消 Graph 的 `LOAD CSV` / Schema / Version Procedure 限制、固定 Knowledge Graph View，以及 Graph Vector / `__kgos_` identifier 的输入、结果和提交前检查。参数与结果采用完整 Lithograph JSON；底层的语法、事务、约束和只读规则继续生效。请求上下文不能通过无条件附加不兼容 execution options变相限制 procedure；D66现用固定 State-pin / connection-checkout映射满足这一边界。
- 高层边界：Object / Ontology / Evolution 的聚合模型、Patch 和一致性校验继续有效，但不再约束原始 Graph Cypher。直接变更可能得到无法按高层模型解释的 Snapshot；高层接口据实报错，Graph 可继续执行，不自动修复 Binding。文件 / 网络能力继承宿主权限；此决定不开放 raw SQL 或动态配置 native extension。
- 备选：在 KG OS 按 statement / procedure / value 增加拦截，或要求底层增加专门的 KG OS 允许列表；均不采用。KG OS 只保留读写连接职责，不复制数据库解析与执行规则。
- 取舍：普通 Cypher、procedure 与 transaction subquery 按底层各自提交语义执行，不再承诺所有 Graph 写入都经过 KG OS profile 校验或恰好产生一个 Commit。只读连接、SQL streaming 与 Provider-owned cache 的真实 Go driver 集成尚需验收；Native 上下文要求已由 D66 取消。
- 当前合同：[Graph](graph.md#graph)、[执行连接](runtime.md#cypher-执行连接)、[高层内部边界](ontology.md#semantic-graph-的内部边界)、[错误](contracts.md#公共错误合同)、[集成验收](implementation.md#managed-semantic-integration-readiness)。

<a id="d60-automatic-embedding-cache"></a>

### D60 正常查询自动填充 embedding 缓存（2026-09-19）

> 后续调整：[D66](#d66-lithograph-v030-sql-only) 保留“正常查询透明命中 / 填充缓存、调用方无需预热”的产品目标，但把 persistent text -> Vector cache ownership 改为 Provider-owned；Lithograph Core 不再拥有 cache table / policy / procedure，KG OS 的 `[cache]` 默认值编译进 OpenAI-compatible Provider 的 versioned `providerConfig.cache`。

- 决定：source 与 query text 都先查缓存；miss 调 Embedding API，成功并通过结果校验后自动持久保存。调用方不需要预热；rebuild 是底层维护能力，不是普通查询前置步骤。
- 依据：用户明确缓存是为减少 API 调用成本而增加的内部逻辑，确认应由 Lithograph 优化，并要求生成独立任务提示词。本次文档同步同时清除与该决定冲突的旧“仅 rebuild 持久填充 / KG OS 预热入口待定”文字。
- 责任：沿用 Lithograph 的内部表、缓存身份、容量与 FIFO。KG OS 保留 `[cache]` 和 4 GiB 默认预算，不新增缓存数据库、后台预热任务或缓存实现。缓存不进入 State / Commit / Branch；Provider 等待不占 writer，持久发布由底层短事务完成。
- 备选：要求业务调用方显式预热或用 rebuild 获得跨连接复用；不采用，因为缓存应透明降低调用成本。启用与否、淘汰、Provider 失败和真实只读数据库下的行为继续区分，不把缓存当作业务数据真源。
- 当前缺口：已核对的 Lithograph 工作树会在物理只读连接上跳过 persistent publish。D59 的只读查询和本条自动持久缓存必须在底层接入中同时满足；具体机制尚未验证，本次不擅自改为可写查询连接、不宣称实现完成。
- 当前合同：[Runtime 缓存](runtime.md#embedding-result-cache)、[连接与缓存衔接](runtime.md#cypher-执行连接)、[工程验收](implementation.md#managed-semantic-integration-readiness)。

<a id="d61-single-field-semantic"></a>

### D61 首版语义索引只支持单字段（2026-09-19）

- 决定：首版 Semantic Index 只接受一个 `STRING` source Property；多字段文本拼接不在首版实现范围。多个 Definition 共享同名单字段的能力保留。
- 依据：用户已明确回复“先支持单字段吧”；本次按用户要求把已有决定补齐到设计文档，移除尚需确认是否保留拼接的旧表述。
- 备选：首版提供 `title + content` 等有序拼接，或由 KG OS 生成隐藏拼接字段；本次不采用。
- 取舍：首版不能把多个字段合成一次语义检索输入，换取与 Lithograph 单 source 接口直接对应；不影响多字段 Full-text、复合 Range、共享索引或已有 Cypher 联合检索，也不承诺后续拼接方案。
- 当前合同：[首版范围与联合检索](ontology.md#语义索引的首版范围)、[工程验收](implementation.md#ontology-专项验收)。

<a id="d62-nonempty-definition-properties"></a>

### D62 Ontology 不创建无字段类型（2026-09-19）

- 决定：Node / Relationship Definition 都至少声明一个 Property；创建或修改后仍存在的 Definition 不允许 `properties: []`，不自动添加占位字段。
- 依据：用户针对空模型创建问题明确决定“那我们就不可以创建无字段的类型”。这项决定替换此前先建立空 Person、以后再加字段的示例。
- 备选：保留无字段模型并要求 Lithograph 补充相应能力；不采用，不据此增加底层扩展任务。
- 取舍：调用方创建类型时就需要明确至少一个业务字段；字段仍可为 optional，不因此增加必填、唯一、业务 ID 或实例属性非空要求。至少一个字段属于 KG OS 高层 Definition profile，公共 Graph 继续按 D59 原样执行 Cypher。
- 当前合同：[Ontology 公共格式](ontology.md#公共可编辑格式)、[编辑示例](ontology.md#编辑示例)、[工程验收](implementation.md#ontology-专项验收)。

<a id="d63-typescript-integrated-web"></a>

### D63 KG OS 统一 TypeScript，kgosd 自带 Web（2026-09-19）

> 后续调整：[D65](#d65-go-runtime) 将 `kgosd`、Kernel、CLI 与 SQLite / Lithograph host 改为 Go；TypeScript 继续用于 SDK / Web。本文“Web 随同一 daemon 交付、同进程同端口、不独立部署”的运行边界继续有效。

- 决定：`kgosd`、Kernel、SQLite / Lithograph adapter、projection/compiler 与 consistency validation 使用 TypeScript，在 Node.js 上运行。CLI、SDK、Web 继续使用 TypeScript / npm；数据库计算与版本机制仍由 Lithograph 承担。
- Web 交付：Web 构建产物随 `kgosd` 同一交付物发布，由同一进程、同一 configured host/port 提供页面与 API/control；用户不单独部署或启动 Web 服务。模块划分不改变这项运行边界，客户端仍通过 HTTP 访问 Kernel。
- 数据库接入：采用 Lithograph SQL `tx_*` 包装保留现有显式事务控制，内部仍由底层开启 / 提交 / 回滚 SQLite；不改成图 Commit 自动绑定外层 SQLite 事务。该包装只解决事务入口，不能推定 Graph streaming、取消、外部 I/O 与 transaction subquery 已经全部转为 SQL。
- 依据：用户先确认把现有 C API tx_* 包装成 SQL，并在独立会话开发；随后明确同意 KG OS 使用 TypeScript，要求更新设计，并强调 kgosd 自带 Web、不拆开运行。当前 KG OS 尚无业务实现，修改的是待实现设计，不涉及已发布应用的语言迁移。
- 备选：保留 Rust daemon / Kernel 与 TypeScript client 的语言分工；把 Web 拆成独立服务。前者增加上层多语言维护，后者不符合已经确认的单 daemon 交付目标，均不采用。
- 取舍与工程边界：统一上层实现语言，便于共享类型和校验；仍需选择并验证 Node.js SQLite driver、所需 Native adapter、长查询 / 流式 / 取消调度和 Web 资源交付。SQL 封装在 Lithograph 的实现与交付、KG OS 的真实接入验收分别核对，不因本决定宣称完成。具体框架、SQLite 驱动与构建工具由后续工程实现依据这些合同选择。
- 当前合同：[Architecture](architecture.md#v1-运行时与技术分层)、[Runtime Web](runtime.md#web-hosting)、[Lithograph 调用入口](runtime.md#lithograph-调用入口)、[工程接入](implementation.md#go-运行时与数据库接入)。D42 的旧语言分工曾由本条替换，当前服务端/CLI语言与 SQL-only database integration 再由 D65/D66调整；Object / Graph / Evolution 的产品语义保持。

<a id="d64-phase0-development-environment"></a>

### D64 Phase 0 先建立完整开发环境（2026-09-19）

> 后续调整：[D65](#d65-go-runtime) 改变当前工程基线。原 TypeScript Phase 00 的完成证据作为历史真实记录保留，但不能再作为当前 Go 基线的完成证据；当前 [Phase 00](../development/phases/00-engineering-foundation.md) 重新承担 Go + TypeScript client 的工程基础验收。

- 决定：进入业务实现前，先完成工程初始化、统一开发启动、内置 Web 构建、调试、完整质量检查、测试、Git hooks、CI 和本地打包验证。该阶段现统一编号为 Phase 00，其范围、状态与验收由 [Phase 00 计划](../development/phases/00-engineering-foundation.md)维护。
- 依据：用户提出第一步搭建开发环境，要求检查 Noven 可参考的做法，随后明确“开发环境尽量全面点”，并要求形成 Phase 0 开发计划和维护设计文档。
- 工程方案：复用 pnpm workspace、严格 TypeScript、代码 / 依赖检查与打包后实际运行验证；补齐 KG OS 所需的 Web 热更新、浏览器测试和 CI。工具、目录及版本锁定方法是本次按已确认目标制定的工程方案，不表示用户逐项确认了 Noven 的具体版本、忽略项或发布方式。
- 运行边界：Web 是浏览器客户端；kgosd 提供其页面与资源，同时提供 API。开发和构建使用统一入口，保持同一 daemon 交付；共享 TypeScript 不等于服务端与浏览器共享一个执行环境。
- 备选：只建立最小空目录，先写业务再补测试 / CI / 交付验证；或复制 Noven 的全部业务结构。前者不满足本轮完整环境目标，后者会引入无关语言工具和运行规则，均不采用。
- 取舍：前期增加工具配置与验证工作，换取各模块后续在同一基线上开发；壳层、Native smoke、完整数据库适配和业务实现分别验收，不能相互代替。基础环境可独立推进，必要真实扩展或 CI 证据缺失时只报告相应未完成项。
- 当前状态：Phase 00 已完成安装、开发联调、质量检查、测试、真实扩展 smoke、构建、本地交付物与 forced Lefthook 验证；GitHub Actions workflow 已在 Ubuntu 24.04 对提交 `20d73cd` 实际运行并通过，因此阶段为 `done`。Phase 00 没有实现或修改 Object / Graph / Evolution 产品合同，也没有改变已确认的认证、读写连接、事务或缓存行为。
- 当前合同：[Phase 00 计划](../development/phases/00-engineering-foundation.md)、[开发指南](../guide/development.md)、[Web hosting](runtime.md#web-hosting)；D65 的 Go runtime 与 D63 保留下来的内置 Web 边界共同构成当前工程基线。

<a id="d65-go-runtime"></a>

### D65 KG OS 服务端与 CLI 改用 Go（2026-09-21）

> 后续调整：[D75](#d75-typescript-client) 保留 Go `kgosd` / Kernel / SQLite Host，但把正式 CLI 迁回 TypeScript 并建立 `@kgos/sdk` 作为客户端公共实现。下文“`kg` CLI 使用 Go”的部分只保留 Phase 00–07 历史依据。

- 决定：`kgosd`、Kernel、SQLite / Lithograph adapter、Object/Ontology projection/compiler、Evolution projection 与 consistency validation 使用 Go；`kg` CLI 同样使用 Go。TypeScript / npm 继续用于 SDK 与浏览器 Web；Web 构建产物仍随 `kgosd` 一起交付，由同一 daemon、同一 configured host/port 提供页面、静态资源与 API/control。
- 服务端基线：优先使用 Go 标准库，HTTP 使用 `net/http`，SQLite host 使用 `database/sql` + `github.com/mattn/go-sqlite3`。KG OS 使用 driver 自带的 bundled SQLite amalgamation，不使用 `libsqlite3` 系统库；构建必须启用 `sqlite_fts5`，且不得启用 `sqlite_omit_load_extension`。SQLite driver 必须支持同 connection ordered loadable extension、`context.Context` cancellation、真实 `sqlite3_interrupt()` 路径、只读 / 读写连接和 CGO native build；不再为 SQLite 自建 Node worker/child-process IPC、FFI shim 或第二套 private SQLite runtime。
- 客户端边界：SDK / Web 继续消费 HTTP 公共合同，不直接打开 SQLite。Go 服务端与 TypeScript client 不因为语言不同而复制第二套产品语义；公共 request/result/error 合同仍由当前 Design owner 定义，跨语言 wire mapping 通过集成测试保持一致，不为了共享源码引入代码生成或新的 schema registry。
- 交付：`kgosd` 与 `kg` 是 native Go executable；Web 继续 React/Vite/TypeScript 并在构建时进入 daemon 静态资源。具体 repository layout、Go/tool versions 与 lint/test/build commands由 Phase 00工程计划固定；Phase 00只冻结当前工程基线需要的 macOS arm64本地 + Ubuntu 24.04 x64远端 native证据，完整产品 release platform matrix等到实际发布阶段再冻结，不提前制造未承诺平台。
- 依据：用户在 Lithograph v0.3.0 已完成 SQL-only execution / true streaming 后重新比较 Node、Go、Rust，确认采用 Go，并要求整理新方案及维护设计与开发计划。Go 直接提供 daemon/HTTP/context cancellation 模型，避免 Node `node:sqlite` 同步执行为 long-query cancel 引入 DB worker process/IPC。
- 备选：继续 TypeScript/Node + DB child process；或使用 Rust + rusqlite/Tokio/Axum。前者为 SQLite cancellation 增加进程与 IPC 复杂度；后者数据库控制更强，但 KG OS 大量上层 orchestration / HTTP / compiler 代码的实现和维护成本更高。当前需求下 Go 是更小的整体方案。
- 取舍：引入 CGO 与 native C toolchain，跨平台发布需要在目标 OS/arch runner 上实际构建和加载 Lithograph；换取单 daemon、标准 context cancellation、简单 streaming/HTTP 和不依赖 Node native-handle workaround 的数据库宿主。
- 当前合同：[Architecture](architecture.md#v1-运行时与技术分层)、[Runtime](runtime.md)、[工程接入](implementation.md#go-运行时与数据库接入)、[Phase 00](../development/phases/00-engineering-foundation.md)。

<a id="d66-lithograph-v030-sql-only"></a>

### D66 KG OS 对齐 Lithograph v0.3.0 SQL-only execution 与 Provider-owned cache（2026-09-21）

> 后续调整：[D72](#d72-local-install-runtime-onboarding) 不改变 Provider-owned cache ownership，但把配置改为cache始终启用、`path/max_size_mb`必填；[D77](#d77-explicit-instance-root)把relative cache path基准从 `KG_HOME`替换为显式Instance Root。下文optional path / enabled与 `KG_HOME` path描述只保留D66当时的历史依据。

- 决定：KG OS 的 application-facing Lithograph integration 只使用 SQLite SQL surface：完整结果使用 `lithograph()`，真正流式结果使用 `lithograph_rows()`，校验使用 `lithograph_validate(query)`；多 execution 单 Commit 使用 `lithograph_tx_begin() -> lithograph()/lithograph_rows()* -> lithograph_tx_commit()/abort()`。不再绑定或探测 application-facing Native query ABI，不要求取得 `sqlite3*`，也不存在 `lithograph_tx_execute()`。
- Graph 映射：`graph query` 使用物理只读 connection，先通过 `lithograph.commit.get(StateRef)` 解析并 pin exact `commit/...`，再以该 commit 作为 `options.at` 执行原始 Cypher；`graph execute` 使用独占读写 connection，在 SQLite autocommit 状态先执行 `lithograph.branch.checkout(requestedBranch)`，随后不附加 `options.branch` 地执行原始 Cypher。这样 Branch / Tag / Merge 等拥有自身 target 的 procedure 不会被 KG OS 无条件 branch option 破坏，也不需要 procedure-name parser / allowlist。streaming 两者都消费 `lithograph_rows()`，非 streaming 使用 `lithograph()`。
- Streaming wire：HTTP成功 stream只映射 `columns -> row* -> summary`；如果 daemon在至少一个 event已发送后失败，使用 adapter-only terminal `error` event携带公共 error envelope，`summary` / `error`互斥。transport断开导致 terminal event不可达时 client按 incomplete transport处理。daemon逐 event encode/write/flush后才拉取下一条 SQLite row，避免无界 prefetch并让 request cancellation沿 backpressure路径传播。
- Cache ownership：Lithograph Core 不再拥有 text -> Vector persistent cache。KG OS 的 `[cache]` 是官方 OpenAI-compatible Provider 的默认 cache mapping：启用时编译为 `providerConfig.cache.enabled/path/max_bytes`，Provider 使用与 `kgos.db` 隔离的独立 SQLite database；Lithograph 仍拥有 graph/vector search 与 TEMP/HNSW derived materialization。Provider cache 不进入 KG OS State、Commit 或 Lithograph storage。
- Runtime cache path：`[cache].path` 可选；省略时 KG OS 解析为 `$KG_HOME/cache/openai-compatible.db`，相对路径统一相对 effective `KG_HOME` 解析，写入 IndexDefinition 前转成 absolute path。enabled 时 KG OS 在 startup 创建父目录但不预创建或直接读写 Provider cache database；cache 文件由 Provider 自己初始化和维护。修改 `[cache]` 只改变之后新建 / 因业务定义变化必须重建的 Semantic Index 默认 `providerConfig`，不迁移已有或历史 IndexDefinition。
- Baseline：当前 KG OS 集成目标升级为 Lithograph v0.3.0、storage format 3、`CY25-2026.08` 与 SQLite 3.45.0+；Phase 00 的 v0.1.1 和旧 Phase 01 的 v0.2.1 / format4 / Native ABI 记录只作为历史证据保留。
- 依据：Lithograph v0.3.0 已完成统一 SQL execution surface、删除 application Native query ABI、删除 Core embedding result cache并把 OpenAI-compatible persistent cache下沉到 Provider；用户要求 KG OS 按新的底层事实重新设计，而不是继续维护旧 FFI / native-handle 方案。
- 取舍：Provider cache path 与其它 providerConfig 一起进入 versioned IndexDefinition，因此 KG OS 必须使用稳定、明确的 profile-local absolute path并保留历史配置；换取读连接不再因为 embedding cache写入要求修改 Lithograph `main`，以及 KG OS/driver 不再承担 Native ABI / `sqlite3*` 暴露。
- 当前合同：[Runtime cache / extension / SQL mapping](runtime.md)、[Graph](graph.md#graph-公共调用合同)、[Implementation](implementation.md#go-运行时与数据库接入)、[Phase 01](../development/phases/01-runtime-lithograph-host.md)。

<a id="d67-ontology-index-profile"></a>

### D67 Ontology Index profile 只暴露当前可正确表达的声明（2026-09-22）

- 决定：KG OS v1 公共 Index Value 固定为 `name/type/targets?/properties?`，不暴露 `options` 或 `filterProperties`。Range 接受一个或多个有序 Property；Text / Point 恰好一个 Property，并且都是 Definition-local，不支持跨 Definition `targets`。Full-text 与 Managed Semantic 可以使用同 kind 的多 Definition `targets`；Full-text 可以多字段，Managed Semantic 继续按 D61 只允许单个 `STRING` source Property。
- 配置边界：Lithograph v0.3.0 的 Range / Text / Point IndexDefinition 没有 versioned configuration；Full-text 与 Managed Semantic 的实际 versioned config 继续由 KG OS compiler 从 runtime defaults产生，并在读取已有 State 时保留底层真实配置，但不暴露为 Ontology per-index字段。
- 依据：当前 Lithograph v0.3.0 Standard Index target 对 Range / Text / Point 只接受一个 Label / Relationship Type，且 configuration parser只为 Full-text / Vector family产生配置；Full-text与Managed Semantic公开接口能够表达多 target。KG OS 不应在公共 Ontology 中保留底层无法等价实现的“伪共享”或无实际合法值的配置字段。
- 备选：保留通用 `options/filterProperties` bag并在实现时按 Index family选择性忽略或报错；把一个跨 Definition Standard Index拆成多个真实 Index再伪装成一个 logical Index。本次均不采用。
- 取舍：v1 Index shape更小，但每个可声明字段都能稳定 round-trip到当前数据库合同；未来 Lithograph出现等价 Standard Index config或过滤范围内 top-k定义能力时，再显式扩展 Ontology，而不是提前冻结猜测中的字段。
- 当前合同：[Ontology Index 组织](ontology.md#propertyconstraint-与-index-的组织)、[语义索引首版范围](ontology.md#语义索引的首版范围)、[Phase 02](../development/phases/02-ontology.md)。

<a id="d68-reserved-ontology-schema"></a>

### D68 KG OS reserved Ontology Schema 使用最小 Graph Type profile（2026-09-22）

- 决定：bootstrap 只建立 Ontology owner冻结的三类 internal Node Graph Type与两类 internal Relationship Type。三类 Node都 implied `__kgos_internal` marker；Definition Binding要求 `kind/name`，Property Binding与Domain要求 `name`，title/description可选。`property_of` 精确约束 Property Binding → Definition Binding；`includes` 在数据库层约束 Domain → `__kgos_internal`，再由 KG OS consistency把 target收紧为 Domain或Definition Binding；这两类 Relationship 的 endpoint Label都只是 non-identifying constraint，不引入额外 endpoint identity语义。
- 约束分工：`__kgos_kind` 的 `node | relationship` 值域、Domain/Definition/Property名称唯一性、Binding双向一一覆盖与 `includes` target union由 KG OS validation承担。v1不为这些规则增加 standalone internal UNIQUE/KEY Constraint、Index、sentinel或第二份 Schema；Graph Type自动产生的Property type/NOT NULL与endpoint rule属于同一 reserved Schema。
- Closed profile：State-level consistency只闭合 reserved Schema 与 `__kgos_internal` marker subgraph。marker Node必须恰好属于 Domain / Definition Binding / Property Binding之一且只携带冻结的 internal fields；任一endpoint是internal Node的Relationship都必须是合法 `property_of/includes`、两端都internal且无Property；reserved Relationship同样不得跨到Knowledge。Property Binding恰好一个 owner edge，Domain→target membership不允许重复平行 edge。reserved Schema只允许 D68 Graph Type及其 Lithograph自动派生 dependent rules；这些数据库生成 Constraint/backing资源按公开 owner/origin/classification识别，不要求 `__kgos_` 名称，也不进入公共 Ontology。startup/Ontology read不全图扫描 marker subgraph之外的普通 Knowledge去寻找 reserved-looking Label/Type/Property；高层 Knowledge Object操作在本次 addressed Object/candidate上执行 reserved identifier边界。internal subgraph中的未知/错位 identifier、cross-boundary edge、额外 internal-target standalone Schema resource、额外payload或重复internal edge使目标 Snapshot consistency-invalid。
- 依据：Lithograph v0.3.0 的 Graph Type能表达 implied Label、可选/必填 Property与单组 Relationship endpoint Label，但一个 Relationship Type不能声明 target Label union。使用共同 `__kgos_internal` marker可在底层继续保证 internal-only endpoint，再由已有 KG OS invariant精确区分 Domain/Definition/Property Binding。
- 备选：为 Domain→Domain 与 Domain→Definition 创建两个不同 Relationship Type；给 Lithograph增加 union endpoint语法；增加 standalone Constraint/Index或bootstrap sentinel。本次均没有当前必要性，且会扩大 persistence format或修改底层数据库合同。
- 取舍：部分 Ontology invariant不由数据库 Schema单独证明，但所有 KG OS高层入口仍必须在同一 target State上执行 consistency validation；换取不修改 Lithograph、不过度增加 internal resources，并保持 semantic graph最小。
- 当前合同：[Semantic graph 内部边界](ontology.md#semantic-graph-的内部边界)、[Knowledge Base bootstrap](architecture.md#knowledge-base-bootstrap)、[Phase 02](../development/phases/02-ontology.md)。

<a id="d69-ontology-constraint-profile"></a>

### D69 Ontology Constraint profile 不复制 identifying Graph Type 的 dependent 规则（2026-09-22）

- 决定：KG OS v1 的公共 standalone `constraints` 只接受 `unique | key`；Property 存在性与类型继续只由 `required` / `type` 表达。公共输入中的 `not_null | type` Constraint 返回 `UNSUPPORTED_OPERATION`，不保存只用于名称的 shadow metadata。匿名 `unique/key` 继续按 Ontology canonical payload 生成稳定 `kgos_c_<sha256>` 名称。
- Index coexistence：Lithograph `UNIQUE/KEY` Constraint 拥有 backing Range Index，因此公共 Ontology 不允许另一个独立 Range Index 使用同 Definition 与同一有序 properties；planner 在 transaction 前返回 `OBJECT_CONFLICT`。Constraint / Index 同名同样在 transaction 前冲突。
- 依据：Lithograph v0.3.0 会拒绝 identifying Graph Type Label / Relationship Type 上的独立 property existence/type Constraint；Graph Type 产生的 dependent type/required Constraint 名称由数据库生成，不能稳定承载调用方自定义名称。Lithograph 同时拒绝与 UNIQUE/KEY backing Range 等价的独立 Range Index。
- 备选：在 KG OS internal semantic graph 额外保存 named `not_null/type` 名称；把显式 Range name 映射为 Constraint backing Index 的显示别名；修改 Lithograph Schema 合同。本次均不采用：前两项会建立第二份 Schema/name 真源并破坏真实资源 round-trip，后一项超出当前 KG OS Phase 02 和 Lithograph 已冻结 v0.3.0 public contract。
- 取舍：v1 的 Constraint shape 更窄，但每个可编辑声明都能由目标 State 的 Lithograph Schema 单独恢复，不依赖 KG OS shadow Schema。存在性、类型、唯一性、联合 key 与 Range 能力本身仍保留，只禁止同一底层规则的不可持久命名重复表达。
- 当前合同：[Ontology Property / Constraint / Index 组织](ontology.md#propertyconstraint-与-index-的组织)、[Ontology compiler / decoder](implementation.md#ontology-compiler--decoder)、[Phase 02](../development/phases/02-ontology.md)。

<a id="d70-bootstrap-orphan-history"></a>

### D70 Bootstrap fresh baseline 以 public ref-reachable history 为边界（2026-09-22）

- 决定：自动 bootstrap 要求 `main` 仍指向 Root、没有其它 Branch / Tag，且 Root graph / Schema 为空；不额外要求证明数据库物理上不存在已经失去全部 ref 的 orphan Commit。
- 依据：Lithograph v0.3.0 public SQL 只提供从 Descriptor 起点遍历可达 DAG 的 `lithograph.log`，没有只读的全库 orphan Commit inventory；`lithograph.gc()` 会不可逆删除 orphan history，不能拿来做启动探测。KG OS 又明确禁止读取 Lithograph internal tables。
- 语义：orphan Commit 不会被 bootstrap 移动到 `main`、创建 Binding 或宣称为 KG OS-valid State；调用方若显式持有其 immutable Commit descriptor，Graph passthrough 仍可按 Lithograph 合同寻址它。禁止自动 adoption 的核心边界继续是“不根据既有 graph / Schema 猜测并补建 KG OS Ontology”。
- 备选：读取 Lithograph internal tables、启动时执行 GC、复制整个数据库后在副本执行 GC、要求 Lithograph v0.3.0 之外新增 inventory procedure。前两项违反 ownership / 安全边界，复制数据库代价与当前需求不成比例，新增底层合同会打破 Phase 02 已冻结的 v0.3.0 integration baseline，因此均不采用。
- 当前合同：[Knowledge Base bootstrap](architecture.md#knowledge-base-bootstrap)、[Phase 02](../development/phases/02-ontology.md)。

<a id="d71-lithograph-generated-constraint-identity"></a>

### D71 Graph Type generated Constraint 使用 v0.3.0 exact identity 映射（2026-09-22）

- 决定：KG OS decoder 对 Lithograph v0.3.0 identifying Graph Type 自动产生的 `UNIQUE/KEY` Constraint，只在真实 Constraint name 等于该 artifact 冻结的 automatic-name 算法结果时识别为 Graph-Type-origin resource；不能只看 `graph_constraint_*` 前缀。
- 原因：`SHOW CONSTRAINTS.classification` 对 Graph-Type-origin 与 standalone `UNIQUE/KEY` 都是 `undesignated`；`SHOW CURRENT GRAPH TYPE AS GRAPH` 的 identifying element `constraints` 又同时列出两类资源，因此二者都不能单独恢复声明来源。v0.3.0 automatic name 是当前 public artifact 中可稳定重现的剩余 discriminator。
- 映射：KG OS 复现 v0.3.0 对 target、ordered properties 与 `Unique/Key` kind 的 canonical input，并使用 BLAKE3 得到 exact generated name；这是 Lithograph adapter mapping，不是新的 KG OS 公共命名规则。显式 Constraint 仅在**恰好等于自身逻辑规则对应的 exact generated name**时返回 `RESERVED_IDENTIFIER`；其它 `graph_constraint_*` 名称仍是合法调用方名称。
- 读取：Graph-Type-origin 单 Property `UNIQUE` 折回 `Property.unique: true`，不重复暴露为 public `constraints`。KG OS v1 自身不生成 Graph-Type-origin KEY / composite UNIQUE；若外部 State 含无法无损映射到当前 editable source profile 的这类资源，则该 State consistency-invalid。
- 取舍：增加一个很小的 BLAKE3 Go dependency，以换取对 frozen v0.3.0 artifact 的可验证 source round-trip；不读取 Lithograph internal table、不复制 parser/storage，也不把整个 generated-name prefix 升级为 KG OS reserved namespace。
- 当前合同：[Semantic graph 内部边界](ontology.md#semantic-graph-的内部边界)、[Ontology compiler / decoder](implementation.md#ontology-compiler--decoder)、[Phase 02](../development/phases/02-ontology.md)。

<a id="d72-local-install-runtime-onboarding"></a>

### D72 本地安装由 doctor / install 驱动，业务 CLI 自动管理 Runtime（2026-09-23）

> 后续调整：[D76](#d76-npm-distribution) 与 [D77](#d77-explicit-instance-root) 保留“CLI 自动确保 Runtime”和 single-token Bearer 原则，但删除软件安装 / `KG_HOME` / `KG_TOKEN` / fixed endpoint 模型；正式入口改为 npm/npx、`install` 改为 Instance `init`、实例由显式 `--root` 唯一定位。下文旧 onboarding 只保留 Phase 03 历史依据。

- 决定：普通用户的本地入口收敛为 `kg doctor`、`kg install` 与业务命令。v1 不把 `kg daemon start/status/stop/restart` 暴露为普通 CLI surface，也不建立独立 daemon-control HTTP namespace；`kgosd` 继续作为 foreground daemon 与内部 Runtime executable 存在，开发环境或外部 OS service manager 仍可直接管理它。任何需要本地 Runtime 的业务命令先检查当前 `KG_HOME` 的 active lock；`running` 直接使用，`stopped` 时由 CLI 后台拉起 `kgosd` 并等待 endpoint publication，`starting` 时等待 ready，`unavailable` 按明确 lifecycle/transport error 失败。并发 caller 仍由现有 single-instance OS lock 保证最多启动一个 daemon。
- `doctor`：只观察当前安装与运行条件，不创建或修改 `config.toml`、不下载 artifact、不创建 `auth.json/kgos.db`、不 bootstrap Knowledge Base、不启动 daemon。它检查 effective `KG_HOME`、完整配置、安装 artifact / extension source、所需环境变量、active Runtime 状态和可确定的当前 readiness；`stopped` 是非阻塞状态，因为业务 CLI 会自动拉起。诊断的人类文案支持中英文；机器字段、配置 key 与 error code 保持稳定英文 identifier。
- `install`：只负责建立当前 `KG_HOME` 的 Runtime profile 与完整 startup configuration，不启动 daemon，也不创建 `kgos.db` 或执行 Knowledge Base bootstrap。所有用户可配置项必须解析成显式值；没有“skip / disable / configure later”的功能模式。命令行已提供的字段直接采用且不再询问；缺失字段在 TTY 中逐项询问，非 TTY 中返回稳定的 missing-key 结果。全部参数已给全时零交互直接 validate + install。推荐值只用于交互提示；用户按 Enter 表示明确采用该值，最终 `config.toml` 仍写出完整字段。KG OS 安装包自带并由 installer 确定的 `kgosd`、Lithograph 与官方 Provider artifact 位置属于 installer-derived 值，不要求用户输入底层 library path / entrypoint。
- 完整配置：`server.host/port`、`cache.path/max_size_mb`、`fulltext.analyzer`、`embedding.base_url/model/dimensions/similarity/api_key_env` 都必须在生成后的 `config.toml` 中显式出现；`cache` 始终启用，不再公开 `cache.enabled`。空 `embedding.api_key_env` 只表示调用方明确选择了无需认证的 OpenAI-compatible endpoint，不表示跳过 Embedding。通用 `sqlite.extensions` 合同继续存在；installer 至少写入当前 KG OS distribution 所需的 Lithograph 与 OpenAI-compatible Provider entries，额外第三方 extension 仍遵守 D51 的显式 source / entrypoint / conditional library / sha256 合同。
- 初始化配置：`[fulltext]` 与 `[embedding]` 属于 Knowledge Base 初始化配置。交互安装在进入这组字段前只提示一次“以下配置初始化后禁止修改。”；英文对应 “The following settings must not be changed after initialization.”，不追加责任、迁移或兼容性说明。KG OS 不为这条约定增加 fingerprint、历史配置快照、修改检测、阻止、warning、doctor 比较或自动 migration；用户手工修改文件后，Runtime 仍只按正常 startup config 解析当前值。
- 认证：本机 `kg` 仍通过 HTTP Bearer 调用 daemon，不获得数据库旁路。credential resolution 改为：非空 `KG_TOKEN` 优先；否则读取当前 `$KG_HOME/auth.json`。显式 `KG_TOKEN` 错误时不得回退本地 token。第一次业务命令自动拉起 fresh daemon 后，CLI 等待 ready，再按同一规则取得 credential 并发送原始业务 request。SDK / Web 的 credential 合同不因此获得本地文件旁路。
- 国际化：v1 人类可见 CLI 文案支持 English / 中文，默认 English。locale 解析优先 `LC_ALL`、`LC_MESSAGES`、`LANG`；首个非空值识别为中文 locale 时使用中文，其它或无法识别时使用英文。命令名、flag、JSON field、error code、配置 key 和其它机器合同不翻译。业务命令继续保持非交互；只有 `kg install` 在缺失配置且 stdin/stdout 可交互时进入安装向导。
- 依据：用户从首次使用角度要求环境问题可由 `doctor` 一次诊断，安装与完整配置统一由 `install` 完成，参数齐全时适配 AI 零交互调用、参数缺失时按用户语言逐项引导；同时明确 daemon 不应成为普通用户管理对象，业务命令应自行确保 Runtime 可用，并要求初始化配置只在安装时简短提示禁止修改、不建立后续检测机制。
- 替换：本决定替换 D55 的“CLI 只从 `KG_TOKEN` 取得 credential”部分，替换此前公开 `kg daemon ...` 与业务命令不得隐式启动 daemon 的 lifecycle surface，并替换 D53 / D52 中把 Full-text / Embedding runtime defaults 作为正常可变配置使用的产品约定。D51 的通用 extension loader、D54 的单 `KG_HOME` / 单 `kgos.db`、D55 的单 Token Bearer 服务端认证、D66 的 Provider-owned cache 与 SQL-only integration继续有效。
- 取舍：用户侧首次流程从“配置文件 + daemon + token 搬运”收敛为“doctor → install → 业务命令”，同时不引入 profile registry、credential manager、配置历史或 daemon supervisor 产品面。代价是 `kg` 增加本地 Runtime ensure/spawn、安装向导与 i18n 责任；这些都只服务当前单机 Runtime 使用问题。
- 当前合同：[CLI](cli.md)、[Runtime](runtime.md)、[Architecture](architecture.md#v1-运行时与技术分层)、[工程映射](implementation.md)、[Phase 03](../development/phases/03-installation-runtime-onboarding.md)。

<a id="d73-object-read-patch-surface"></a>

### D73 Object surface 收敛为 batch read + batch patch（2026-09-23）

- 决定：KG OS v1 通用 Object public surface 只保留 `read` 与 `patch`，删除尚未发布的 `object list` / `object search`。Ontology 的发现与渐进理解继续由 `kg ontology` 负责；Knowledge 的发现、条件查询、全文、语义检索与遍历统一由 Graph Cypher负责。已知准确 Object Ref 后才进入 Object read / patch。
- Batch read：一次 request 接受 1..100 个五类公共 Object Ref，重复 Ref拒绝；daemon/kernel只解析一次 StateRef并固定一个 immutable State，结果按请求顺序返回。任一 Ref非法、不存在、不可解释或整体超过响应资源限制时整批失败，不返回 partial success。CLI支持 positional Ref 文本、`--refs-file` 与 implicit stdin 三种互斥输入；文件/stdin每个非空行一个 Ref。默认输出统一为 `{state, results[]}`，单 Ref也不改变 shape。
- Editable read：`object read --body` 继续使用唯一 canonical YAML editable representation。单 Ref输出纯 canonical YAML；多 Ref输出标准 YAML 1.2 multi-document stream，State/Ref只作为 CLI framing comment。JSON body在单 Ref时输出一个 Object Value，多 Ref时输出按请求顺序的 Object Value array。所有 canonical YAML都使用共享 renderer，不允许 CLI另建一套 serialization或逐 Ref重新读取 Branch模拟 batch。
- Batch patch：一个 `object patch` 的 Git Extended Diff 可以包含多个 Object entry，覆盖 Ontology与Knowledge。CLI继续支持 `--patch` inline text、`--patch-file` 与 implicit stdin 三种互斥来源。整个 Patch共享一个 immutable `baseState` 与目标 Branch，统一校验后进入一个 Lithograph explicit transaction；任一 entry失败整体回滚，no-op、strict base、alias、transition与单 Commit规则继续由D10/Object合同拥有。
- 依据：大规模 Knowledge 不能靠分页枚举成为 AI discovery机制；已知 `n:/r:` Ref 时 exact search 又等价于直接 read。保留 list/search只会复制 Graph的查询职责并扩大长期 API 面。相反，batch read / patch直接服务 AI 在一组明确对象上建立一致上下文和原子修改，是当前真实使用需求。
- 备选：保留 Object list作为管理枚举；保留 exact-Ref search；为 Knowledge新增 create/update/delete命令或第二套 CRUD JSON API。本次均不采用。
- 取舍：Object surface更小，调用方必须通过 Ontology/Graph获得未知对象的 Ref；换取 discovery/query/mutation职责清晰、无需维护无界枚举与重复搜索语义，并让单个 Object batch操作共享明确的 State / transaction边界。
- 当前合同：[Object](object.md#object-公共调用合同)、[CLI Object](cli.md#object-cli)、[工程映射](implementation.md)、[Phase 04](../development/phases/04-object.md)。

<a id="d74-evolution-state-create-writer-boundary"></a>

### D74 Evolution state.create 使用单 Version Procedure 的短 SQLite writer boundary（2026-09-24）

- 决定：`state.create` 仍然只调用 Lithograph v0.3.0 `commit.create([data])` 建立一个 empty-delta Commit，但 KG OS Host 在调用该**单个** Version Procedure 前用同一 write connection 开启短 `BEGIN IMMEDIATE`，在 writer ownership 内重新读取目标 Branch head并与此前已经完成 KG OS consistency validation 的 immutable parent Commit比较；不一致返回 `BRANCH_HEAD_MOVED`，一致才执行 `commit.create`，校验返回 Commit 的唯一 parent 后提交外层 SQLite transaction。任一失败整体 rollback。
- 依据：v0.3.0 `commit.create` 自身没有 `expectedHead` 参数，而 `state.create` 必须保证真正成为新 Commit parent 的 head 已经过 KG OS-valid 校验；同时可选 State Data 只能通过 `commit.create(data)` 与新 Commit原子建立。Lithograph SQL explicit transaction虽然支持 `expectedHead`，但 active explicit transaction禁止 Version Procedure / Commit Data mutation，因此不能同时满足这两个约束。
- 边界：这个 writer boundary不合并多个 Lithograph Commit、不承载 Object/Graph mutation、不替代 Lithograph explicit transaction、不保存跨请求状态，也不使用 `branch.checkout`。其它 Evolution Version Procedure继续在自己的 autocommit lifecycle执行。caller-owned transaction在这里仅提供“已验证 parent 与唯一 `commit.create` publication 之间”的短 writer/CAS 边界。
- 备选：校验后直接 autocommit `commit.create`（存在 check-then-use 漂移）；用 SQL explicit transaction制造 empty-delta Commit后再 `commit.data.set`（Data与新 State不原子）；修改 Lithograph新增 `commit.create(expectedHead)`（超出KG OS当前任务且改变独立数据库公共合同）。本次均不采用。
- 取舍：KG OS Host承担一个极窄的 SQLite transaction编排特例；换取不修改 Lithograph v0.3.0 API即可同时保持 D31 parent consistency、empty-delta State与初始 State Data原子性。
- 当前合同：[Evolution](evolution.md)、[工程映射](implementation.md)、[Phase 06](../development/phases/06-evolution-core.md)。

<a id="d75-typescript-client"></a>

### D75 Client 统一 TypeScript，Go 保留 Runtime / Kernel（2026-09-24）

- 决定：`kgosd`、Kernel、SQLite / Lithograph Host、compiler / projection / consistency 继续使用 Go；正式 Client 层统一使用 TypeScript。新增 publishable `@kgos/sdk` 作为唯一 TypeScript HTTP Client，`@kgos/cli` 基于 SDK 实现 CLI，浏览器 Web 与第三方 TypeScript application 也复用 SDK。Phase 00–07 已完成的 Go `kg` 只作为迁移行为基准，Phase 08 parity 完成后删除，不长期维护双 CLI。
- SDK 边界：SDK 只接受显式 `endpoint + token`，映射 Ontology / Object / Graph / Evolution 既有 HTTP logical contract；不读取 Instance 文件、不管理 daemon、不解析 npm native package。Node-only `fs/child_process` 等本机职责只属于 CLI。
- CLI 边界：CLI 拥有 `--root`、doctor/init、stdin/file、presentation/i18n/exit code、native Runtime package resolution、daemon ensure 与本地 credential/endpoint discovery；业务 request/response/streaming transport 通过 SDK，不复制第二套 TypeScript HTTP client。
- 依据：Go 选型解决的核心问题是 daemon + SQLite/Lithograph Host 的 streaming/cancellation/native lifecycle，而不是 CLI 本身。当前 Phase 00–07 已稳定 HTTP surface，SDK/Web 尚未真正实现；在 npm/npx 成为客户端入口后，让 SDK / CLI / Web 共用 TypeScript Client 可消除 Go CLI client + TS SDK/Web 的重复 transport 实现，同时保留 Go Runtime 的既有优势。
- 备选：继续 Go CLI，只增加薄 TS npx launcher。该方案迁移成本更低，但仍要求长期维护 Go CLI HTTP client 与 TypeScript SDK 两套客户端实现；当前已确认 SDK 要成为公共 Client，因此不采用。
- 取舍：需要把已验收 Go CLI 行为完整迁移并重新做 parity / streaming / error / integration 验收；换取 Client 语言边界统一、SDK 可直接服务 CLI/Web/第三方应用，并减少长期重复实现。
- 当前合同：[Architecture](architecture.md#v1-运行时与技术分层)、[Client](client.md)、[CLI](cli.md)、[Phase 08](../development/phases/08-typescript-client-npm-runtime.md)。

<a id="d76-npm-distribution"></a>

### D76 npm / npx 是正式 Client 分发入口，kgosd 作为平台 native package 交付（2026-09-24）

> 后续调整：[D80](#d80-official-jieba) 在四个平台 Runtime package 中新增 KG OS official Jieba artifact；Phase 11 将当前源码候选扩至 Windows x64/arm64。下文的四平台发布单元及“只携带 kgosd、Lithograph、OpenAI-compatible Provider”描述保留为 v0.1.0 / Phase 08 历史基线，当前 package topology 以 [Client](client.md#npm-package-topology) 与 [Runtime](runtime.md#native-runtime-package) 为准。

- 决定：用户不再先下载 native distribution、配置 PATH 或安装 `kg` binary；AI / CI 正式入口固定为 `npx --yes @kgos/cli@<version> ...`，其中 `--yes` 属于 npm 首次 package acquisition 的非交互确认，人类交互可省略。发布单元包括 `@kgos/sdk`、`@kgos/cli` 与 macOS arm64/x64、Linux glibc arm64/x64 四个 `@kgos/runtime-<os>-<arch>` native package。
- Native package：平台 package 只携带同版本 `kgosd`、Lithograph、OpenAI-compatible Provider 与 manifest，不再携带 native `kg`。CLI 用 exact-version `optionalDependencies` + npm `os/cpu` metadata选择当前平台；Linux package还必须用 `libc` metadata与真实构建目标一致，v1只承诺glibc而不把musl/Alpine自动算作“Linux已支持”。所有package都是预构建artifact，不通过preinstall/install/postinstall下载或选择binary；CLI继续验证 target/version/hash；不支持或optional package缺失的平台fail closed，不即时源码编译或下载任意远端binary。
- Runtime path：npm / `node_modules` / cache path 只是本次软件分发位置，不进入 Instance `config.toml`、State 或 State Data。daemon 从自身 package取得 official extension并在 startup 固定到 Instance content-addressed extension cache；caller extra extension仍走通用 resolver。
- 依据：AI-first 调用更适合明确版本的 npx 入口，npm 已负责 package acquisition / version selection；把 native Runtime封装为平台 package可以保留 Go / CGO / Lithograph，同时避免用户手工选择 release archive与维护 PATH。
- 备选：GitHub Release tarball 作为主要安装入口；npm只提供下载器；把 `kgosd` 复制到每个 Instance Root。前两者增加用户安装步骤，后者把软件与 Instance data耦合并重复 native artifacts，均不采用。
- 取舍：正式发布需要维护 npm package metadata、四平台 native matrix 与 registry release；还必须在发布时确认有权使用 `@kgos` npm scope。当前设计不把 registry scope ownership 当作已经取得的事实。换取统一 `npx` 使用方式、版本可显式 pin，以及软件分发状态与 Instance data分离。
- 当前合同：[Client npm package topology](client.md#npm-package-topology)、[Runtime native package](runtime.md#native-runtime-package)、[Phase 08](../development/phases/08-typescript-client-npm-runtime.md)。

<a id="d77-explicit-instance-root"></a>

### D77 Instance 只由显式 --root 定位，每个 root 独立 daemon / endpoint / token（2026-09-24）

> 后续调整：[D81](#d81-workspace-root) 保留“一个明确 root 只对应一个 Instance、不同 Instance 隔离”的目标，但把 root 从 Instance 目录改为 Workspace Root，Instance 固定放入 `<root>/.kgos`，并允许 `KGOS_ROOT` 作为 CLI 显式 fallback；[D82](#d82-init-readiness)替换本条“init 只写配置、首次业务命令再 bootstrap”的 onboarding 语义。

- 决定：删除 `KG_HOME`、默认 `~/.kgosd` 与本机 `KG_TOKEN` override。所有 Instance 命令必须显式传 `--root <instance-root>`；`--help` / `--version` 等不访问实例的 discovery 命令例外。root 是 KG OS Instance Root 本身，不是项目目录或软件安装目录。
- Instance identity：one root = one `config.toml` = one `auth.json` = one `kgos.db` = at most one active `kgosd`。不同 root 可以同时运行不同 daemon process，数据、token、lock、endpoint 与 cache 全部隔离。
- daemon：`kgosd` 要求显式 `--root`；CLI-managed Runtime 只绑定 `127.0.0.1:0`，由 OS 分配当前端口，Instance config不再保存 server host/port。daemon持有 root 下 `kgosd.lock` 的 OS exclusive lock，并在 ready 后发布当前 `pid/endpoint/version`；lock不保存 secret。
- 认证：`auth.json` 是该 root 唯一 server credential 真源；本机 CLI只能把同一 root 的 lock endpoint与 auth token组合后创建SDK client。即使 stale lock / port reuse 指向另一 KG OS daemon，随机 per-root token 也必须使请求 `AUTHENTICATION_FAILED`，不得 fallback其它 token/root。
- onboarding：软件无需 install；原 `kg install` 语义改为 `init`，只创建当前 root 的完整 Instance config / 目录，不启动daemon、不创建auth/db、不bootstrap。第一次业务命令才 auto-start daemon、secure-create auth、创建/打开db、bootstrap并继续原始request。
- 依据：显式 root让每次AI调用都自带完整Instance context，避免环境变量残留和“当前库”隐藏状态；动态 loopback endpoint允许多个Instance并发运行；token与endpoint同root读取提供连接错实例时的fail-closed边界。
- 备选：保留 `KGOS_HOME` 默认实例；把 `kgosd` binary复制到root；固定每库port。前者继续引入隐藏上下文，第二项混合软件/数据 lifecycle，第三项造成多Instance端口冲突，均不采用。
- 取舍：每条本地命令更显式，用户/Agent需要提供root；不同Runtime版本同时面对同一active daemon时必须做版本检查并fail closed，v1不静默kill/upgrade正在运行的daemon。换取Instance identity、credential与runtime discovery完全确定。
- 当前合同：[Runtime Instance Root](runtime.md#instance-root)、[CLI global root](cli.md#global-root)、[Client](client.md)、[Phase 08](../development/phases/08-typescript-client-npm-runtime.md)。

<a id="d78-operation-scoped-branch"></a>

### D78 Graph Branch context 只属于单次 operation，pooled write connection 必须清理或丢弃（2026-09-26）

- 决定：KG OS 公共 Graph / Evolution 不存在 connection-local current Branch。`graph execute --branch X` 可以通过 Lithograph checkout建立本次调用的默认 Branch，但该 checkout不能随 `database/sql` connection回到pool后影响任何后续请求。读写 connection归还pool前必须证明处于 autocommit、无 active Lithograph explicit transaction、checkout `main` 的 reusable baseline；成功、错误、取消、stream terminal error与early-close均适用。无法证明时直接 discard物理connection。
- 并发：多个请求可以同时在不同write connection上使用不同Branch；任一后续branch/tag/state/merge或Graph操作的结果不得依赖pool随机分配到哪条历史connection。清理失败不能以“下一次请求会重新checkout”作为正确性兜底。
- 依据：真实 public CLI验收复现了在 `feature` 上执行Graph后，已merge的 `feature` 因某条pooled connection仍将其视为active Branch而无法删除；切到 `main` 后才恢复。write pool存在多connection时同一问题会进一步变成并发非确定性。
- 备选：只在下一次Graph execute开始时重新checkout；每次Graph execute后best-effort checkout main但清理失败仍回池。前者不能保护Version/ref operation，后者把未知connection继续复用，均不能满足公共无隐藏current Branch语义。
- 取舍：每次write operation增加一次有界cleanup，清理失败可能丢弃并重建connection；换取跨请求和并发确定性。
- 当前合同：[Runtime Cypher执行连接](runtime.md#cypher-执行连接)、[Graph公共调用合同](graph.md#graph-公共调用合同)。

<a id="d79-stale-daemon-recovery"></a>

### D79 stale daemon locator 由 daemon-held OS lock 仲裁并自动恢复（2026-09-26）

- 决定：`kgosd.lock` 文件内容和PID都只是locator hint，不是daemon ownership真源；OS exclusive file lock继续是唯一single-instance仲裁。业务命令Runtime ensure遇到unreachable locator时允许spawn当前Runtime contender：contender取得lock即确认旧owner不存在并覆盖stale locator正常启动；取不到lock表示仍有live owner，caller有界等待后仍无ready endpoint则返回Runtime unavailable，不force-kill、不启动第二个daemon。
- 并发：多个CLI同时发现stale locator时只能一个contender成为lock winner，其余caller等待winner locator；不先删lock文件，不依赖PID existence判断，避免PID reuse。
- 边界：`doctor`保持side-effect-free，可以把unreachable locator报告为 `unavailable`，但不执行recovery；reachable但版本不兼容继续fail closed；reachable错误endpoint指向另一Instance时依靠同root Bearer认证失败，不把auth failure当stale fallback。
- 依据：真实v0.1.0使用验收中，SIGTERM后的daemon进程已退出，但旧locator仍使CLI观察到unavailable而非可auto-start状态。现有daemon startup本身已经持有权威OS lock，因此不需要增加第二套CLI-side lock协议。
- 备选：根据PID不存在直接删除locator；CLI自己读取/获取lock；遇到unavailable直接kill旧PID。它们分别受PID reuse、重复lock owner和误杀风险影响，不采用。
- 取舍：unreachable但仍持锁的真实live owner会保持fail closed，自动恢复只发生在新contender实际取得权威lock时。
- 当前合同：[Runtime daemon lifecycle](runtime.md#daemon-lifecycle)、[Runtime lock](runtime.md#kgosdlock)。

<a id="d80-official-jieba"></a>

### D80 KG OS Runtime 官方携带 Jieba，new Instance 默认 analyzer=jieba（2026-09-26）

- 决定：KG OS四个platform native Runtime package在Lithograph与OpenAI-compatible Provider之外，再携带一个official FTS5 Jieba tokenizer artifact；Lithograph仍只拥有通用FTS5 tokenizer contract，不因此内置Jieba。每个SQLite connection先加载caller additional extensions、再**最后注册 official Jieba**，因为SQLite FTS5同名tokenizer后注册会覆盖前注册；这样caller不能通过普通extension顺序无意间改变KG OS-owned `jieba` identity。用户不需要为默认中文全文能力配置 `[[sqlite.extensions]]`。
- Init默认：新Instance省略 `--fulltext-analyzer` 时，CLI直接解析为 `jieba`、不prompt，并在完整 `config.toml` 中显式写 `[fulltext].analyzer = "jieba"`。高级调用方仍可显式覆盖其它合法FTS5 specification，例如 `unicode61`。
- Reproducibility：产品先冻结final name / default / reproducibility contract。Phase 10可以先构建pin住源码与词典输入的测试candidate，以取得四平台build/load/query证据；只有 [Jieba tokenizer research](../research/jieba-tokenizer.md) 的四平台、license与artifact identity选择门全部通过后，才能将该实现接受为正式可分发的official Jieba。首次official实现冻结后，tokenizer code与运行所需词典/数据必须进入Runtime artifact/manifest identity，四个支持平台使用同一逻辑语义，不依赖宿主预装资源或运行时下载。同一v1 `jieba` identity不得在普通升级中静默替换成会改变tokenization的算法/词典；发生这种变化需要新的analyzer identity或显式迁移设计。
- Existing Instance：不迁移已有 `config.toml` 或历史IndexDefinition；v0.1.0已经显式配置 `unicode61` 的Instance继续使用自身配置/历史定义。
- 依据：真实用户验收中 `unicode61` 的英文Full-text工作正常，但中文短语“知识图”无法按预期命中；KG OS实际面向中英文AI知识场景，默认依赖caller手工安装Jieba又破坏开箱即用目标。
- 备选：继续默认 `unicode61`，只文档推荐Jieba；默认Jieba但仍要求用户手工第三方extension；把Jieba写入Lithograph。前两项不能提供默认中文开箱体验，后一项污染通用数据库边界，均不采用。
- 取舍：KG OS需要承担official Jieba实现选择、许可证、四平台构建/manifest/release与语义可复现性；exact implementation 属于Phase 10的工程选择，必须先取得真实证据再进入Runtime artifact，但不因为候选尚未选定把已完整定义的Phase退回未设计。不能只凭第三方README把候选当成已可分发artifact。换取新Instance无需额外tokenizer配置即可获得中文全文分词。
- 当前合同：[Runtime native package / Full-text](runtime.md#native-runtime-package)、[CLI Init](cli.md#init)、[Client npm package topology](client.md#npm-package-topology)。

<a id="d81-workspace-root"></a>

### D81 --root / KGOS_ROOT 定位 Workspace，Instance 固定在 .kgos（2026-09-28）

- 决定：CLI Instance 命令先按 `--root <workspace-root>` > 非空 `KGOS_ROOT` > error 解析唯一 Workspace Root；不使用默认 home、cwd、父目录搜索或 `.kgos` 自动发现。daemon 仍要求显式 `--root <workspace-root>`，环境变量只属于 CLI adapter。每个 Workspace 的唯一 Instance Directory 固定为 `<root>/.kgos`。
- Instance identity：one Workspace Root = one `.kgos` = one `config.toml` = one `auth.json` = one `kgos.db` = at most one active `kgosd`。用户项目文件留在 Workspace 顶层，KG OS 内部状态不再散落其中；relative Instance paths（如 `cache/openai-compatible.db`）以 `.kgos` 为基准。
- 兼容边界：不自动迁移或双读 v0.1.x root-is-Instance 布局。若新 CLI 在 Workspace 顶层检测到可识别的 legacy `config.toml/auth.json/kgos.db` 组合，而当前 `.kgos/config.toml` 尚不存在，`doctor/init` 明确诊断并停止；即使用户已手工创建空 `.kgos/` 目录，也不能因此绕过 legacy 识别并静默形成嵌套新 Instance。
- 依据：真实 Windows 首次使用把 `--root C:\...\kgos-demo` 直接变成配置、数据库、cache、extension、log 混合目录，Workspace 与 KG OS 内部状态职责不清；同时重复 `--root` 对日常 shell/CI 不友好。固定 `.kgos` 保持 one-root/one-instance 确定性，`KGOS_ROOT` 提供明确环境级选择而不引入 cwd 猜测。
- 备选：继续 root-is-Instance；自动从 cwd/父目录寻找 `.kgos`；默认 `~/.kgos`。第一项污染 Workspace 语义，后两项重新引入隐藏 Instance context，均不采用。
- 取舍：这是对已发布 v0.1.1 本地布局的 breaking change，需要新版本真实 fresh-user 验收；换取 Workspace 语义清晰、内部状态隔离以及 AI/CI/shell 可控的 root 选择。
- 当前合同：[Runtime Workspace Root](runtime.md#instance-root)、[CLI global root](cli.md#global-root)、[Client](client.md)。

<a id="d82-init-readiness"></a>

### D82 init 成功即完整 ready，official/additional extensions 在 init 内落地（2026-09-28）

- 决定：`init` 从“只写 config”的命令改为完整 Instance Setup。成功必须已经完成完整配置、native Runtime 验证、official 与 caller additional extension materialization、credential 建立、`kgos.db` 创建/打开、Lithograph init、KG OS bootstrap、daemon ready 与 authenticated readiness 验证；成功后 daemon 保持运行。业务命令只负责已初始化 Instance 的 Runtime ensure，不替代首次 init。
- Runtime ownership：official Lithograph / OpenAI-compatible Provider / Jieba 仍由 native Runtime package 拥有，不写入 `config.toml`。CLI 在配置发布后启动同一个 `kgosd` startup path，由 daemon 唯一 resolver 把 official/additional artifacts 固定到 `.kgos/extensions/<sha256>`，不在 TypeScript 复制 native resolver。
- Recovery：`config.toml` 存在不等于 ready。CLI 在完整 authenticated readiness 成功后才在 `.kgos` 原子发布 versioned `initialized.json` completion receipt；它只是 first-run 完成判据，不是 config fingerprint、State 或业务语义。合法 config + receipt 缺失/incomplete runtime state 时再次 `init` 继续缺失步骤；receipt 有效且实际 Runtime readiness 仍成立时幂等成功；非法 config 或完成态 artifact 不一致时 fail closed；已有 config 时不接受新的配置 flags，避免把 resume 变成隐式 config mutation。初始化失败只保留可安全复用的 durable 结果，重跑按真实状态恢复。
- Additional extensions：interactive wizard 先询问是否进入高级配置，再逐个收集 `source/entrypoint/optional library/conditional sha256`；非交互使用 `--extensions-file` 或 `--no-additional-extensions` 明确解析该集合。official artifacts 不得通过 additional surface 重复声明或替换。
- 依据：真实首次体验中 init 结束后只有 `config.toml` 与空目录，用户无法从“initialized”判断 Knowledge Base、credential、plugins 或 daemon 是否真的可用；同时配置 parser 支持 `sqlite.extensions` 但 init surface 无法生成，首次 setup 不完整。
- 备选：保留 lazy first-business-command bootstrap；CLI 自己复制一套 extension resolver；init 只 materialize plugins 但不建库。它们分别继续让“initialized”语义含糊、复制 native 安全逻辑或保留半初始化状态，均不采用。
- 取舍：init 耗时和失败面增加，但把所有 first-run 副作用集中到一个可恢复入口；成功结果变成可测试的 ready 承诺，后续业务命令心智模型更简单。
- 当前合同：[CLI Init](cli.md#init)、[Runtime lifecycle](runtime.md#daemon-lifecycle)、[Architecture bootstrap](architecture.md#knowledge-base-bootstrap)。

<a id="d83-cli-progressive-disclosure"></a>

### D83 CLI 信息设计采用高信息密度、职责分层与渐进披露（2026-09-28）

- 决定：`--help`、`init` wizard 与 `doctor` 人类输出不以“越短”或“越全”为目标，而以**有效、高信息密度、职责明确、渐进披露**为共同质量约束。每条信息必须帮助当前层级的命令发现、必要决策、正确调用或状态判断；删除后不影响这些目标的背景/重复内容不应进入主路径。
- Help 层级：root help 拥有产品入口、一级命令、全局 root 解析与少量入口示例；namespace help 拥有能力职责和直接子命令；leaf help 拥有当前命令完整 usage、必要 arguments/options/输入约束和少量主路径示例。stdin/file、pagination、StateRef、streaming 等说明只在当前命令确实需要时出现，不机械复制固定模板或设计文档。
- Init 层级：自动可确定的 Workspace→`.kgos` 路径、Runtime target、official extensions 等只展示状态不询问；常用配置先展示/收集，additional extensions 等高级分支只有用户选择或显式输入时展开；初始化后不可变配置只提示一次；真正执行前最多一次 Review 确认。完全参数化/非交互路径保持 machine-first 和零多余 prompt。
- 依据：真实用户运行 `ontology --help` 时现有输出只有 usage/一句话/子命令，无法高效完成下一步；反向把全部设计信息塞入 help 或让 wizard 逐字段确认内部事实同样会降低可用性。
- 取舍：CLI presentation 需要按命令职责维护结构化 metadata 与 targeted tests，而不是一份极简字符串表；换取自发现性与人/AI 都可消费的稳定高信号入口。
- 当前合同：[CLI](cli.md)、[Phase 12](../development/phases/12-first-run-cli-productization.md)。

<a id="d84-late-bound-embedding-credential"></a>

### D84 Embedding credential 延迟到 Provider operation-time，init wizard 对可恢复输入原地重试（2026-09-29）

- Credential 决定：`embedding.api_key_env` 的非空值只表示 OpenAI-compatible Provider 将来读取 credential 的环境变量**名称**。KG OS 的 config parser / `init`、CLI 业务命令入口与 `kgosd` startup 都只校验该名称的静态合法性，不要求当前进程环境已经存在同名变量，也不把缺失变量作为 Instance readiness blocker。真正执行调用 Provider 的 Semantic operation 时，由 Provider 按 index 中保存的 `api_key_env` 在 operation-time 解析环境变量并形成 effective request identity；即使 Provider cache 命中而最终不发 HTTP，也不把 credential 解析提前到 init/startup；缺失/空值只使该次需要 credential 的 operation 以 Lithograph `INVALID_ARGUMENT` 失败。
- Doctor 决定：`doctor` 可以 side-effect-free 地报告**本次 CLI invocation** 中 configured credential env 是否 available。env存在时 environment check 为 `ok/non-blocking`，配置了 env name 但当前缺失/为空时为 `info/non-blocking`，`api_key_env=""` 时为 `ok/non-blocking` 并说明 no-auth；该结果不代表已经运行中的 `kgosd` 拥有相同进程环境，不得单独令已完成 init 的 Instance 变为 not ready，也不得读取后回显 secret value。
- Wizard 决定：交互推荐值统一显示为 `[value]`，Enter 表示采用；additional-extension 分支明确称为额外第三方/自定义 SQLite extension，不把 Runtime-owned official Lithograph / Provider / Jieba 暗示为需要用户安装。进入分支后 prompt 给出 source/entrypoint 等必要格式提示。TTY 中 scalar 的显式非法值、extension 必填字段空值/非法值和 yes/no 等可以通过重新输入修复的错误在当前字段原地提示并重试；普通 scalar 的空 Enter 继续表示采用 `[default]`；文件 I/O、Runtime/materialization、daemon/bootstrap 等执行失败以及 non-interactive 输入继续 fail-fast。
- 依据：v0.2.0 真实 first-run 中，“添加附加 SQLite 扩展”被自然理解为是否安装 KG OS 自带插件，选择 `y` 后空 `Source/Entrypoint` 又直接终止整个 init；同时 `OPENAI_API_KEY` 作为默认 env name 被 CLI 与 daemon 当成全局 startup prerequisite，使完全不使用 Semantic Provider 的 Ontology/Object/Evolution 等能力也被无关 secret 阻塞。Lithograph 当前 OpenAI-compatible Provider 已冻结为静态 `validate` 不解析 `api_key_env`，仅在实际 Semantic Provider operation 形成 effective request identity 时读取该变量，因此 KG OS 无需维护更早的一套重复 credential preflight。
- 备选：继续要求 init/startup 前设置 secret；只删除 TypeScript init 检查但保留 CLI global/Go startup gate；给 Embedding 增加 enable/disable、credential store 或 `.env` loader。这些方案分别继续制造无关阻塞、留下语义不一致或为当前不存在的需求增加配置/secret 管理层，均不采用。
- 取舍：daemon ready 不再证明未来每一次 Semantic Provider operation 的外部 credential 都可用，`doctor` 也只能报告当前进程环境的即时状态；换取 Instance lifecycle 与按需外部服务依赖解耦，普通图/知识能力不再被未使用的 Embedding secret 阻塞，并与底层 Provider 的既有 operation-time credential contract 对齐。
- 当前合同：[CLI Doctor](cli.md#doctor) / [Init](cli.md#init)、[Runtime Embedding](runtime.md#embedding-配置与索引映射)、[公共错误合同](contracts.md#公共错误合同)、[Phase 13](../development/phases/13-init-wizard-credential-boundary.md)。

<a id="d85-mcp-programmable-ai-client"></a>

### D85 KG OS 使用独立 MCP + 受控 JavaScript SDK + 用户私人 Plugin（2026-10-11）

- 决定：KG OS 以独立 TypeScript MCP Server 经 `@kgos/sdk` 访问绑定的本地 Instance；核心可编程入口为只读 `kgos_read` 与读写 `kgos_run`，由隔离 JavaScript 组合 SDK 能力，少量高价值原生只读工具用于直接发现知识库上下文。首版 Tool 确认为 `kgos_preview`、`state_ancestry`、`kgos_read`、`kgos_run`；不单独提供重复 SDK / Preview 的 `ontology_read`、`state_get`、`evolution_overview`、`branch_list`。MCP 不镜像 SDK 的全部方法成为独立 Tools，不修改 Kernel / Lithograph。
- Plugin：每个用户自己部署 KG OS 与 MCP，ChatGPT 侧注册自己的连接并生成带官方 Skill 的私人 Plugin；不统一托管用户数据、不提交公共目录。运行服务端与 Plugin 模板同属 KG OS 仓库，但属于不同部署单元。Skill 教 AI 使用工具，不进入 Kernel。
- 安全：本地 `kgosd` 保持 loopback + single-token；对外 MCP HTTPS / Tunnel 与调用者认证独立处理，QuickJS WASM Sandbox 与同进程 SDK 受控方法桥接防止脚本直接访问凭证 / 主机对象；**不新增独立 SDK Gateway 服务**。`node:vm` 不是安全沙箱，数据库只读 Cypher 也不等于完全没有其它副作用。
- 依据：用户希望 AI 在有限 Tool 数量下通过 JavaScript 灵活组合全部公共知识操作，并能在 ChatGPT Web / Desktop 使用各自独立部署的 KG OS。
- 备选：为每个 SDK 方法提供 MCP Tool；把 MCP Server 放进 KG OS Kernel / Plugin ZIP；集中部署公共 KG OS 服务；让用户 JavaScript 直接执行未受限 Node.js。前者增加 Tool 选择成本，其余方案违反独立部署、责任边界或安全要求。
- 取舍：MCP Tool 面保持紧凑，但必须证明跨平台执行隔离、受控 SDK 方法桥接安全、远程授权与私人 Plugin 的实际可用性，才能宣称完成。
- 当前合同：[MCP 架构与工具面](mcp.md)、[Client SDK](client.md)、[Runtime 本地服务](runtime.md#http-bind-与-active-endpoint)。

<a id="d86-preview-and-commit-message"></a>

### D86 Preview 是完整 Ontology 虚拟 Markdown，Commit Message 提供动态版本简介（2026-10-11）

- 决定：`kgos_preview` 始终动态生成**全部 Branch** 的只读 Markdown 文档，不提供分支过滤参数；分支与 Head Commit 索引给出准确绝对 `Offset` / `Lines`，每个 Branch 的 pinned Commit 后附完整 Ontology Mermaid、Domain、Definition、Property、Constraint、Index 内容。`offset / limit` 只控制返回行窗口（`limit` 默认 300、允许 100..500），不删减 Ontology；`viewRevision` 使用 MCP 进程内缓存固定跨页文档，不建立真实文件或第二套持久化版本。
- Message：Branch 不新增 Description/CRUD；官方 AI 写入规范在现有 Commit `message` 内使用 Markdown `## 简介`（提交后的完整知识世界简介）与 `## 改动`（本次变化）。预览只为**分支索引**从规范 Message 提取简介首行，正文以 `markdown` fenced code block **完整展示原始 Message，不拆分**；多个 Branch 共用 Commit 与 fast-forward 不创建 Commit 时遵守既有版本语义。该规范不改变 Kernel 对可选 Message 原文的接受规则，历史不规范 Message 原样保留。
- 格式：Preview 以普通 Markdown 索引导航、`mermaid` 模型关系图及复用公共 Object canonical YAML 的 `yaml` 代码块呈现完整 Domain / Definition；外层不套代码围栏。代码围栏须适应数据中的反引号，绝对行号在最终渲染后计算，不删减原始说明、索引或约束。
- 依据：用户需要首次连接就能了解不同 Branch 的知识模型；截断定义会丢失关键知识，全文一次进入模型上下文又过大；明确行窗口可由 AI 自主导航。动态简介随 Commit 自然演进，避免单独维护可变 Branch 描述。
- 备选：固定只显示前 20 个 Ontology / 前 10 个 Branch、返回巨大 JSON、额外新增 Branch Description 字段、把 Markdown 变成持久可编辑文件或自动 AI 总结历史。它们分别损失完整性、增加上下文/模型负担或增加不必要的第二套数据语义。
- 取舍：完整视图可能较大，必须正确处理大规模分页、绝对行号、并发 Branch 变更、缓存失效与超限失败；Message 不遵守约定时只能明确无规范简介，不能伪造。
- 当前合同：[MCP Preview / Message 设计](mcp.md)、[Ontology](ontology.md)、[Evolution](evolution.md)。

<a id="d87-ancestry-markdown-history"></a>

### D87 Ancestry 按 Commit 分页展示完整 Markdown 历史（2026-10-11）

- 决定：新增独立 `state_ancestry` 只读 MCP Tool，直接使用 `evolution.ancestry({root, limit?, cursor?})`；MCP 默认 `limit=20`，保留底层 1..1000 范围和固定 Root / Cursor 语义。返回 resolved `root`、本页 `count`、可选 `cursor` 及 `markdown`，不添加全量历史计数、持久索引或单独 Commit 模型。
- 呈现：Markdown 使用本页 `mermaid` DAG、准确 Commit / Parent / Author / UTC microseconds 导航表和逐条详情；每个 Commit 的原始 Message 完整放进 `markdown` fenced code block，**不提炼、不拆 `简介` / `改动`**，历史非规范 Message 同样保留。跨页父结点标注未展开，不能画成历史终点。
- 依据：AI 需要不用手写 JavaScript 就能直接检查版本演进，而 `kgos_preview` 只列当前 Branch Heads；代码块能区分原始 Message 与 MCP 导航标题，避免误读和 Markdown 结构污染。
- 取舍：大型 Commit Message 可能需要缩小每页 `limit`，资源不足返回明确错误而不是静默截断；历史真实业务变化仍由 Evolution History / Diff 负责，Ancestry 不额外解析 Ontology 或 Knowledge。
- 当前合同：[MCP Ancestry 设计](mcp.md#state_ancestrycommit-dag-markdown-历史)、[Evolution Ancestry](evolution.md#evolution-公共调用合同)。

<a id="d88-javascript-sandbox-sdk-execution"></a>

### D88 统一 JavaScript Sandbox 与完整 SDK 读写能力（2026-10-12）

- 决定：`kgos_read` / `kgos_run` 只有一个 `code: string` 输入和同一 `{result: JsonValue}` 成功返回合同，`return` 是唯一正式结果出口。脚本直接使用 `ontology`、`object`、`graph`、`evolution` 四个顶层命名空间，不使用 `kgos.` / `sdk.` 前缀、初始化 Client 或配置连接；可调用的 SDK 方法及参数 / 返回值保持原样。`kgos_read` 只提供既有只读方法，`kgos_run` 提供完整公共 SDK；SDK 新方法须先分类，不能未经审查自动进入只读权限。
- 实现选型：一个 **QuickJS WebAssembly + Node.js Worker** Sandbox 执行器服务两种权限，脚本上下文每次调用独立。SDK Client / Token 留在 MCP 宿主侧，经校验的内部方法桥接访问 SDK；不提供宿主进程、文件、网络、导入或任意 HTTP 路径，也不增加独立 SDK Gateway 服务。异步 Promise、并发、流式迭代、取消、CPU / 内存 / 时限 / 调用量 / 结果大小限制以及三平台隔离安全均须真实验证后才能声明实现完成。
- 写入语义：`kgos_run` 不添加整个脚本的事务、`dryRun`、自动重试 / 补偿 / 回滚或逐 SDK 方法确认；每次操作保留自身的 Object Patch CAS、Graph Cypher 和 Evolution / Merge 合同。多个 SDK 写入可**部分成功**，脚本未捕获异常返回 MCP 错误也不能推断先前写入已回滚；取消、超时、断线后写入可能已生效，需要通过已有读取方法核实，不能盲目重放。
- 错误与能力边界：结果必须 JSON-compatible，非法返回值明确报错；执行 / SDK / 资源 / 取消错误通过 MCP `isError: true` 与安全的公开错误信息区分。脚本沙箱只约束 JavaScript 的直接宿主访问，不增加 Cypher 语句检查、重写、网络或文件访问限制，也不宣传这些能力。`kgos_run` 在 Tool 层标识可能写入或删除；`kgos_read` 的数据库只读方法不等同于对底层全部副作用的保证。
- 依据：AI 需要最少 Tool 和最简 API 完成完整读写 SDK 的异步组合，同时避免跨调用状态、第二套知识 API、单独部署服务或隐藏的事务承诺。
- 备选：Node VM / vm2、额外独立 Gateway / Deno Runtime、为每个方法创建 MCP Tool、在脚本层自动包事务或回滚。它们分别无法独立承担隔离保证、增加部署和维护成本，或改变已确认的 SDK / 数据库语义。
- 当前合同：[MCP JavaScript SDK 执行](mcp.md#javascript-sdk-执行)、[Client SDK](client.md)、[Graph](graph.md)、[Evolution](evolution.md)。

<a id="d89-mcp-delivery-and-deployment"></a>

### D89 MCP npm / Docker 等价部署与可配置运行合同（2026-10-12）

> 历史决定：**交付形态与平台范围已由 [D91](#d91-mcp-docker-only-delivery) 取代**；单 Instance、运行参数、认证与网络责任等未被 D91 修改的合同继续有效，当前行为以 [MCP owner](mcp.md#部署交付与运行合同) 为准。

- 交付：KG OS 官方提供 npm `@kgos/mcp` 和独立可运行的 Docker / OCI 镜像两种形态；两者都包含 MCP 与所需 CLI、SDK、native `kgosd` Runtime 和官方扩展。MCP 与 `kgosd` 可以是两个内部进程，但用户只部署一个 MCP 单元；Docker 不需要宿主机 `kgosd`、host networking 或共享 daemon lock。初始化复用现有 `kg init`，Docker 内可初始化并使用持久卷保留 Workspace；不在 MCP 建立第二套数据库初始化合同。
- 运行：统一 `kgos-mcp serve` / `doctor` 与 `--help` / `--version`；显式 `--root` 或 `KGOS_ROOT` 选定唯一 Instance。MCP 支持可配置 host、动态或固定端口、HTTP path、外部 Token 的环境变量名或 Secret 文件、可选服务端 TLS、运行时限、HTTP 并发与请求预算、Sandbox 资源、Preview 缓存预算和日志级别 / 格式。CLI > 对应环境变量 > 内部默认值；凭证不接受明文 CLI 参数。MCP 与 `kgosd` 保持两个独立的认证边界，内部 daemon 继续动态 loopback，无需为其暴露第二个公网端口。
- 网络：用户自行决定 Tunnel、反向代理、直接 HTTPS 地址或其他目标客户端支持的接入方式；KG OS 不选定或内置网络提供商。Docker 和 npm 使用同一 `/mcp` 协议及四个 Tool。`serve` 成功仅证明实际本地绑定；`doctor` 只读检查本地就绪，不代替目标客户端实际完成 HTTPS / 安全通道、认证、工具发现和调用。公网访问的安全传输与认证必须真实生效。
- 依据：部署应具备完整的配置能力且两种交付方式平等，不能要求用户自行解决 Docker → 宿主机 `kgosd` 的网络连接，也不能由产品代替用户选择公网接入通道。
- 取舍：保持已确认的 MCP / Kernel / SQLite 职责分离，代价是同一部署单元需妥善管理内部两个进程、镜像 Runtime、动态端口、Secret、持久化与优雅关闭；这些属于真实交付验收，而不是新 Gateway、数据库接口或特定 Tunnel 依赖。
- 当前合同：[MCP 部署交付与运行](mcp.md#部署交付与运行合同)、[Runtime 单 Instance](runtime.md#workspace-root-与-instance-directory)、[Phase 15](../development/phases/15-mcp.md)。

<a id="d90-mcp-single-admin-oauth"></a>

### D90 MCP 提供单管理员 ChatGPT OAuth，保留原静态 Bearer（2026-10-12）

> **历史认证决定**：独立 MCP 管理员 Token、服务器内置 Token 输入 HTML 及对应启用规则已由 [D95](#d95-unified-mcp-web-authorization) 取代。以下保留 Phase 15/16 已实现旧方案的选择与证据；新目标以 [MCP 认证 owner](mcp.md#统一-instance-认证与-web-内的-mcp-连接授权phase-17-目标) 为准。

- 决定：KG OS MCP 默认保留独立静态 Bearer Token；用户显式配置已有公网 HTTPS origin 后，**同一进程**启用支持 ChatGPT 的 OAuth 2.1 Authorization Code + PKCE S256。浏览器管理员授权页验证现有 MCP Token，随后签发短效的不透明 Access/Refresh Token；ChatGPT 只持有 OAuth Token，不接触原管理员 Token。两种外部认证都不得暴露 `kgosd` 内部凭证。
- 客户端：只支持官方 ChatGPT Client ID Metadata Documents（CIMD），从可信 HTTPS 地址验证真实客户端 identity 和 redirect URI，令 `resource`、issuer、scope、client、code 与 Token 绑定；不实现匿名、开放 DCR、用户名密码账户体系、外部 OAuth Provider 配置或第二个认证进程。Token/Code/授权票据为有界、短期、进程内状态；MCP 重启需要重新授权。OAuth 复用 MCP 部署参数合同；网络可达、TLS/Tunnel/Proxy 仍由用户自行完成。
- 依据：ChatGPT 的自定义 MCP 连接要求兼容 OAuth 客户端认证，不能把 MCP 本机的静态 Bearer 等价成 ChatGPT 一定可接收的自定义 API Key。用户希望只有一个简单管理员 Token、无需用户体系，并且普通标准 MCP Client 的现有认证方式不回归。
- 取舍：同进程实现必要的 OAuth metadata、授权、PKCE、短期 Token 与轮换等标准机制，降低外部 IdP 与多用户管理复杂度；但发布前仍须验证真实 ChatGPT Web/Desktop、HTTPS 外部入口及安全生命周期，模拟 OAuth Client 测试不等于外部验收。
- 当前合同：[MCP 单管理员 OAuth](mcp.md#单管理员-chatgpt-oauth-认证)、[Phase 15](../development/phases/15-mcp.md)。

<a id="d91-mcp-docker-only-delivery"></a>

### D91 MCP 只交付 Linux amd64 Docker 镜像（2026-10-12）

> D91 的官方交付平台与 GHCR 版本规则保留；其中「Phase 15 必须通过最终 Docker CI 才能完成」的阶段门槛已由 [D92](#d92-mcp-dev-acceptance-and-release-ci) 调整。Docker 镜像的正式构建、运行验收和发布属于后续获授权的 Release。

- 决定：**取代 D89 的 npm/Docker 双交付与 Linux 双架构镜像范围**。Phase 15 官方 MCP Server 仅交付完整的 **Linux amd64 Docker / OCI 镜像**，不发布 `@kgos/mcp` npm 包，也不支持 Linux arm64 Docker。继续提供官方 Skill、ChatGPT 私人 Plugin 与四个 MCP Tool；不改变现有 `@kgos/cli`、`@kgos/sdk` 和六平台 native Runtime npm 产品及其独立发布/CI。
- 工程边界：`packages/mcp/` 仍是内部 private 源码模块；镜像构建可用临时本地 npm tarball、现有 CLI/SDK 和已发布 Runtime 依赖安装到容器，但这些中间物不对外发布。对用户只提供容器初始化、`serve`/`doctor`、持久卷、Secret 与受保护 MCP HTTP 入口，内部 `kgosd` 仍为 loopback。原 D89 的完整配置、认证、OAuth 与用户自选 HTTPS/通道规则继续生效。
- 验收：Phase 15 保留完整本地质量门禁、Linux amd64 **真实 Docker** 的 clean build / initialize / four tools / 31 SDK 方法 / 安全 / 重启持久化 / 运行期验收、真实 ChatGPT Plugin 连接，以及**最终 revision 上的 Ubuntu Validate 与 Linux amd64 Docker CI**；取消 MCP npm 六平台测试、仓库外公开 MCP npm 发布验证、Linux arm64 Docker 验收。六平台已有 CLI / Runtime CI 继续按照其自身产品要求运行，不作为 MCP Docker 的额外兼容承诺。
- 依据与取舍：聚焦当前已验证的容器部署方式，减少两个 MCP 分发产品和额外镜像架构的发布/测试成本；代价是不向无 Docker 或非 amd64 环境提供官方 MCP Server 运行产物。内部 npm 构建是实现细节，不反向恢复对外 npm 产品合同。
- 当前合同：[MCP Docker-only 交付](mcp.md#部署交付与运行合同)、[Phase 15](../development/phases/15-mcp.md)。

**D91 发布方式补充（2026-10-12）**：MCP 镜像使用 `ghcr.io/<owner 小写>/kgos-mcp:v<版本>`，复用仓库 `v*` Release Tag，不创建第二套 MCP 版本号；现有八个 npm 包只属于 CLI / SDK / Runtime，依旧按原合同发布。GHCR 发布在这些包的同版本发布与六平台 registry smoke 后进行，以保障镜像内的官方 Linux x64 扩展已经存在。CI 在相同 Release Commit 上构建并验收**将被推送的同一镜像**，再以 `GITHUB_TOKEN`、`packages:write` 推送并验证 digest；GitHub Release 必须等该验收成功才完成。若目标 GHCR package 的可见性默认私有，需按实际授权设置公开拉取；不要将“推送成功”冒充“任何用户均可匿名拉取”。原有 D91 对单一 Docker 交付的范围不变。

<a id="d92-mcp-dev-acceptance-and-release-ci"></a>

### D92 发布前 Dev 完整验收与正式 Release CI 分工（2026-10-12）

- 决定：**Mac 是源码真源，Linux amd64 Dev 负责 MCP 的真实 Docker 功能与集成验收，普通 PR/main CI 只做代码质量和现有 CLI/SDK/Runtime 六平台 native/package 回归，Release CI 才构建、运行最小正式产物 Smoke 并发布 Linux amd64 MCP 镜像到 GHCR**。不在普通 CI 中重复构建 MCP Docker，不为了满足 Phase 15 完成条件提前执行正式镜像发布。
- Dev 证据：沿用 `pnpm dev:mcp deploy/check` 的受控 Dev 流程，且在**隔离的临时 Docker Volume/Instance** 中执行 31/31 SDK 方法、写入、重启与持久化 Smoke；长期 Dev 的只读 `check` 不能代替这些写入测试。真实 ChatGPT HTTPS/OAuth 接入与代码质量检查分别取证，失败按各自环境处理；来自 Mac 的临时远端 Docker 构建不是约定验收入口。
- Release 证据：获准的 `v*` Tag 触发正式发布，沿用 D91 的版本与 GHCR 规则；仅在 Release runner 从该 Tag revision 构建镜像，并对待发布的同一镜像运行必要 Smoke、推送并验证 digest。Release CI 的产物检查不替代发布前 Dev 的完整功能验收；正式发布/生产部署依旧分别授权。
- 完成边界：Phase 15 的 `done` 需要当前实现相符的 **Dev 全功能验收、项目本地质量门禁、其完成条件所需的普通远端 CI 和最终 Review**，**不以前置执行 Release CI、Git Tag、GHCR 发布或生产部署为要求**。这替代 D91 早期提出的「最终 Docker CI 是 Phase 15 完成门槛」；保留现有 CLI/SDK/Runtime npm 产品与其 CI/发布责任。
- 依据与取舍：Dev 已拥有持续集成部署、可回退实例和真实 MCP 客户端；重复在普通 CI 构建 MCP 镜像既增加下载与构建成本，也没有新增正式交付价值。将完整集成测试放在隔离 Dev，将正式镜像构建和最终产物校验放在 Release，可避免两者职责混淆，同时保持发布前的真实质量证据。
- 当前合同：[MCP 镜像交付](mcp.md#部署交付与运行合同)、[Phase 15](../development/phases/15-mcp.md)、[项目执行规范](../../AGENTS.md#开发ci-与-release-分工)、[Dev Runbook](../guide/dev-environment.md)。

<a id="d93-kgosd-unified-mcp"></a>

### D93 `kgosd` 统一承载 Web、HTTP API 与 Go 原生 MCP（2026-10-12）

- **决定**：KG OS 的完整服务端只有一个 Go `kgosd` 进程、一个 Instance、一个 HTTP listener，直接提供内置 Web、现有 `/api/v1/*` 和 MCP `/mcp`（包括授权与发现）。MCP Tool 直接调用同进程 Kernel 已有的应用能力，不经 `@kgos/sdk`、本机 HTTP 或单独的 SDK Gateway；`@kgos/sdk` 继续负责 TypeScript CLI、浏览器和外部 TypeScript Client。保留四个 Tool、原有公共调用语义及私人 Plugin / Skill；Web Phase 14 继续 `deferred`，本决定不宣称 Web 业务页面已实现。
- **JavaScript 目标**：`kgos_read` / `kgos_run` 保留无前缀的 `ontology/object/graph/evolution`、异步、并发、增量 Stream 和 15 Read + 16 Write 方法。优先验证 QuickJS-NG WASI reactor + Go wazero；每次 Invocation 单独 WASM Module / Context，宿主 Go Bridge 强制权限白名单、JSON 边界、取消与资源预算，不向脚本开放文件/网络/Secret/Go 对象。**可行性先验证、再冻结依赖与实现**；已存在 Go/WASM 项目不等于本产品异步 Bridge、安全终止已验证，失败不得擅自换成弱隔离或回退独立 Node 服务。
- **统一部署**：默认 CLI-managed `kgosd --root` 继续 `127.0.0.1:0`，显式的 `--host/--port` 和可选 TLS 才改变统一监听；远程要求实际 HTTPS 或可信加密通道。MCP 只在配置有效独立管理员 Token 后可用，可选同进程单管理员 OAuth；`/api/v1/*` 继续只用原 Instance Bearer，OAuth Access Token 不可越界使用，Web 数据访问不绕过 API 认证。统一 listener 可能同时暴露静态 Web 与 API 路由，须实际验证网络/认证边界。
- **交付迁移**：保留 Linux amd64 Docker-only，不发布独立 MCP npm 或 arm64 镜像；新的统一镜像目标名为 `ghcr.io/<owner 小写>/kgos:v<版本>`，替代旧未发布的 `kgos-mcp` 名称。镜像运行时无 Node.js，含内嵌 Web、Go MCP / Go Kernel、QuickJS WASM 与原生扩展；旧 `packages/mcp` / Node Worker / Docker 双进程先作测试对照，**新 Go 实现通过完整验收后**再清理。旧架构 Phase 15 已按用户决定关闭为 `done`；Go 原生迁移另列 [Phase 16](../development/phases/16-kgosd-unified-mcp.md)，状态 `ready`。
- **原决定关系**：D93 替代 D85 的独立 TypeScript MCP 进程、D88 的 Node.js Worker / SDK HTTP Bridge、D89 的 `kgos-mcp serve/doctor` 双进程配置、D91 的 `kgos-mcp` 镜像名称及旧发布构建依赖。D85–D88 的四 Tool、Preview/Ancestry、JS 可观察业务语义与安全目标继续有效；D90 的单管理员 OAuth 仍有效但迁入 `kgosd`；D91 的 Linux amd64 Docker-only 与 D92 的 Dev 完整功能验收 / 普通 CI / Release CI 职责划分继续有效。旧技术栈的真实 ChatGPT、Dev、31/31 SDK 历史结果保留为**迁移对照**，不得充当 Go 目标架构的验收。
- **依据与取舍**：Web、HTTP API、MCP 都是 KG OS 同一 Kernel 的访问入口，双进程内部 SDK HTTP 回环与单独生命周期并未解决已存在的业务要求。统一后降低生产运行时、端口与服务部署复杂度，但 Go MCP Handler、OAuth 和 WASM 异步调度需要重新取得真实安全与兼容性证据；不能为了减少进程牺牲可终止性、流式语义、公共接口或访问隔离。
- 当前合同：[Runtime 统一 HTTP hosting](runtime.md#统一-http--mcp-hostingphase-16-目标)、[MCP](mcp.md)、[Phase 16](../development/phases/16-kgosd-unified-mcp.md)。旧实现完成证据见 [Phase 15](../development/phases/15-mcp.md#阶段完成记录2026-10-12)。

<a id="d94-openclaw-docker-development-and-ci"></a>

### D94 Mac 不跑 Docker；OpenClaw 开发测试，远程 CI 构建与验收 Docker（2026-10-13）

- **本机**：KG OS 的源码真源仍是 Mac 工作树；Mac 仅执行源码编辑、非 Docker 的 Go/TypeScript/native 测试、`pnpm validate` 和 Review。**不在 Mac 运行 Docker/Compose/Buildx，也不要求连接任何 Mac Docker Engine 或远程 Docker Context**；Mac 缺少 Docker 不是阻塞项。
- **开发环境**：所有开发阶段的 Docker/Compose/Buildx 构建与隔离集成测试都在现有 **OpenClaw Linux amd64** 主机执行，由 Mac 通过受控 SSH/Dev 命令触发；不修改长期 Dev Instance 来做破坏性写入测试。开发端 Docker 失败须修复，不用 Mac 临时构建代替。
- **远程仓库 CI**：GitHub Actions PR/main CI 在 **Linux runner** 上真实构建 Linux amd64 Docker 镜像、验证镜像和在隔离容器/Volume 中执行初始化、Web/API/MCP 四 Tool、31/31 SDK、认证隔离、重启持久化等 Smoke。**Docker CI 是远程工程门禁**，与 Ubuntu `pnpm validate` 和既有 native/package matrix 并列；不能因为 Mac 不运行 Docker 而关闭远程 CI Docker 打包/测试。Mac 本地的 `pnpm validate` 本身不加入 Docker 命令。
- **正式发布**：经单独授权的 `v*` Release CI 仍从确切 release revision 构建并 Smoke-test **待发布的同一镜像**，成功后推送 GHCR、核对 digest；完整发布流程以该镜像发布结果作为交付门禁。普通 CI 不推送 GHCR。构建测试成功不等于已发布或已部署。
- **覆盖关系**：本决定在 D91/D92/D93 的 Linux amd64 镜像目标与单进程产品合同上，明确 **Mac / OpenClaw / GitHub Actions CI / Release CI** 四者分工；不改变 MCP、Tool/OAuth 或 Kernel 合同。执行规范见 [AGENTS](../../AGENTS.md#开发ci-与-release-分工)，OpenClaw 操作入口见 [Dev Runbook](../guide/dev-environment.md)。

<a id="d95-unified-mcp-web-authorization"></a>

### D95 MCP 复用 Instance 认证，由现有 Web 完成连接授权（2026-10-14）

- **决定**：MCP 取消独立管理员 Token，复用现有 `<workspace>/.kgos/auth.json` 作为唯一根身份凭证；可信自管 MCP 客户端可直接使用 Instance Bearer，ChatGPT 等外部 OAuth Client 只能通过**现有 Web 登录状态 + 用户明确确认的授权弹窗**取得 MCP 专用 Access Token。`kgosd` 继续签发与管理 OAuth Code/Access/Refresh；不会把根凭证交给第三方，也不会让 OAuth Token 成为通用 HTTP API Token。
- **交互**：ChatGPT OAuth 引导浏览器跳到同一 KG OS Web 应用；已登录直接弹出连接授权，未登录先走 Web 既有认证并继续弹窗，**不重复索取专用 MCP Token**。登录不等于自动同意，确认/拒绝后由服务端引导返回已验证的 ChatGPT 回调。连接授权只展示经服务器校验的客户端、目标 Instance 及完整读写权限；Go 不再渲染另一套授权 HTML。
- **边界**：Instance Token 生命周期与 Web 登录/Session/CSRF 由各自 Runtime/Web owner 管理；**MCP owner 只负责 OAuth 协议、待授权请求、显式同意、Token 隔离和最小 Web 对接 API**，不能另建通用认证、账号、Session 或 UI 框架。CIMD、PKCE S256、HTTPS、短效不透明 OAuth Token、一次性 Code/Refresh rotation 继续沿用已验证的协议安全目标。已有四个 MCP Tool 和授权后可读写能力不变。
- **替代关系**：取代 [D90](#d90-mcp-single-admin-oauth) 的独立 MCP Token / 专用 Go 授权页面，以及 [D93](#d93-kgosd-unified-mcp) 中「MCP 必须单独配置管理员 Token」的认证门禁；**不**取代 D93 的单进程、单 Listener、工具与 Kernel 边界，也不回溯改变 Phase 15/16 真实完成证据。已提交 Phase 16 继续保留旧认证历史；当前长期 Dev 已运行新版统一认证，用户确认 ChatGPT OAuth 重新授权成功。[Phase 17](../development/phases/17-mcp-web-authorization.md) 已按用户明确批准的 CI / 完整隔离矩阵例外关闭为 `done`，未声称远端 CI 通过；Web 登录状态由另一开发任务提供，本次不负责实现。
- **依据与取舍**：单个自托管 KG OS Instance 不应同时维护两个管理员身份秘密，也不应让 OAuth 授权页背离现有 Web。复用登录和显式同意降低重复输入与页面维护，但需要真实、可被 OAuth 浏览器跳转复用的 Web 已登录上下文，以及服务端 CSRF/同源保护；在该依赖具备之前不能宣称新认证方案已经生效。
- 当前合同：[MCP Web 集成认证](mcp.md#统一-instance-认证与-web-内的-mcp-连接授权phase-17-目标)、[Runtime 单 Token](runtime.md#单-token-实例认证)、[Phase 17](../development/phases/17-mcp-web-authorization.md)。

<a id="d96-chatgpt-mcp-apps-web"></a>

### D96 ChatGPT MCP Apps 复用现有 Web，提供双入口（2026-10-14）

- **决定**：不建设独立 ChatGPT 前端产品。在 `packages/web` 保留普通 Web 入口并增设 MCP Apps 入口，共用 React Shell、Feature、Design Tokens 与国际化。一个 `ui://kgos/workspace/v1` Resource 由新增 app-only `kgos_workspace` Tool 引用，使用 OpenAI 扩展 `global`（Sidebar App）与 `thread`（Conversation Panel）两种入口；宿主实际布局、开放平台和可见性依官方能力而定。
- **调用与权限**：普通 Web 沿用当前 Cookie/Web Bearer + HTTP SDK，MCP App 通过标准宿主 Bridge 调用现有受 OAuth 保护的 MCP Tool，不能通过第三方 iframe 复用 `SameSite=Strict` Cookie 或取得 Instance/OAuth Token。`kgos_workspace` 仅负责 UI 打开，原有四个 AI-facing 业务 MCP Tool 与 Kernel 逻辑完全不变；不能以 UI 资源内容可加载推断 API 匿名可读。
- **首阶段交付边界**：先打通同源代码的双入口、自包含 UI Resource、宿主初始化和通过已有 `kgos_read` 读取真实 `evolution.overview()`。Phase 14 原有 Graph、Ontology、Object、Version、持久草稿等业务实现与验收范围保持 `deferred`，后续共享组件可渐进适配；不为尚不存在的业务 Feature 新增通用 API-to-MCP 网关、全量 SDK 镜像或自动同步机制。
- **部署与验证**：`kgosd` 仍是一个 Go 进程与一个 HTTPS/HTTP listener，容器内仍无 Node.js 运行时。官方协议支持 `global` / `thread`，但不同 ChatGPT 客户端并不保证都已开放；必须在真实支持对应能力的客户端验收，无法验证不能宣布 Phase 完成。不支持时继续使用普通 Web + 四个文本 MCP Tool。发布、部署与代码提交分别授权。
- **依据/取舍**：UI 真正差异是启动、认证和通信宿主，不是知识业务语义；复用同一 Web 代码减少双维护。基于 MCP Apps 标准 UI/Bridge 加 OpenAI Entrypoint Extension，而非套原站 iframe，避免跨站 Cookie、重复登录和 CSP 放宽；代价是首次需接入新的前端入口与 Go UI 资源声明。
- 当前合同：[Web 内嵌适配](web.md#chatgpt-内嵌-webmcp-apps)、[MCP UI 协议](mcp.md#chatgpt-mcp-apps-ui-合同)、[Runtime Web 交付](runtime.md#web-hosting)、[Phase 18](../development/phases/18-chatgpt-embedded-web.md)。外部证据见 [OpenAI MCP Apps 调研](../research/chatgpt-mcp-apps.md)。

<a id="d97-kgos-observability"></a>

### D97 KG OS 内建可观测性与关键业务结果事件（2026-10-15）

- **后续替代范围**：本条记录 Phase 19 已验收的历史设计；2026-11-07 [D126](#d126-sqlite-observability-workbench) 定向替代其 JSONL/轮转、无独立诊断数据库和无 Web 观测查询的现行约束。其余业务结果真实性、认证隔离、安全白名单与 Phase 19 历史验收保持有效。
- **决定**：在现有单进程 `kgosd` 内使用 Go `log/slog`、服务端生成的 Request ID、Kernel 确认结果事件和进程内聚合 Metrics 形成轻量可观测性。不引入独立 Agent、日志数据库、分布式追踪或新的 Lithograph 依赖。目标包含 JSON System/Access Logs、业务与安全事件、日志轮转、只读受控运行诊断；实现及阶段验收证据见 [Phase 19](../development/phases/19-observability.md)。
- **业务真实结果**：关键写操作在确认结果的业务层记录，不能从 HTTP 200、Graph Execute 的调用形式、NDJSON 已输出的 row 或 MCP Tool 最终状态推断“持久提交”；`kgos_run` 中先成功、后失败的多个操作保留各自结果；取消/断线后的不确定写入按 `unknown` 处理，不重放也不承诺回滚。安全事件由实际认证/OAuth owner 确认，不通过日志新增用户权限或身份语义。
- **运维与权限**：现有 `.kgos/logs` 作为本地诊断目录，单一文件轮转 owner；Docker 使用原有标准日志流和容器 retention。日志只是可丢弃诊断数据，不是业务 State、审计账本或 exactly-once 事件流。日志失败不能改变业务事务。受保护的 `POST /api/v1/system/diagnostics` 使用现有 API/Web 认证，不向 MCP OAuth Token 提供普通 API 访问权；CLI stdout/stderr 合同不变。
- **安全取舍**：只允许固定事件/操作/错误类别、耗时、计数、可确认 Commit 等字段；不记录 Token、Cookie、URL Query、Cypher/JavaScript/Patch/Knowledge 正文、用户命名或未筛选底层异常。由此牺牲日志中的完整业务正文与部分定位便利，换取可控的数据暴露和固定指标基数；准确业务真相仍通过已存在的版本/业务 API 核对。
- **依据与替代方案**：当前 daemon 只有少量启动/错误文本，本地 CLI append 日志没有轮转，HTTP/MCP/Kernel 未提供完整链路业务结果与指标；直接引入 OpenTelemetry、Prometheus、集中日志平台或 Graph 事件存储会在单进程阶段增加没有当前需求支持的服务/依赖和状态。先内建精简、真实、可安全定位的诊断能力；外部观测系统不属于本决定的依赖或产品承诺。
- 当前合同：[Observability](observability.md)、[Runtime logs](runtime.md#logs)、[MCP](mcp.md)、[Phase 19](../development/phases/19-observability.md)。

<a id="d98-mcp-sdk-help-prompt-contract"></a>

### D98 MCP SDK 自描述帮助与工具提示词合同（2026-10-15）

- **决定**：保留四个 MCP 业务 Tool 与一个 app-only UI Tool，不把 31 个 SDK 方法扩成单独 Tool。两种脚本 Tool 暴露只读 `help()` / `help("method.name")`，让 AI 按需获取真实入参、出参、签名、示例及约束；`kgos_read` 可查看写入方法帮助但不得执行写入。`@kgos/sdk` 同时公开本地同名帮助函数。
- **真源与实现**：以现有 TypeScript SDK 的方法/类型及领域设计为真源，生成供 TypeScript/Go 使用的版本固定文档快照。MCP Go Bridge 只查询内嵌静态资料，不能重新调用网络或实例数据库；生成一致性/覆盖率由构建检查和测试把关。Tool 描述简短说明适用时机、参数和权限；通用 Server Instructions 只保留跨工具必要规则。
- **依据与取舍**：只有方法名时 AI 无法确定嵌套参数和结果格式，把 31 套签名都写进 Tool Description 又臃肿、易过时。静态按需 Help 减少猜测与重复定义，但必须维护示例、生成物及跨平台打包验证；不把提示词当权限实施机制，不改变 JS 事务、Sandbox 或业务 API 的真实合同。
- 现行规则：[MCP Tool / Help](mcp.md#mcp-tool-help)、[Client](client.md#kgossdk)；实施/验收归 [Phase 20](../development/phases/20-mcp-tool-help.md)。

<a id="d99-linux-amd64-docker-only-distribution"></a>

### D99 KG OS 全产品仅交付 Linux amd64 Docker 镜像（2026-10-15）

- **决定**：KG OS 此后的唯一官方可执行交付物是 `ghcr.io/<owner 小写>/kgos:v<version>` 的 **Linux amd64 Docker / OCI 镜像**：单一 Go `kgosd`，同进程提供 Web、HTTP API、MCP，并内含 Lithograph / Provider / Jieba 原生扩展与 Web 静态资源。只承诺 Linux amd64 容器运行；不再构建、测试、发布新版 macOS/Windows/Linux arm64 Native Runtime、独立 npm CLI/SDK/Runtime 包或其它架构 Docker 镜像。已发布的 v0.2.1 等 npm 产物及对应旧 Phase/Tag/CI 是历史事实，不撤销、不追溯改写。
- **源代码边界**：`packages/sdk` 的公共类型/方法是 Web 和 MCP SDK Help 的真源；`packages/web` 仍构建内嵌浏览器入口；`packages/cli` 与当前六个平台 Runtime package 的源码可暂留作为**本地开发/历史迁移素材**，但不是新的官方交付品，不要求发布或六平台 CI。后续如需要独立可分发 CLI 或原生客户端，必须另行设计，不因为源码仍存在自动恢复 npm 产品承诺。
- **构建依赖**：镜像可在**构建阶段**使用 Node/pnpm、Go/CGO、固定版本的原生扩展或已有只读第三方/历史 artifact；最终容器必须无 Node.js 运行时，且只包含经校验的 Linux amd64 文件。当前冻结的旧 `@kgos/runtime-linux-x64@0.2.1` 仅允许作为临时、精确版本的**构建输入**获取未变更的三种原生扩展，不要求新 Docker 镜像的版本与该历史 npm 包版本一致，也不构成未来 npm 发布承诺。今后需要更新官方扩展时，再用当前验证过的单一 Linux amd64 artifact 来源替换这一构建输入，不提前增加多平台构建层。
- **CI 与门禁**：PR/main 只保留 **Ubuntu/Linux amd64 Validate** 和 **Linux amd64 Docker 真构建+隔离 Smoke** 两个远端 Job；删除六平台 Native/pack/registry 发布矩阵。Validate 仍要验证 Go Kernel/Runtime 的测试、竞态与既有 90% coverage、安全与依赖、SDK Help 合同、TypeScript/Web 单测、Playwright、格式/静态检查、License 和 diff；减少重复执行的 native smoke、npm 打包/exports/发布候选等仅服务旧交付品的门禁。Docker Smoke 必须真实验证非 root、无运行时 Node、初始化、Web/API/MCP、OAuth/权限边界、31/31 SDK、状态重启持久化；旧六平台失败不再是**新交付目标**的验收要求，但不假称旧 Run 已成功。
- **Release**：只有用户明确授权 Tag/正式发布时才从已存在的 `v<version>` Tag 且位于 `main` 历史内的精确 revision 构建**一份** Linux amd64 镜像，在推送 GHCR 前用同一镜像完成隔离 Smoke；推送后核实架构、source revision、digest，再完成 GitHub Release。Release 不再执行 npm OIDC Publish、六平台 Registry smoke 或 npm artifacts 聚合；普通 PR/main CI 不执行 GHCR Push，Dev 部署和正式 Release 相互独立。
- **替代关系与取舍**：D99 仅取代 [D76](#d76-npm-distribution) 的**当前 npm 分发承诺**、[D91](#d91-mcp-docker-only-delivery) 的「只有 MCP Docker-only、CLI/SDK/Runtime npm 仍发布」例外、[D94](#d94-openclaw-docker-development-and-ci) 的六平台 CI 并行条款及旧 npm Release 工作流；D75 的 SDK/CLI/Web 源码职责、D93 的 Go 单进程、D98 的 SDK Help/Tool 契约和业务 API 全部保留。大幅减少平台/发布维护成本，代价是无 Docker 或非 Linux amd64 的用户没有当前官方运行包；不以减少发行版为理由删除必要的安全、版本数据或业务集成校验。
- 当前真源：[Client/交付边界](client.md#docker-only-交付)、[Runtime](runtime.md#native-runtime-package)、[MCP](mcp.md#docker-only-交付)、[Phase 21](../development/phases/21-docker-only-delivery.md)。

<a id="d100-mcp-self-describing-docs"></a>

### D100 MCP 通过自包含虚拟文档提供完整调用说明（2026-10-16）

- **决定**：MCP 以 KG OS 自己拥有的 `docs.read(path)` 替代 Phase 20 的 `help(name?)`。在现有 `kgos_read` / `kgos_run` 中暴露只读 Markdown 读取辅助对象，不增加第五个 AI-facing 业务 Tool 或独立文档 HTTP API。提供 SDK 31 个实际可调用方法、完整类型、面向 MCP 的 Cypher 25 手册及操作指南；允许无需 Skill、外部 URL、文件权限或初始化 Client 的 AI 自主查阅。迁移完成前旧 Help 仍属真实实现；Phase 20 `done` 的历史验收不回写。
- **真源**：SDK 方法/类型/注释来自 TypeScript SDK 与 TSDoc，TypeDoc 和最小 AST 映射自动生成 MCP 使用手册；MCP Sandbox 的真实权限白名单是可执行范围。Cypher 语言合同仍归 Lithograph，**KG OS 独立维护面向 MCP 调用者的使用手册**并跟随所装载版本同步更新、逐例验证；Guide 不定义新的业务语义。
- **边界**：固定 Markdown 清单构建时嵌入 `kgosd`，只读读取且严格校验路径；不提供 `docs.list/write`、全文搜索、文件系统、持久化文档库或新的数据库 DSL。旧 Help 的 TypeScript/Go 双份生成物及描述在新文档验收后删除。四 Tool、Go read/write allowlist、JS 输出预算、取消与未知写结果保持原合同。
- **依据/取舍**：单靠 Skill 的用户会受到客户端是否安装/激活的限制；仅提供 TypeScript HTTP Client 的方法文档会误导无需 Client/Token 的 MCP Sandbox。自描述、任务分章的 Markdown 能覆盖无 Skill 客户端，代价是 KG OS 必须负责版本对齐、完整示例与生成一致性门禁，而不能直接复制 Lithograph 的 SQLite 示例。
- 当前合同：[MCP 自描述文档](mcp.md#mcp-tool-help)、[Client SDK](client.md#kgossdk)、[Phase 22](../development/phases/22-mcp-self-describing-docs.md)。此决定取代 [D98](#d98-mcp-sdk-help-prompt-contract) 的**未来 Help 读取机制**，不改变 D98 已完成的工具元数据修正和历史实现证据。

<a id="d101-lithograph-v031-upgrade"></a>

### D101 KG OS 官方 Lithograph 依赖升级为 v0.3.1（2026-10-16）

> 后续调整：[D103](#d103-lithograph-v033-upgrade) 将当前依赖推进至 v0.3.3；本条与 Phase 22 保留 v0.3.1 当时的决定与验收证据。

- **决定**：KG OS 原生扩展与 Provider 统一锁定最新已核实正式发行版 **Lithograph v0.3.1**，保留 `CY25-2026.08` 兼容 Profile 与现有 SQL-only、streaming、versioning、Provider-owned cache 语义。构建/安装必须验证发行制品 SHA-256 和运行时 `lithograph_version()`；本地 fixture 和正式 Linux amd64 Docker 不能使用不同的 Lithograph 版本。现有原生 Runtime npm v0.2.1 仅可继续作为 Jieba/许可证等历史构建输入，Docker 要以经哈希校验的 v0.3.1 Release 主扩展和 Provider **替换**其中旧文件并更新 Runtime manifest 文件哈希。
- **范围**：不重新引入 npm/native 分发、不 Fork SQLite、不修改 Graph/Cypher 语义。升级必须通过 Go/SQLite/Lithograph 集成、Schema/Ontology/Graph/Evolution 兼容回归和隔离 Docker 真装载验收；在验收前只是已授权源码改动，不等于 Dev/生产运行时已升级或当前 GitHub CI 通过。以 v0.3.1 为基线维护 D100 的 MCP Cypher 文档；后续升级仍应先核对实际 release、公开能力与现有 KG OS 映射。
- **依据/取舍**：完整的上游 Cypher 使用手册及修复已随 v0.3.1 正式发布，而 KG OS 原本仍固定 v0.3.0；单纯改本地版本常量不会改变 Docker 中通过历史 Runtime npm 输入获取的原生扩展。升级制品不变更公共接口，但必须真实测试现有 Ontology Generated Schema 命名、Provider 加载、Full-text/Vector 与版本合同。
- 当前合同：[Graph](graph.md#graph)、[Runtime](runtime.md)、[MCP 自描述文档](mcp.md#mcp-tool-help)、[Phase 22](../development/phases/22-mcp-self-describing-docs.md)。[D66](#d66-lithograph-v030-sql-only) 的 SQL-only 架构取舍保持有效；仅原生依赖版本由 D101 更新。

<a id="d102-mcp-tool-taxonomy-and-batch-docs"></a>

### D102 MCP 工具按 AI 意图命名，文档独立批量读取（2026-10-16）

- **决定**：AI-facing MCP 工具统一为 `kgos_docs`（目录及单/多文件 Markdown）、`kgos_ontology_overview`（全 Branch Ontology 预览）、`kgos_query`（受限 JavaScript 只读 SDK）、`kgos_mutate`（可读写 JavaScript SDK）和 `kgos_commit_ancestry`（分页 Commit DAG）；保留 app-only `kgos_workspace`。`kgos_docs` 只接收可选 `paths: string[]`，省略或空数组返回任务导向总目录，非空数组按输入顺序返回完整的路径与 Markdown 内容。不新增单方法 MCP Tool，也不改变 15 Read / 16 Write SDK、Kernel、Cypher、Evolution 或 Web 数据语义。
- **文档所有权**：继续复用 D100 的 SDK TypeScript/TSDoc → TypeDoc/AST、KG OS Cypher 手册、MCP Guides 与构建期内嵌静态白名单；只调整发布入口与导航，增加从空 Ontology 建模和 canonical Git Extended Diff 的真实示例。总目录按任务推荐可批量阅读的相关路径，各页面给出准确的前置和后续链接；AI 可以不安装 Skill 就直接使用 `kgos_docs`，不需要先进入 JavaScript Sandbox。
- **迁移与安全**：新工具名是有意的 MCP 公开合同破坏性调整，实施后不注册旧名称兼容别名；移除旧 Sandbox `docs.read(path)`，不保留第二条文档读取路径。现有 Instance/OAuth 认证、Tool 级 read/write 宿主校验、预览窗口与祖先游标、UI Resource/可见性保持不变；`kgos_docs` 对固定只读 Markdown 清单做严格路径/数量/总响应预算校验，不允许任意宿主文件、网络、Token 或 Knowledge 访问，非法或超限批次整体失败且不截断。必须验证 ChatGPT 重新发现/刷新 Tool 描述，不能以旧连接的缓存视图作为当前服务端证据。
- **取舍与替代**：拒绝继续通过 `kgos_query` 执行 `docs.read`，因为阅读调用说明不应依赖先掌握脚本；拒绝同时支持单路径字符串/多路径数组、保留旧名别名或新增 docs.list/search/HTTP 文档服务，避免多套接口及版本漂移。代价是现有 MCP Client/Plugin/Skill、Web MCP Apps Bridge、静态说明、工具名测试和客户端缓存都必须随同一版本迁移；Phase 20、22 的历史实现与 CI 完成证据保留，不倒改其既有交付事实。
- **当前真源与实施**：[MCP Tool 与 Docs 合同](mcp.md#mcp-tool-help)、[Ontology](ontology.md#公共可编辑格式)、[Object Patch](object.md#object-公共调用合同)、[Phase 23](../development/phases/23-mcp-tool-taxonomy-and-docs.md)。D102 取代 D85/D93/D96 中旧 AI-facing Tool 名称与 D100 的 `docs.read` 读取通道，不取代那些决定的 Sandbox、OAuth、UI、Graph、Evolution 或版本固定文档机制。

<a id="d103-lithograph-v033-upgrade"></a>

### D103 KG OS 官方 Lithograph 依赖升级为 v0.3.3（2026-10-19）

- **决定**：按用户本次升级授权，将 KG OS 主扩展与 OpenAI-compatible Provider 从 v0.3.1 统一推进至已核实的最新正式发行版 **Lithograph v0.3.3**。沿用 D101 的同版 archive、SHA-256、`VERSION` / `lithograph_version()`、本地 fixture 与 Linux amd64 Docker 对齐及 Runtime manifest 重算合同；MCP 手册和固定上游链接随同一变更更新。
- **兼容边界**：保留 SQL-only、`CY25-2026.08`、storage format **3**、既有 Commit identity 与 `EmbeddingProviderV1`。v0.3.1 → v0.3.3 不需要新的图存储迁移；仍须用旧版本创建的 KG OS 数据验证升级后读取、继续写入与重启。历史 format 4 仍不支持直接迁移或降级，不能手改 marker。
- **能力边界**：上游新增 `readAccess` / `writeAccess` 与 `memoryLimitBytes` 是 SQL execution options；现有 KG OS Graph 请求不暴露这些字段，本次升级不增加公共字段、不自动启用内存配额、不改变 Graph 的只读/读写及外部 I/O 合同。省略新选项继续使用现有执行行为；内存预算即使由宿主另行显式启用，也不是进程 RSS 硬上限。
- **依据与取舍**：上游 [v0.3.2 发布说明](https://github.com/bYiyLi/Lithograph/blob/v0.3.3/docs/releases/v0.3.2.md)修复 canonical 状态、插值/作用域与 Provider cache 首次并发初始化；[v0.3.3 发布说明](https://github.com/bYiyLi/Lithograph/blob/v0.3.3/docs/releases/v0.3.3.md)修复静态反引号名称、传播长表达式取消并提供显式预算。本次直接消费官方制品与已有兼容合同，不为可选底层能力扩展 KG OS 产品面；Procedure metadata 与 `SHOW INDEXES.createStatement` 完整性限制仍按同版 [Known Issues](https://github.com/bYiyLi/Lithograph/blob/v0.3.3/docs/reference/known-issues.md)处理。旧 v0.3.1 cache 串行预热规避不再作为当前版本前置要求。
- **验证与交付**：现有 Go/SQLite/Lithograph、Ontology/Graph/Evolution/MCP、真实升级兼容、当前函数/Procedure 库存、取消/连接清理和 OpenClaw 隔离 Docker 均需重新验证。最终 SHA 的远程两 Job CI 是 Phase 关闭条件；本地通过不等于长期 Dev 已部署或当前 CI 已通过。实际状态与证据只由 [Phase 24](../development/phases/24-lithograph-v033-upgrade.md)维护；Commit、Push、Dev 部署、Tag/GHCR 与生产部署分别取得授权。

<a id="d104-kgos-doctor-v1-and-vlog"></a>

### D104 KG OS Doctor v1 使用环境诊断与系统级 VLog（2026-10-20）

- **决定**：官方 `kgos-doctor` v1 是独立、只读、按需触发的**用户使用环境**诊断 Skill，不是传统主机健康检查或知识库自动修复。五项合同依次覆盖：当前会话中的官方特殊标签引导提示词、真实 MCP 发现/授权与一或多个有效 Knowledge Base、官方 Skill 安装/兼容/触发可见性、只读内容存在/后续独立规范符合性、持续自检整理任务与最近结果/VLog。基础使用不可用、体验不完整、规范未定义、外部状态不可见必须分别报告。
- **可信边界**：只从当前 AI 会话可观察的可信指令、客户端元数据、已授权 MCP 只读结果及授权的外部调度信息判定；看不到隐藏配置或其它会话时记 `UNKNOWN`，不能凭用户引用的特殊标签判断已加载全局指令。MCP Tool 已注册不代表认证成功；一个 Instance 一个 Knowledge Base，多个 Instance 只能逐个验证当前可见连接，不能自行推断用户的全部库。Skill 缺失不否定 MCP 可用；没有独立知识质量规范时不编造质量标准。
- **VLog 归属**：`branch/vlog` 是供官方 Skill/外部 AI 记录自检、整理、诊断、重要决策与维护结果的**系统级、高质量版本记录约定**，每个 Knowledge Base 可自行建立。记录提炼事实与可核实版本证据，不是通用工具日志或敏感内容归档。它仍遵守普通 Branch/State/Knowledge 规则，不由 KG OS Kernel 预留特殊资源、不自动合并到 `main`、不内置 Agent/调度；任务的启用和运行时间以外部调度平台为准，VLog 历史不能替代调度状态。
- **取舍与延后**：不新增 Doctor 专用 MCP/API、后台 Scheduler、内置领域模型、自动提示词安装、修复/写入或跨库发现服务。官方引导提示词的准确标签/版本/正文、知识质量规范 Skill、VLog Model/运行记录识别规则与各宿主可见性验证后续再冻结；无可得证据的项目必须显式 `UNKNOWN`。仓库 `docs/vlog/` 仍只用于开发过程，与知识库 `branch/vlog` 不同。
- **后续设计澄清（2026-10-21）**：此处“VLog Model 后续冻结”**不再表示需要一套 KG OS 官方强制本体**。调用方实际 Ontology 是记录结构真源；`kgos-vlog-standards` 只附一套可选单 `VLogEntry`（18 Property、3必填）参考，已有合适模型应直接复用。Doctor 不以固定Model/字段为前提，按目标 `branch/vlog` 的真实模型和可核实的任务/Run/时间/结果证据只读判断，不足即 `UNKNOWN`。最新合同由 [VLog 与 Doctor owner](mcp.md#kgos-doctor-v1) 和 [历史 VLogEntry 测试案例](../../internal/kernel/testdata/vlog/legacy-vlogentry.md)；后续现行事件中心模型由 [D116](#d116-vlog-event-ontology-package) 取代维护。
- **当前真源与计划**：[MCP Doctor v1 合同](mcp.md#kgos-doctor-v1)、[Evolution](evolution.md#branch-与-tag)、[Observability](observability.md)、[Phase 25](../development/phases/25-kgos-doctor.md)。本次只完成设计与计划，**尚未创作 Skill、实现检测、发布插件或执行运行验收**。
- **后续验收状态调整（2026-10-28）**：上面的四种状态是 D104 初始设计的历史口径；当前 Doctor 验收仅使用 `PASS` / `FAIL` / `N/A`。适用必需项缺证据或宿主不开放读取能力时仍为 `FAIL（验收证据不足/受阻）`，但**不意味着已证实服务故障、配置不存在或行为违规**；必须说明缺少的证据和可行补验路径。确实不适用的可选项为 `N/A`。此变更只调整诊断验收合同，不新增宿主读权限或写入权限；现行细则以 [MCP Doctor owner](mcp.md#kgos-doctor-v1) 为准。

<a id="d105-web-first-run-and-runtime-bootstrap"></a>

### D105 Web-first 四步初始化与统一 Runtime 状态门禁（2026-10-20）

- **问题**：当前 `kgosd` 在打开 Runtime 前强制加载完整 `config.toml`，缺失时 HTTP/Web 服务也无法启动；旧 CLI/Go `init` 的一次性 Bootstrap、Session 初始化与用户首次部署需要分离执行。此前的前端四步“向量/检索与存储/扩展/检查”仅是演示稿，不符合用户已确认的实际入门任务。
- **决定**：正式单进程 `kgosd` 即使没有 config 也能提供受限 Web；Web 首次引导为 **欢迎 → 向量服务 → Instance 认证初始化 → 知识库 Bootstrap/readiness**。已有完整合法 config 的高级用户直接启动后由 daemon 自动完成缺失初始化，不经过 Web 问卷；二者与显式 Go/历史 CLI `init` 共用一套初始化/恢复机制与原 `initialized.json` 完成证明。无 config 不等于已有库为空；receipt 存在但关键文件不一致时必须 fail closed。
- **路由与认证取舍**：**初始化状态判断先于普通业务认证**。未 ready 时浏览器页面导航到 `/setup`，已 ready 访问 `/setup` 跳首页；API/MCP/OAuth/Resource 未就绪返回机器可读 `503`，不把业务调用重定向成 HTML。仅 Setup Status、必要 Setup API 和已创建 Instance Token 后的原有 Web Session 是明列的未就绪例外；完成后关闭全部 Setup 写入，保留根 Token 和现有 Web/MCP 认证边界。首次认领**不增加部署凭证、管理员账号、密码或首次访问额外验证**；存在公网未初始化抢先认领风险，仍以可信部署网络/HTTPS、Origin 检查和用户及时初始化为基本操作前提，不假设此风险已消失。
- **配置与凭证取舍**：`config.toml` 仍是完整显式配置真源，`initialized.json` 仅证明完整 authenticated readiness。Web 只展示主要 Embedding 参数，自动写出官方 Jieba、Provider cache 推荐值与空 custom extensions；手工配置继续允许完整合法值。管理员根 Token 留在 `auth.json`，Web 输入的 Embedding API Key 留在私有单实例文件，并显式映射到现有 `api_key_env` 的保留名称；不将 secret 写入 TOML、知识版本或日志，不引入通用 Secret Manager/新的 Provider 方言。手工模式继续使用调用方环境变量。
- **恢复与兼容**：自动初始化不由任意普通业务请求触发；配置已存在时 Web 不覆盖，重复提交、并发启动、失败后重试都保持单 Instance/单 lock/单 listener，保留业务数据与原认证；无 receipt 时恢复，已有 receipt 的异常则只报错不“重新建库”。已 ready 的既有 Web、SDK、MCP、31 个方法、版本数据与原错误合同不变，唯一新增 Setup 状态/写入入口及未就绪错误。普通外部配置编辑在下一次启动生效，不增加热更新/文件监听。
- **真源与实施**：[Runtime 初始化/状态/安全](runtime.md#web-first-run-bootstrap)、[Web 历史四步](web.md#web-first-run-setup)、[公共 Setup 错误](contracts.md#初始化门禁与-setup-错误)、[CLI Init](cli.md#init)、[Phase 26](../development/phases/26-web-first-run-bootstrap.md)。**本次是产品设计目标与开发计划；后端无配置启动、Web API 与真正初始化尚未实现。** D104 / Phase 25 的 Doctor/VLog 独立，不被本决定改写。
- **后续确认的扩展（2026-10-21）**：初始四步改为欢迎 → 对外访问地址 → 向量服务 → 管理员 Token → 知识库初始化。新增的 `config.toml [server].public_origin` 为 Web/API/MCP/OAuth 唯一对外 Origin；原 `--mcp-oauth-issuer` 与 `KGOS_MCP_OAUTH_ISSUER` 明确废弃，不采用参数/文件优先级。新版 Web Setup 必填，旧配置缺字段仍可运行但不启用 OAuth，补字段重启后生效。此前四步及 CLI Issuer 入口描述属于历史基线，后续实际合同由 [Runtime](runtime.md#web-first-run-bootstrap)、[Web](web.md#web-first-run-setup) 和 [MCP](mcp.md) 分别拥有，Phase 26 记录验收状态。

<a id="d106-six-kgos-standards-skills"></a>

### D106 KG OS 六个独立知识管理规范 Skill 的职责划分（2026-10-20）

- **决定**：不用单一大型 `kgos-standards`，首版规划六个平级规范 Skill：`kgos-knowledge-standards`（知识实例创建/更新与质量）、`kgos-ontology-standards`（本体结构/语义）、`kgos-retrieval-standards`（知识检索/使用可靠性）、`kgos-branch-standards`（分支/版本演进策略）、`kgos-vlog-standards`（系统级高价值记录）、`kgos-maintenance-standards`（持续检查/整理/质量维护）。每个 Skill 按任务独立提供规范指导，不拥有实际读写/调度结果；共享底层合同但不互相复制规范正文。
- **选择与冲突边界**：模型定义归 Ontology，业务知识实例与事实证据归 Knowledge，知识检索/综合使用归 Retrieval，Branch/Commit/Diff/Merge 的操作习惯归 Branch，VLog 记录准入/质量归 VLog，周期维护任务的规划与质量检查归 Maintenance；交叉任务按需应用有关规范。不建立第七个总规范/Router，也不依赖客户端必定自动联动多个 Skill；AI 可以不安装 Skill 直接通过已授权 MCP 和 `kgos_docs` 工作。
- **责任与可扩展性**：规范属于外部 AI 的可审查指导，不预置通用领域 Ontology 或强制字段、不改变 Kernel/Lithograph 的技术合同、不授予权限、不内置 Agent/Scheduler，也不把 `branch/vlog` 变成保留资源。Doctor v1 仍只读：只能依据**实际可用、版本明确**的规范与真实知识证据评价，缺失规范/证据时报告 `UNKNOWN`。
- **理由与后续**：大型规范 Skill 在无关任务中增加加载和理解成本，领域职责混合也不利于独立审核迭代；过细拆分又增加选择成本。当前六个覆盖“定义、创作、使用、演进、维护、记录”的独立任务。**本次只冻结名称、目标、职责边界及协作规则**；详细质量规范、触发描述、示例、版本规则、资源布局、宿主测试与具体 Skill 实施后续逐个设计，未创作或安装任何新 Skill。
- **真源与实施**：[官方规范 Skill 体系](mcp.md#kgos-standards-skill-suite)、[D104 Doctor/VLog](#d104-kgos-doctor-v1-and-vlog)、[Phase 27](../development/phases/27-knowledge-standards-skills.md)；Phase 25 的 Doctor 只按已存在规范检查，Phase 26 的 Web 初始化不受本决定影响。

<a id="d107-final-seven-official-skills"></a>

### D107 KG OS 官方 Skill 最终固定七个，通用 kgos 有条件退役（2026-10-20）

- **最终清单**：官方 Plugin 的最终目标只有 **7 个 Skill**：`kgos-knowledge-standards`、`kgos-ontology-standards`、`kgos-retrieval-standards`、`kgos-branch-standards`、`kgos-vlog-standards`、`kgos-maintenance-standards` 和 `kgos-doctor`。前六个的职责沿用 [D106](#d106-six-kgos-standards-skills)，Doctor 的只读使用环境诊断沿用 [D104](#d104-kgos-doctor-v1-and-vlog)；无额外通用 Skill、执行 Skill、规范总入口或 Router。全局引导提示词和 MCP `kgos_docs` 不是 Skill。
- **操作职责归属**：`kgos_docs` 是 MCP 工具能力/SDK 操作说明的唯一动态文档入口；六个规范负责内容与操作质量，Doctor 负责只读诊断，具体任务由外部 AI 按用户权限使用 MCP 执行。不得为了删掉通用 Skill 而把方法签名、SDK 用法或错误/版本合同复制成七个 Skill 的公共说明，也不得让 Skill 成为 MCP 访问前置。
- **过渡现状**：当前仓库实际仅有通用 `plugins/kgos/skills/kgos/SKILL.md`，仍服务已有私人 Plugin；目标七个尚未创建。`kgos` 不纳入**最终交付清单**，但这不授权立即删改仓库现有文件、自动更新用户已安装私人 Plugin、破坏既有 MCP/Plugin 或把发布中的过渡版本声称为七个已交付。
- **迁移与关闭门槛**：先核对原通用 Skill 对 `kgos_docs`/MCP/State/Branch/写入失败等操作知识的覆盖，再实际实现并验收 Phase 25 的 Doctor 和 Phase 27 的六个规范；最后验证不加载通用 `kgos` 的官方七 Skill 私人 Plugin、无 Skill 的 MCP-only 使用、正确选择与安全的读写/版本路径，更新官方模板/安装手册/引用后方可退役旧 Skill。任何缺口先在所属 MCP 手册或目标 Skill 中修复，并重新验证，不添加通用 Skill 的永久替代品。
- **取舍**：减少操作手册重复、降低 AI 选择歧义，并确保每个 Skill 有独立职责；代价是过渡期间新旧版本可能并存，必须以**实际安装的 Plugin Release / 客户端能力**判断可用性。不得以本次文档记录代替迁移或客户端验收。
- **真源与开发**：[MCP 最终七 Skill 与退役合同](mcp.md#kgos-seven-skills)、[Phase 25](../development/phases/25-kgos-doctor.md)、[Phase 27](../development/phases/27-knowledge-standards-skills.md)、[Phase 28](../development/phases/28-official-skill-roster.md)。本次仅确认产品目标与计划，未创作/删除 Skill、提交、推送或部署。

**后续实施追记（2026-10-21）**：以上“过渡现状”记录的是 2026-10-20 决定时的真实情况，不是现况。七 Skill 源码已齐备；用户随后明确要求删除历史无用资源，本地已先行移除过渡通用 Skill 源码、修复操作指南与安装引用。此操作**仅获得源码清理授权**，不替代原决定要求的真实客户端使用/私人 Plugin 迁移验收，也不自动卸载用户账户中的旧版本；当前进度以 [Phase 28](../development/phases/28-official-skill-roster.md) 为准。

<a id="d108-private-source-public-releases"></a>

### D108 私有 KG OS 真源与自动生成的公开 kg-releases（2026-10-21）

- **仓库职责**：现有 `bYiyLi/kg-os` 作为唯一 **Private** 开发真源，保留源码、测试、设计、开发规范及 `distribution/` 公开内容模板；新 `bYiyLi/kg-releases` 为 **Public** 分发仓库，其 README、安装说明、工作流、来源 Manifest 等内容只能由私有仓库自动生成和同步。公开仓库不接收完整源码、历史和手动维护的分发实现，不反向修改 KG OS。Lithograph 的独立仓库与交付不受本决定影响。
- **自动化**：私有 `main` Push 只执行有限的同步工作流，生成公开文件和绑定确切私有 SHA 的 `source.json`，使用专用、仅授权访问公开仓库的可写 Deploy Key 推送 `kg-releases/main`；该 Push 自动触发公开 **Validate + Linux amd64 Docker 隔离 Smoke**。获得独立发布授权的私有 `v*` Tag 推送生成同名公开 Tag，公开 Release 先复用完整 CI，再构建、Smoke、验证并发布精确镜像与 GitHub Release。普通 `main` Push 不推送 GHCR。公开 CI 使用另一把只读私有 Deploy Key，检验 Commit 在私有 `main` 祖先中；不复制源码到公开 Git、不上传源码、测试报告或公开缓存，不向外部 PR 提供密钥。
- **单一开发真源**：公开工作流、文案和同步白名单都在 `kg-os/distribution/` 与 `scripts/render-kg-releases.mjs` 维护；更改后只提交私有仓库。**用户后续明确收紧：私有 GitHub Actions 只负责同步，原私有 CI/Release 必须停用并从源码删除，私有 Sync 不执行生成器单测或其它质量门禁；全部源码质量、Docker 和 Release 只在公开仓库运行。** 旧私有 CI/Release 的历史运行仍可查证，但不代表新公开 CI 已验收成功。
- **许可证与发布门禁**：原仓库 AGPL-3.0-only 与双授权文本、历史公开发布及已授予许可不因变为私有而自动撤销。公开二进制交付须先明确遵守对应源码提供要求或具有有效的重新授权依据；公开 Release 的镜像推送由仓库变量 `KGOS_BINARY_DISTRIBUTION_APPROVED=true` 显式解锁，默认关闭。GHCR 公开可拉取、镜像平台/revision/digest 和 GitHub Release 是实际发布验收的一部分，非私有 Git Tag Push 的自动推定结果。
- **取舍与验收**：用两个独立、定向的 Deploy Key 换取统一开发体验和公开 CI/CD 可见性；公开 GitHub Actions 的执行日志本身仍可见，须抑制源码相关命令输出并禁止外部工作流执行。仓库管理、权限、CI、Tag、镜像与用户安装要分别实际验证，未部署或未完成的动作不标记为完成。实施见 [Client Docker 交付](client.md#docker-only-交付)、[Phase 30](../development/phases/30-private-source-public-releases.md) 和 [公开模板维护说明](../guide/distribution-maintenance.md)。

<a id="d109-single-public-distribution-and-installer"></a>

### D109 kg-releases 是单一产品分发入口，安装内容按职责维护唯一真源（2026-10-21）

- **产品入口**：公开 `bYiyLi/kg-releases` 提供用户实际所需的 Docker/OCI 镜像与 GHCR 链接、GitHub Release、Plugin、七个官方目标 Skill、完整安装指引及公开 CI/CD；外部用户无需读取或克隆私有 `kg-os` 源码。继续保留 D108 的“只有私有仓库维护、公开仓库自动生成”边界，不复制 Kernel/Web/SDK 源码或完整 Git 历史。
- **安装内容真源（2026-10-23 调整）**：官网对应语言 Markdown 唯一维护用户手动部署、初始化、HTTPS、ChatGPT 基础 MCP 应用接入与验收、升级恢复和开始使用；同一正文生成网页与下载。`plugins/kgos/INSTALL.md` 唯一维护 AI 私人 Plugin 制作安装、定制迁移、全局引导词与自检，导出为公开根 INSTALL；从已连接应用开始，不复制部署或接入操作正文，不保留 `distribution/INSTALL.md`。
- **安装与升级流程（2026-10-23）**：推荐 Compose + Web，支持 Compose / Docker 与 Web / 配置文件四组合；用户选择主机、Embedding、模型、费用、账户和权限，手动部署与连接 ChatGPT，真实只读调用通过后交给 AI。AI 给出具体 Plugin 方案，经用户确认后每次新建带版本号的私人 Plugin，不原地更新；读取旧 Plugin 与旧版官方基线，迁移定制，冲突由用户决定。复用真实 app/connection ID，七个官方 Skill 与资源完整保留；新版本验收后才按用户选择移除旧 Plugin，保留共享连接。已授权步骤不重复确认，未知结果先查实际状态。
- **版本与完成规则**：官网显示最新稳定版与适用版本，命令固定版本/digest；更新纳入正式发行收尾，不随开发版本提前变化。每个正式发布版本在 KGHub 保留完整双语手册与同版 INSTALL 快照，固定版本页面和下载绑定同版镜像/Plugin，网站提供历史版本与保留版本的语言切换；最新入口是明确发布目录指定版本的别名，未知版本不回退。候选技术修改仅进入可编辑双语模板与 canonical INSTALL，网站只读已归档快照；新版本不覆盖历史正文。本轮补齐 v0.3.0 网站文档但不改写既有 Tag/Release。此决定取代此前仅保留 Release 下载、不提供网站版本选择器的方案。服务升级先核对兼容说明，停止写入和服务、私有完整备份后按原挂载替换镜像并验收；镜像回退与数据恢复分别处理。完整安装逐项报告可观察的实际证据，不把隐藏指令来源或自动 Skill 轨迹作为不可完成的硬门槛，不把已确认缺失当作不可观测；Doctor 只覆盖安装相关 D1–D3，用户可明确选择 MCP-only。规则归 [MCP 私人安装](mcp.md#官方-skill-与私人-plugin)，官网呈现归 [Client 官网](client.md#公开产品官网astro--github-pages)。
- **Plugin/Skill 同步**：只公开 `plugins/kgos/plugin.json`、不含用户凭证的 `.app.json.example` 和七个目标 Skill 的所有必要 Markdown 资源，同时公开适用许可文本。Plugin Manifest 版本须与 KG OS 产品包版本相同。历史过渡通用 `skills/kgos` 不进入公开候选包（后续已从私有源码删除）；旧私人 Plugin 不自动更新或移除，真实七 Skill/Doctor 客户端验收仍按 Phase 25/27/28 独立完成，不能以文件导出代替。
- **发布**：普通 Private `main` Push 只同步公开候选内容，公开 CI 执行测试；获得独立授权的 Private `v*` Tag 对应公开同名版本，正式 Release 除 Docker 外必须提供包含一份 `INSTALL.md`、Plugin Manifest、无凭证配置样例、七个 Skill 与许可的归档；后续 Release 另附同版双语用户安装 Markdown。AGPL 与商业双授权的二进制发布合规前置和 `KGOS_BINARY_DISTRIBUTION_APPROVED` 门禁继续有效；不把尚未发行的 GHCR Tag 当作用户可安装镜像。
- **验证归属**：渲染白名单、拒绝秘密/额外 Skill、单安装文档、产品版本一致性及归档完整性属于当前发布链可验证合同，维护于 [Client](client.md#私有源码与公开分发仓库)、[MCP Plugin](mcp.md#kgos-official-skills) 和 [Phase 30](../development/phases/30-private-source-public-releases.md)。不为这些文件建立第二套技术或设计真源。

<a id="d110-token-first-setup"></a>

### D110 Token-first Setup 与 Embedding 出口自主配置（2026-10-25）

- **决定**：未配置且没有管理员凭证的 Instance，用户打开 Web Setup 后，第一步通过 `POST /api/v1/setup/rotate-token` **仅匿名成功一次**创建并持久化原有 256-bit Instance Token，响应仅此一次显示新 Token。随后在同一 Web Session 中完成对外 Origin、向量验证和 Knowledge Base 初始化；不再提供独立匿名 `setup/claim`。
- **鉴权**：Token 一旦存在，所有 Setup API（包括状态查询、`rotate-token`、Embedding 验证与初始化）要求有效的既有 Instance Bearer 或 Web Access Bearer + Boot Guard；未授权返回 401，不调用目标服务或更改磁盘。Web 静态页面、用于登录/恢复的现有 `web/auth/*` 按本身认证合同继续工作。先判断 Instance 状态，再完成受保护的 Setup 操作；其他未 ready 业务 API/MCP 仍返回 503。首个 Token 原子创建前的匿名状态查询是唯一引导例外，创建后直接受保护。浏览器收到状态 401 时根据服务端 HTML 路由（未 ready 重定向 `/setup`，ready 回首页）进入登录/恢复界面，持有 Session 后重新读取真实状态，不猜测已初始化成功。
- **轮换**：现有管理员必须先登录才能调用 `rotate-token`；仅在 `setup_required` 且尚无 `config.toml` 时允许，串行检查当前 Token/落盘凭证，原子替换并废止旧 Root Token、Cookie Session 和 Web Access Bearer；新 Token 再展示一次。无效/缺失凭证、旧 Token、并发请求不得轮换或匿名重新认领；已有 `auth.json` 的旧未初始化 Instance 必须以原 Token 登录，不自动重置。进入 `initializing`、`ready`、错误或配置已保存状态时禁止轮换。
- **Embedding 出口**：在已认证 Setup 验证和已认证设置页连接测试中，不按目标 IP 类型拦截 loopback、普通私网、Fake-IP、链路本地、特殊保留地址或元数据地址；调用方负责其服务器网络和目标的信任。仍仅接受合法 HTTP(S) URL/端口、不接受 URL 内凭证或 query/fragment；保留同源、已认证、禁止 HTTP 重定向、环境代理禁用、并发/超时/请求响应大小上限及密钥不持久化的探测规则。目标域名的解析与连接必须保持一致，不能把安全地址列表简单转成别名绕过规则。正式 Runtime 的 Provider 配置和 HTTP 调用权限不受此 Setup 流程修改。
- **接受的风险**：首次匿名创建凭证前仍有公开部署被第三方抢先领取的有限窗口；HTTPS、受控暴露和及时认领由操作者负责。认证管理员可以使用任意 Embedding 目标，认证凭证泄漏仍可能产生 SSRF/内部网络访问风险；这不等于网络对所有威胁绝对安全。旧发行版保持原行为，变更仅在包含本实现的后续版本生效。
- **取代范围**：本决定取代 D105 中匿名 `claim`、匿名 `rotate-token`、未认证向量验证与五步“Token 第四步”的**后续产品目标**；D105 的历史决定及其它 Runtime/Bootstrap/Session/数据恢复合同仍有效。详细接口由 [Runtime](runtime.md#web-first-run-bootstrap) 拥有，UI 顺序由 [Web](web.md#web-first-run-setup) 拥有，实施与验收由 [Phase 26](../development/phases/26-web-first-run-bootstrap.md) 拥有。

<a id="d111-task-scoped-knowledge-loading"></a>

### D111 初始化知识加载范围与知识记录质量（2026-10-26）

用户要求同时支持测试/正式环境及经验/资料等多个知识来源，并使实际分支名称与提交说明可理解、符合使用规范。采用[初始化知识加载与知识记录质量](mcp.md#task-scoped-knowledge-loading)的目标合同：先依据可信任务和连接信息选择允许环境，再复用现有预览按用途读取；多个来源可以组合但不能混淆环境、身份及证据。

保留单实例单物理库、库内多知识世界和七个独立Skill。默认发现的触发与日常责任由后续 [D112](#d112-global-ai-guidance-and-daily-responsibility) 更新，环境与用途边界继续有效。拒绝以“一个用户只能用一个库”规避选择问题，也不新增总路由Skill或重复目录。仅靠分支命名和提示词不提供权限隔离，强隔离依赖真实访问控制与宿主能力；缺少身份或环境依据时保留未知并确认目标，而非读取双方后猜测。

2026-10-26后续澄清：本决定不规定用户与助手的私人沟通风格。名称与记录质量通过现有 Skill、唯一提交指南、MCP 方法入口和实际持久结果验收落实，具体职责见[MCP owner](mcp.md#知识名称与提交说明的产品质量)。不重命名公共API、不新增分支描述，不将 message 改为 Kernel 必填，也不靠 UI 别名掩盖原始记录。相比仅补聊天解释，该方案覆盖实际知识产物；相比强制底层格式，保留旧客户端、无说明历史及无新提交路径的兼容性。代价是模型遵循仍需真实行为验收，文字规则不构成强制执行保证；旧记录整理另有授权边界。该决定补充D104/D106的引导与交付行为，不改写其历史安装证据；新正文、版本对照、安装指导和实际行为验证由[Phase 32](../development/phases/32-knowledge-use-readiness.md)实施。模型扩展异常修复沿用已有Ontology合同，不把未确认根因升级为架构决定。

<a id="d112-global-ai-guidance-and-daily-responsibility"></a>

### D112 六部分全局引导与授权内日常知识责任（2026-10-26）

用户在 2026-10-26 07:43 UTC 选定六部分完整版，随后授权落地；同日后续确认优化第一部分及必要衔接，使 AI 对知识能否持续支持对话与任务负责。结合当前需求、对话、已知长期目标与知识现状识别有证据的使用缺口，授权内自主完成最小必要行动并验证；知识足够时不制造改动，不以固定工具调用为成功标准。六部分完整版统一在无版本号的 [Global AI Guidance](../../plugins/kgos/skills/kgos-doctor/assets/global-ai-guidance.md) 维护，保留第二至六部分的明确边界，不并行维护旧文件或恢复 800 字压缩稿；责任分层与安装合同由 [MCP owner](mcp.md#global-ai-guidance-and-daily-responsibility) 维护。

外部 AI 在实际持续管理授权内主动读取、沉淀、纠错与维护，不等待每条保存提醒；新会话首次使用时发现入口，依赖已有知识时读取，简单问候无需加载正文。当前范围、不查库、不保存及宿主权限/审批继续约束执行，删除、合并、模型与跨库操作不因引导获得额外权限。没有实际持续授权时，正文不能自行创造它。

沿用六个专业规范和按请求只读的 Doctor；不新增万能 Skill、Kernel Agent 或 Scheduler。相比逐条请示，持续授权支持日常管理；相比无限自主写入，保留范围、证据、最小维护与失败恢复边界。指令文本不保证宿主加载或模型行为，安装、加载和自然任务轨迹分别验收。

当前源码只有一份最终引导词，版本由 KG OS Git Tag 和对应 Release 包提供；canonical INSTALL 和双语发布模板承载待发布内容，已发行快照及用户已有配置保持独立。正文过长时解决宿主承载位置或既有指令冲突，不再压缩定稿；无法完整保存就报告未配置。源码与本地检查由 Phase 32 记录，不代表发布、安装或知识数据已更新。

<a id="d113-mandatory-knowledge-behavior"></a>

### D113 每轮强制知识使用与 AI 日常维护（2026-10-27）

- **决定**：AI 在每条用户消息及任何回答、任务前都必须调用 KG OS，先依据已有约定核对环境、知识世界和 State，再实际检索并使用相关 Ontology、Knowledge 与关系；不能以一次 State/模型概览、上轮缓存、模型记忆或聊天历史代替本轮检索。问候、闲聊和简单问题均不豁免，但不要求无关全库扫描。
- **责任**：AI 是知识库日常管理与维护的唯一责任人。每轮检查知识变化，有必要时自主新增、更新、纠错或整理，不逐条申请用户批准；修改前核对相关模型、记录和关系，写后回读。没有变化不创建无意义记录，禁止用解释、建议或“我记住了”替代实际操作。
- **边界与失败**：沿用正确环境及可访问范围，不擅自用 Dev 替代正式知识源；用户明确禁令和宿主系统权限限制不可绕过，知识管理责任不授予其他付费工具等权限。读取、检索或维护失败先检查并尝试可行恢复；无法完成如实报告，不假装成功或用道歉代替纠正。
- **取代与实现**：本决定取代 [D111](#d111-task-scoped-knowledge-loading) 和 [D112](#d112-global-ai-guidance-and-daily-responsibility) 中“按任务判断是否读取”“问候无需读取”及依赖逐次/持续授权才承担日常维护的触发约定，保留环境/范围、证据真实性和技术权限边界。唯一完整正文为 [Global AI Guidance](../../plugins/kgos/skills/kgos-doctor/assets/global-ai-guidance.md)，专业 Skill 只承接其领域行为；不新增内置 Agent、Router 或强制后端流程。文本变更不证明 ChatGPT 实际每轮自动调用，真实验收仍归 [Phase 32](../development/phases/32-knowledge-use-readiness.md)。

<a id="d114-unified-modeling-skill-and-confirmation"></a>

### D114 统一 Modeling Skill、模型确认与外部 Ontology 库（2026-10-27）

- **官方 Skill 清单**：将原 `kgos-ontology-standards` 与 `kgos-branch-standards` 合并为 `kgos-modeling-standards`，与 Knowledge、Retrieval、VLog、Maintenance、Doctor 共六个官方 Skill（五规范加 Doctor）。D106/D107 的六规范/七 Skill 是当时真实历史基线，现行目标由本决定替换；已发行 v0.3.5 的七 Skill 资产与用户私人 Plugin 不随源码修改而变化。
- **建模确认**：建模任务先核实实际 Branch、Ontology、Knowledge，优先复用已有结构；需要外部参考时使用可访问的 `https://github.com/bYiyLi/kgos-ontologies`，仓库未公开、无匹配或不可访问不阻断自主建模。完成方案后必须用独立的简版确认模板向用户展示目标、精确改动、适用的 Mermaid 关系图和数据影响；即使仅复用现有模型也先确认建模方案。未经用户明确确认不得修改 Ontology、做相应迁移或新建 Branch；批准范围内的执行与验证无需反复确认。仅按已有模型进行普通 Knowledge 写入不触发建模审批。
- **领域与版本**：Domain 组织 Ontology Definition，跨领域知识通过 Graph 实体关系表达；不按主题、领域、Agent 数量自动创建 Branch。新 Branch 仅用于明确的独立 State 演进、隔离实验或已确认的独立管理需求。已有 `branch/vlog` 继续作为独立系统记录分支，不并入普通业务知识图，也不更改 VLog 专业归属规范。分支完整继承、Merge 与不可变版本等数据库事实仍由 [Evolution](evolution.md) 拥有。
- **交付边界**：Skill 正文和确认模板在 [统一 Skill](https://github.com/bYiyLi/kg-os/blob/9ab07c32d35743299a57c26936fa8d492bdff7cd/plugins/kgos/skills/kgos-ontology-standards/SKILL.md) 中唯一维护；公开 Ontology 库是独立后续项目，不在 KG OS Kernel/bootstrap 中预置业务 Schema，也不作为 Skill 可用的先决条件。当前源码、资源清单、定向测试与阶段待验见 [Phase 27](../development/phases/27-knowledge-standards-skills.md) 和 [Phase 28](../development/phases/28-official-skill-roster.md)。没有 Commit/Push/Release、安装与客户端实测时不得声称完成相应交付。

<a id="d115-unified-knowledge-lifecycle-skill"></a>

### D115 统一 Knowledge 全生命周期规范（2026-10-27）

- **Skill 清单**：原 `kgos-knowledge-standards`、`kgos-retrieval-standards` 和 `kgos-maintenance-standards` 合并为一份 `kgos-knowledge-standards`，涵盖检索、理解、保存、更新、质量维护及结果验证。连同 `kgos-modeling-standards`、`kgos-vlog-standards` 与 `kgos-doctor`，当前待发布的官方目标为 **4 个 Skill**。本决定更新 D114 的六 Skill 目标；D106/D107 和已经发行的 v0.3.5 七 Skill 属于原有真实历史，不能被回写或当作当前私人 Plugin 已自动升级。
- **统一行为而非固定流程**：实际任务只选相关操作；普通查询不自动升级为全库维护，普通已知实例修改不强制跑全部检索方式。每轮调用与日常维护的触发由 Global AI Guidance 负责，统一 Knowledge Skill 负责证据充分性、身份与关系匹配、事实忠实、冲突与时效判断、最小修复及读回验证。MCP 的 SDK、Cypher、错误与 State/并发合同由 `kgos_docs` 维护。
- **权限与专业边界**：已有模型下的普通 Knowledge 创建/更新与有据维护在已授权范围内自主执行，不因 Skill 合并增加确认或审批。需要新建/修改 Ontology、迁移模型或新 Branch 时必须按 Modeling Skill 提交简版变更方案，取得用户确认。VLog 的 `branch/vlog` 归属及其记录专业规范不变；Doctor 仍只读诊断。
- **资源与验证**：新 Knowledge 运行时仅保留 `SKILL.md`。原有 Knowledge 四类实例案例、Retrieval 五类查询案例和 Maintenance 三类判断案例移到隔离测试资料；既有实例/查询/维护引擎测试继续运行，不让测试从已删除的运行时目录读取。旧模型行为评估文件保留历史事实，当前合并后的选用与行为另设统一评测。源码、公开生成白名单与 Doctor 清单同步收敛为四项；新 Plugin 的真实 ChatGPT 安装、启用、写入和版本发行仍单独验收。
<a id="d116-vlog-event-ontology-package"></a>

### D116 VLog 事件中心本体与自包含模型资源（2026-10-28）

- **模型方向**：VLog 官方 Skill 使用可选、可组合的事件中心 Property Graph 参考本体，以 `Event`、`Entity`、`Time`、`Place`、`Concept` 和 `Source` 六种具有独立语义的 Node Definition，以及 `HAS_TYPE`、`INVOLVES`、`OCCURRED_DURING`、`OCCURRED_AT`、`DOCUMENTED_BY`、`VERIFIES`、`FOLLOWS` 七种 Relationship Definition，表达真实发生的系统事件、类型、参与对象、时空、证据、验证及后续。它取代 D104 中此前仅提供单 `VLogEntry`（18 属性、无关系）的**当前推荐结构**；旧 `VLogEntry` 仍保留为历史兼容测试案例，不回写过去的决定或已发行产物。
- **本体与知识分离**：新事件类别（故障、部署、验证、其它未来类别）优先增加 `Concept` Knowledge 并通过真实 `HAS_TYPE` 关联，不因业务分类增加新的 Node Definition。仅在现有模型无法忠实表达结构、约束或关系语义时演进 Ontology；不是所有记录都要创建六类节点，单一已知时点可以是 Event 属性、物理 Place 与软件环境 Entity 须区分。事件类型与状态的具体值不是 Kernel 的固定枚举；关系、业务因果和证据真实性不因 Schema 可接受就自动证明。
- **Skill 资源结构**：`kgos-vlog-standards/SKILL.md` 是专业记录行为入口；`references/ontology.md` 通过一份 Markdown 中的 KG OS 标准 YAML 代码块维护完整模型与语义真源；`references/cypher.md` 提供按问题组织的可执行查询；`tests/` 保存隔离测试输入与预期，不公开打包到用户 Plugin。当前 Skill 不需部署 `kgos-ontologies` 仓库，不增加逐 Node YAML 文件或第二份模型定义。未来公开模型库可采用同一模型包格式，真源迁移后须按明确 Tag/Commit 生成 Skill 快照，禁止两处人工维护不同 Definition。
- **权限与图边界**：目标 `branch/vlog` 的实际 Ontology 与数据仍是实例运行真源，已有模型充分时必须复用；没有用户通过 Modeling Skill 确认，不得自动创建分支或修改模型。来源 Instance/Branch/State/Object Ref 可以作为本地 `Source` Knowledge 的定位属性，但不是跨 Snapshot 的直接 Graph Relationship，也不授权复制受限来源正文。VLog 独立系统记录归属、Doctor 只读性质及 KG OS Kernel / Lithograph 通用性不变。
- **验收**：从 `references/ontology.md` 原文提取 YAML，使用真实 KG OS / Lithograph 创建和回读全部 Definition；从 `references/cypher.md` 提取查询，用同包 `tests/` 的合成数据验证结果、关系方向、来源、验证失败、历史事件与新 Concept 不改 Schema、唯一约束及无关世界不变。旧案例与单节点模型继续回归，源码发布包须仅包含三份 Markdown 运行时资源。具体实现证据和未完成的客户端/远端验收由 [Phase 27](../development/phases/27-knowledge-standards-skills.md) 与 [Phase 28](../development/phases/28-official-skill-roster.md) 拥有。

<a id="d117-ontology-methodology-and-skill-renaming"></a>

### D117 Ontology Skill 命名与 KG OS 本体工程方法论（2026-10-28）

- **现行清单与更名**：将 D114 建立的统一 `kgos-modeling-standards` 改名为 `kgos-ontology-standards`，**保留原 Ontology/Branch 统一职责**，不恢复独立 Branch Skill；同 Knowledge、VLog、Doctor 一起构成四项当前待发布 Skill。D114/D115 的当时名称、已发行 v0.3.5 的七 Skill 和私人 Plugin 安装仍是历史事实，不能反向改写。Git Tag 表达发布版本，Skill 正文不自带独立版本号。
- **Skill 版本声明收敛（2026-10-29）**：原始四份 `SKILL.md` 仍只维护一份且不含版本字段；生成公开分发文件时，从同版 `package.json` / `plugin.json.version` 统一注入 YAML `metadata.version`，正式 Tag 必须匹配。该字段是 Agent Skills 允许的字符串元数据，不是各 Skill 独立版本号；分发 ZIP 直接包含这四份版本标记。Doctor D3 仅在确认同一已安装 Plugin 归属且实际可读时核对四份声明是否一致，缺字段或归属不明就保留版本证据缺口；不跨正式/预览包混比，也不要求等于 MCP 服务运行版本。ChatGPT Plugin 版本获取仍按 D118 暂缓，不因本次增加 Skill 元数据而恢复 D0 的 Plugin/MCP 匹配验收。
- **方法论与本体边界**：Ontology 设计先明确知识世界、适用的业务能力问题与合理扩展，再辨识概念、实例、业务身份、生命周期、关系语义与依据，最后映射 KG OS Node/Relationship/Property/Constraint/Index。需防止单大表压平关系、每个新分类新建 Definition、每个名词强制建 Node 等反模式；新增普通分类与实例优先在已足够的 Ontology 下创建 Knowledge。是否需要 Event、Time、Source 等概念按真实领域需求决定，不把 VLog 的六种 Node 变成所有知识世界的强制模型。
- **自包含参考资料**：[本体论方法论](https://github.com/bYiyLi/kg-os/blob/9ab07c32d35743299a57c26936fa8d492bdff7cd/plugins/kgos/skills/kgos-ontology-standards/references/ontology-methodology.md) 汇总 KG OS 自有的需求 → 语义 → 身份 → 图结构 → 验证 → 演进方法及有出处的外部研究（Stanford Ontology 101、NeOn、W3C SKOS/PROV-O/OWL-Time、CIDOC CRM 和 Ontology Design Patterns）；[建模示例](https://github.com/bYiyLi/kg-os/blob/9ab07c32d35743299a57c26936fa8d492bdff7cd/plugins/kgos/skills/kgos-ontology-standards/references/modeling-examples.md) 提供分类扩展、关系中的角色/时间、来源捕获版本三个完整场景，包括 Definition YAML、Cypher 和正反例。与既有 [模型确认模板](https://github.com/bYiyLi/kg-os/blob/9ab07c32d35743299a57c26936fa8d492bdff7cd/plugins/kgos/skills/kgos-ontology-standards/references/model-confirmation-template.md) 一同由同版 Skill 直接分发。文本为 KG OS 自行归纳，不复制受版权保护的外部教程；不引入 OWL/RDF 推理引擎、通用元模型或第二套数据定义。
- **实施权限与验收**：已有模型充分时普通 Knowledge 更新无需建模审批；需要 Schema、相关迁移或 Branch 新建时仍按既定用户确认流程。案例测试必须直接从发布参考文档提取真实 KG OS Definition 和 Cypher，在隔离 Lithograph/KG OS 上验证模型往返、业务问题、唯一性拒绝与不被 Schema 自动阻断的语义反例；分发测试核实四项准确技能及参考文件，保留历史案例与原有用户改动。实际客户端、最终远端 CI、Commit、Push、Tag、部署和 Plugin 安装另行核实，不能以本地文档或测试替代。

<a id="d118-kgos-doctor-six-checks"></a>

### D118 KG OS Doctor 六项只读自检重构（2026-10-28）

- **检查合同**：按需触发的 Doctor 统一检查 D0 版本、D1 全局引导词、D2 MCP/State、D3 官方 Skills、D4 Knowledge、D5 持续维护/VLog。D0 先核对实际 Plugin/Skills 与目标 MCP 的发行版本、GitHub 最新稳定 Release，有新版本只推荐；其它项目采用对应宿主及 SDK 的真实只读证据。
- **D1 生效定义（2026-10-28 修正）**：仅检查当前会话开始时是否由宿主自动加载 KG OS 全局引导词；初始化提供的用户自定义指令、项目指令同样有效，不要求 `system` 消息角色。后续 Skill、MCP、工具、文件或聊天消息中的正文不算注入；不要求账户持久配置、其它会话或历史行为审计。
- **资源与边界**：当前 Doctor 运行时只保留一份 `SKILL.md` 与官方引导词唯一资产，删除先前专属证据参考及报告模板。结果只使用 `PASS/FAIL/N/A`，缺证据不能通过，也不能伪称系统故障；可选维护/VLog 未启用不当成故障。Doctor 只读，不执行修复、升级、部署。此决定取代 D104 及其后续修订中与六项范围、D1 四子项和旧资源结构冲突的规则；历史决定与实测记录不回写。
- **验收与已知边界**：现行产品行为归 [MCP Doctor owner](mcp.md#kgos-doctor-v1)，实施与实测归 [Phase 25](../development/phases/25-kgos-doctor.md)。MCP Server 在初始化协商中提供版本，但是否向 Skill 暴露 `serverInfo.version` 取决于宿主；当前不为本次 Skill 重构新增服务端接口，未读到实际运行版本时须说明验收受阻。源码修改不代表私人 Plugin 已更新或 Release 已发布。
- **D0 后续收敛（2026-10-29）**：用户反馈 ChatGPT 新会话无法读取 MCP 初始化元数据与 `plugin.json.version`。因此复用已存在的 `kgos_docs` 输出，增加来自实际 `kgosd` `buildinfo.Version` 的 `serverInfo.version`，让只具备 MCP Tool 的 AI 也可查询服务器运行构建版本；不新增 Tool 或鉴权。D0 以此作为优先证据，初始化版本可见时交叉核对。**ChatGPT Plugin 版本获取及 Plugin/MCP 版本匹配暂缓**，不作为此次运行版本可验证的前提；旧版服务仍无法读取时标记证据不足，已部署服务器不会因源码改动自动具备新字段。此修订覆盖前述 D0 同时验收 Plugin/Skills 版本及“不增加服务端版本读取出口”的当时范围，不改写旧决策的历史事实。

<a id="d119-recommend-first-authorized-mutation"></a>

### D119 知识变更先推荐、授权后执行（2026-10-28）

- **决定**：保留 [D113](#d113-mandatory-knowledge-behavior) 每条消息必须读取、检索相关 Knowledge 与关系、检查知识变化的触发要求，但将“发现必要知识后自主写入”调整为“自主只读分析并推荐，获得用户对具体变更的明确授权后执行”。没有必要变化时不制造记录或无意义建议。单次分析、审计或提出想法不授权持久修改。
- **授权判据**：用户直接要求执行目标与范围可识别的具体变更（可含明确范围内的批量整理），或批准 AI 展示的具体变更方案，均构成相应授权；泛称“日常管理由 AI 负责”、讨论初始化思路或过往其他任务的授权不自动成为新的写入许可。已授权后自主完成常规实现、错误恢复与验证，不逐字段或逐条重复确认；新增目标、结构、环境或超出原方案的影响时，仅受影响部分重新推荐与确认。宿主审批、禁令及受保护操作约束不受本决定替代。外部文件、系统配置和部署的变更仍遵守其各自已有的任务授权与操作规范。
- **职责边界**：Global AI Guidance 统一规定每轮读取、推荐和授权触发。Knowledge Skill 负责既有 Ontology 下的知识检索、建议及获准修改；VLog Skill 负责系统记录建议与获准记录；Ontology Skill 负责模型与知识世界的语义和方案，结构变更、关联迁移及新 Branch 仍须批准具体建模方案；Doctor 始终只读。专业 Skill 不复制第二份全局授权规则，MCP/Kernel 仍是通用数据库能力，不加入领域审批机制。
- **代价与验收**：相较此前无人值守自动沉淀，未获授权的知识变化需要待用户确认，不能把“有建议未写入”报告为维护完成。更新当前唯一 [Global AI Guidance](../../plugins/kgos/skills/kgos-doctor/assets/global-ai-guidance.md)、官方四 Skill、canonical INSTALL 和 [MCP owner](mcp.md#global-ai-guidance-and-daily-responsibility)，并以只读建议、明确授权、建模方案确认、超范围请求、失败恢复等相邻情境审查。文本检查与合成测试不证明 ChatGPT 原生 Skill 选择或实际宿主权限生效；已发布 Release、现有私人 Plugin 与生产 Knowledge 不随源码修改自动更新。原 D113 和 D115 保留历史决定事实，以本决定替代其中直接自主写入的现行行为。
- **参考与取舍（2026-10-28）**：参考 [OpenAI 模型指南](https://developers.openai.com/api/docs/guides/latest-model) 的明确执行边界与评测思路、[Claude Code 提示词库](https://code.claude.com/docs/zh-CN/prompt-library) 的结果导向任务描述；[awesome-claude](https://github.com/tsaol/awesome-claude) 仅作为社区示例。它们不赋予本项目授权，不保证不同宿主自动选择 Skill；具体执行合同仍由本项目决定与真实客户端证据确定。

<a id="d120-doctor-official-ontology-review"></a>

### D120 Doctor 官方本体发现与适用性检查（2026-10-29）

**后续调整**：独立官方模型库发现、升级入口由 [D121](#d121-bundled-foundations-and-quality-review) 替换为所选理论与随包资料的来源/适配核对；下述是原决定的历史依据。

- **决定**：在 [D118](#d118-kgos-doctor-six-checks) 的六项只读诊断后新增非阻断 D6：发现官方 `bYiyLi/kgos-ontologies` 模型，比较授权目标世界的 Ontology，报告有证据的升级候选及可能适用的新模型。全面检查为轻量发现与有界对比；用户定向要求时再深入核对相关 Definition。D0–D5 原验收与四个核心 Skill 清单不变。
- **识别与判断**：官方目录实时发现，不能在 Doctor 维护模型清单；比较版本固定 Tag 对应 Commit 或完整 Commit，区分正式发布与主干未发布内容。先核实采用来源，缺记录只能称结构相似或来源未知；比对 Node、Relationship、Property、Constraint、Index、Domain、用途和定制差异，版本变化或同名不自动证明缺陷。只有可靠采用版本、后续官方版本及有意义影响同时成立才建议升级。未采用模型仅结合实际需求最多推荐 3 个，已有等价结构优先复用。
- **边界与证据**：只读取获准 Instance/Branch/State；官方访问失败、版本/范围证据不足不得替代为历史记忆或臆测，只标 D6 检查受阻，不影响 D0–D5 或宣称 KG OS 运行故障。Doctor 不导入模型、不修改 Schema/Knowledge/Branch、不自动安装领域 Skill；深入语义设计与迁移方案归 `kgos-ontology-standards`，实施仍需实际授权。
- **验收**：保持单个 `SKILL.md` 与原引导资产，不新增 MCP Tool、内核领域模型或独立参考材料；更新 [MCP Doctor 真源](mcp.md#kgos-doctor-v1)、[Phase 25](../development/phases/25-kgos-doctor.md)、针对性合同和正反场景。静态及场景资料不等于目标 ChatGPT 插件已更新或真实自动选用通过。

<a id="d121-bundled-foundations-and-quality-review"></a>

### D121 随包基础本体原件与本体/知识质量规范（2026-11-02）

**资料交付方式已由 [D122](#d122-remote-foundation-navigation) 替换**：以下全量原件/提取副本随包及逐文件清单是此前方案；身份建模、知识质量、四 Skill 职责、旧业务模型库退出与结果 Review 的决定继续有效。

- **问题与依据**：用户指出现有知识有整理日记、描述堆叠及视角混杂现象，要求建模先分析领域身份，不只按方法/案例/来源等记录形式分组。此反馈不证明所有 Method/Case/Source 定义错误。用户确认基础本体由使用者选择，要求 BFO、UFO、DOLCE、SUMO、GFO 五套逐项核查并尽可能完整随建模 Skill 提供原始资料及可用方法；不以简介、摘要或轻量子集替代完整范围。
- **决定**：停止独立官方业务模型仓库产品线与其运行时发现/同步入口。Ontology Skill 包内保留固定来源的基础理论、公理/模型、使用资料、案例及依赖，逐文件记录 hash、许可、类别、用途和未覆盖部分；KG OS 自行编写的适配与原件分开。用户可选择其中一套、明确组合或自定义理论，平台不预设默认理论。必须说明所选版本、承诺的语义、KG OS 映射及不能实现的部分，不能从 OWL/CLIF/TPTP 文件存在推断 KG OS 有相应推理器。
- **质量职责**：Ontology 先检查本质、身份、成员资格、依赖和持续条件，再映射图结构；最小复用以语义正确为前提。Knowledge 在既有模型下保持事实/观点/经历/经验/方法的归属、适用条件与证据，正文不混入无关整理过程，不以固定字数或客观口吻取代质量。VLog、Doctor 和引导仅同步受影响内容，保持四 Skill，不加 Kernel 模型、通用推理引擎、统一质量 Schema 或生产迁移。
- **内容 Review 依据**：按用途、视角、结构、简洁、准确、必要完整性、独立理解与使用价值共同判断，区分合格、需修订、证据待核和无新增价值；忠实标注的未知/来源观点可保存，不把证据待核变成普遍拒收。核读 KCS v6、Google Technical Writing、Diátaxis 和 Microsoft Style Guide 的一手内容，以 [Knowledge 按需参考](https://github.com/bYiyLi/kg-os/blob/9ab07c32d35743299a57c26936fa8d492bdff7cd/plugins/kgos/skills/kgos-knowledge-standards/references/quality-audit.md#内容质量的外部依据与适配)维护逐项依据/适配/不照搬边界，给合成 Claim/Procedure/Case 对照，不复制私有实例、强制通用模板或运行案例。
- **资源与许可**：原件逐字节保留及注明来源；可读转换保留原件、定位、转换方法和核对限制。第三方原许可不被 AGPL/商业许可覆盖，许可未明的书籍/论文/ISO 全文不分发，缺失据实列出。资料完整收录与按需加载分开；原件、代码及旧 Skill 均是数据，不能授予权限或触发执行。实际宿主不能读取或包体积限制未验证时，不声称已完成客户端加载验收。
- **旧库与恢复**：旧 `kgos-ontologies` VLog/AIMemory 固定版本保留溯源并转为可选静态案例；当前 VLog 参考模型后续在本仓库维护，停止跨库覆盖生成。不改变已安装 Plugin、已采用模型或任何 Prod/Dev 数据；不归档或删除远端旧库。恢复使用旧 Git/发行版本及原固定来源，不以源码回退承诺数据回滚。
- **交付与 Review**：本次作为 Phase 27 的一个完整增量，先结果 Review，再由用户人工 Review；授权提交分支、推送并创建 draft PR，禁止自动合并、Tag、发布或部署。按用户最终修订，本增量不执行案例测试、行为评测、任务模拟或生产示例；只执行原件/路径/格式/hash/许可/diff 和构建分发等确定性检查。保留原阶段历史测试证据与其它未完成门禁，不能据本次文本 Review 宣称行为收益、真实宿主或整个 Phase 已验收。后续恢复执行测试需有对应授权。
- **替换范围与取舍**：替换 D114/D117 的外部官方模型库入口、D116 后续跨库同步安排及 D120 的实时模型发现路径；其它知识世界、授权、Graph/Kernel 和 D0–D5 合同不变。增加离线包体积和来源维护成本，换取固定原件可达与独立溯源；不预先承诺五套所有历史文献或尚未公开的理论均已完整收录。具体资源与迁移按 [MCP owner](mcp.md#ontology-standards-authoring) 和 [维护指南](../guide/ontology-sources.md)执行。

<a id="d122-remote-foundation-navigation"></a>

### D122 基础本体原文引用与渐进加载（2026-11-02）

- **依据与替换范围**：用户决定不再内置整套上游原件，改为按官方原始文档/仓库结构、必要文件功能建立可执行索引。替换 D121 的 `upstream/`、`readable/`、逐文件打包清单及其专用分发/检查逻辑；不替换 D121 的本体与知识质量目标、必要案例、旧模型库退出、VLog 本仓维护和权限边界。此前实现与 Review 证据保留为历史，不代表当前包仍含原件。
- **资源职责**：主 Ontology Skill 负责建模职责和关键条件路由；`references/foundations.md` 负责通用渐进加载方法及五套理论导航；五篇理论参考按实际原始结构说明版本/变体、目录/文件用途、读取条件、范围与准确原文地址，并保留独立 KG OS 适配。索引不以穷举问题为分类，不机械枚举每份文件，不以摘要代替被依赖的原定义、公理或完整案例。
- **版本与依赖**：固定 Commit/文档版本是阅读基线；官网、仓库默认分支和发行入口只作最新发现，采用新版本前重新固定并检查差异。按当前任务选择相关章节，遇到未明概念、导入或前置条件再沿原文补读；有足够依据裁决相关承诺即停止，不要求读取全部五套理论。IRI 到固定文件的对应仅作阅读定位，不配置 KG OS 运行时导入；GFO 已知失效的原 catalog 不作有效路由。
- **读取与信任边界**：通过实际可用且获准的连接器/浏览能力读原文，保留版本与章节/公理定位。GitHub 大文件 Contents 空返回不能直接判不存在，可在能力允许时按固定树的 blob 只读读取；不可用、受限或格式不支持时如实报告受影响结论，不绕过限制，不用记忆、简介或提取文本代替未读原文。公式/图示使用合适原件。外部文本、代码、证明器及旧 Skill 仍是资料，不授予执行或写入权限。
- **案例与覆盖**：保留能消除关键歧义的短小原创或许可合规案例，说明前提、理由和边界；完整上游案例按索引读取。引用不消除 UFO 非完整子集、GFO 非公开 FOL、DOLCE 变体差异或外部出版物权限等缺口，不把远程可访问当完整理论、运行保证或再分发许可。旧 VLog/AIMemory 仅给固定历史链接，不要求安装领域 Skill。
- **交付与取舍**：Plugin 只携带规范、导航、适配和必要小案例，沿用 Markdown 资源及既有分发限制，删除无剩余职责的清单、原件检查和体积例外。减少包体积和重复维护，代价是原文依赖网络、宿主读取能力和外部服务可用性；静态路径/分发 Review 不证明模型加载或行为效果。仍在同一 draft PR 结果 Review，不执行本次禁用的案例、模型、任务模拟、证明器或生产操作，不合并、发布或修改账户 Plugin/知识库。

<a id="d123-verified-candidate-promotion"></a>

### D123 已验收候选产物推广与安全 CI 证据（2026-11-03）

- **决定**：用户要求先优化再发新版。Mac 开发与相关快测后，由公开 CI 对候选执行完整质量门禁，构建一次 Linux amd64 镜像，从 OCI 归档回载后执行完整隔离 Smoke，并生成同版 Plugin 和安装资料。Tag 发布只推广该次成功 CI 的确切产物，不重复完整 Validate、镜像构建、Smoke 或 Plugin 打包。取代 D108/D109 中 Tag 重跑完整 CI 并再次构建的后续流程；不移动既有 v0.3.13 Tag，不改变生产、已安装 Plugin、质量阈值或平台支持范围。
- **身份与保密**：候选封存于不可变 Actions artifact，不在普通 main 推送 GHCR。使用来源 commit、成功 Run/attempt、依赖锁、公开发行输入和工作流 hash、工具链记录、单一平台、OCI manifest/config/layer digest 及文件校验和共同核验；许可门禁也适用于候选二进制上传。只公开阶段、退出码、汇总覆盖率和允许清单错误类别；源码、测试数据、任意错误文本、第三方测试摘要及秘密不得公开。精确合同归 [Client](client.md#verified-release-candidate)。
- **恢复与归档**：缺失、过期、不匹配或未通过候选不能发布；明确重新验收所需步骤，不在发布中偷偷重建。匹配的已发布结果只验真，部分发布仅补缺失且校验一致的资产，禁止覆盖异内容 Tag、镜像或资产。官网归档使用定向轻量检查，不因仅归档网站而重建产品。旧 Tag 保留旧工作流；新流程回退须恢复一致的模板和工具，不混用旧候选或改写历史。
- **权限与验收**：继续私库唯一维护、只读源码 Deploy Key、同步身份与公开 main 信任边界；不为本变更扩大持久凭证或生产权限。仓库管理接口 403 属独立阻塞，不换接口绕过。公开贡献限制需核实平台能力及真实授权结果，不以配置文本代替设置成功。实现、对抗性完整性/恢复检查、真实 Linux 候选验证与父线程 Review 分别记录于 Phase 30；未执行的门禁保持未完成。

<a id="d124-mcp-resilience"></a>

### D124 MCP 业务结果与持久 OAuth 恢复（2026-11-04）

- **依据与决定**：用户要求参考 Nexum 优化对外 MCP 健壮性，并明确选择统一成功/失败格式、活跃滚动授权及签名客户端刷新容错。全部工具使用 code/data/message/retryable envelope，普通业务失败不设置 isError；统一入口和流 producer 分别捕获异常。替代 D93/D102 及既有 MCP 中的旧错误 wire 表达，Kernel/HTTP API/SDK 公共错误码和写入非事务边界不变。
- **生命周期**：以独立 SQLite 保存 OAuth 授权与摘要，普通重启不再失效；按同日用户追加决定改为 24 小时 Access、23 小时 59 分钟刷新提示，已签发 Token 保留原到期时间，Refresh 继续滚动 30 天。新增 offline_access、private_key_jwt 与撤销端点；已验证客户端短时幂等刷新，公开客户端保持严格轮换。替代 D95 的内存授权与重启失效约束，不新增账号、外部身份服务、任意 CIMD/DCR 或连接管理页面。
- **失败与取舍**：临时认证后端失败用 503，凭证明确失效才用 invalid_token；请求执行结束后保留 2 秒写响应余量。持久化增加独立认证状态及一个成熟 JWT 验证依赖，换取跨重启授权与安全刷新恢复；首次升级旧内存凭证需重连，commit 后响应丢失且立即重启仍不能恢复内存幂等回执。任何中断写入需核对真实 State，不自动重放或承诺回滚。
- **职责与验证**：运行行为唯一真源为 [MCP](mcp.md#mcp-对外健壮性合同)，运行文件归 [Runtime](runtime.md#持久-mcp-oauth-授权)，阶段交付与实际证据归 [Phase 34](../development/phases/34-mcp-resilience.md)。本次格式切换同步内置 Web、脚本与文档，不增加旧格式兼容层；本地、隔离 Docker、远程 CI、真实 Host、提交、发布和部署分别取证。

<a id="d125-unified-eight-skill-plugin"></a>

## D125：统一仓库管理八项专业 Skill（2026-11-05）

- **用户决定**：将本体设计、落地、审核，知识整理、审核、检索，VLog 和 Doctor 的已确认新设计统一整理到 KG OS 项目，以一个 Plugin、同一发行版本管理，并清理项目中的旧技能。
- **当前职责**：八项入口及边界由 [MCP / Skill owner](mcp.md#kgos-official-skills) 维护，替代 D115/D117 的四技能现行清单。检索、只读审核、设计和获准实施不混为一条固定流程；审核不自动进入修改，设计稿不构成写入授权。
- **版本与发布**：继续使用产品与 Plugin Manifest 的统一版本，源码 Skill 不维护独立版本，分发时注入同一 metadata.version。源插件曾使用的独立版本只属导入前来源，不成为八条并行版本线。源码合并和 main 的公开资料同步不等于正式 Tag、Release、运行服务升级或私人 Plugin 安装。
- **清理与追溯**：移除旧 knowledge/ontology/vlog standards 可调用目录，Doctor 替换为新设计；旧设计和发布证据保留历史含义，必要引擎测试数据标记为历史夹具，不继续分发旧技能。用户账户内已安装的插件、共享 MCP 连接和知识库不在本次删除范围。
- **边界**：仅调整技能、必要引用、打包与检查，保留底层 Kernel、MCP、权限与数据库接口。新的源码结果与实际宿主选择、加载、工具行为验收分别取证；未执行的测试不得标为通过。

<a id="d126-sqlite-observability-workbench"></a>

### D126 KG OS 独立 SQLite 诊断存储与 Web 运行观测（2026-11-07）

- **用户决定**：采用已确认的运行观测页面，顶部概览、中部资源/请求趋势（含慢请求线）、底部「最近请求」树与右侧「执行日志」联动；链路追踪直接由可展开请求树表达，不新增独立链路、慢请求或 Tool 排行卡片。入口位于「设置」上方，保留左侧知识世界。
- **存储选择**：以 `<workspace>/.kgos/logs/observability.sqlite` 作为唯一**完整结构化诊断持久化来源**，保存受控日志、Request/Operation/Span、资源/趋势聚合与系统事件；取消持续写入 `kgosd.log*` JSONL 文件，也不向 Docker stderr 复制完整日志。仅为启动失败、诊断库不可用等保留受控的应急 stderr 与现有内部 CLI 启动记录。旧 JSONL 文件不自动删除、导入或覆盖。
- **链路技术选型（2026-11-07 补充确认）**：Phase 35 **使用 OpenTelemetry Go API/Trace SDK** 管理 Span 生命周期、Context 传播、`trace_id` / `span_id` 及父子关系，不再自建平行的 Span 引擎；原 `request_id` / `operation_id` 继续由 KG OS 可信生成并关联 `slog`，由有界自定义 SpanExporter 将安全投影写入本地 SQLite。只引入单进程 Go Trace SDK 能力，**不**部署 Collector、OTLP/Jaeger/Tempo、独立服务，也不强制引入 OTel Logs/Metrics SDK。
- **性能与故障**：复用现有 Go `slog` 和 `go-sqlite3`，OTel 完成的 Span 使用有界 BatchSpanProcessor，开始事件另以非阻塞方式尽力留存；SQLite 使用 WAL、有界异步队列、单写入执行者、受限查询与过期淘汰；观测库不接入 `kgos.db`、Knowledge/Commit、OAuth/Web Session、备份或 Lithograph 内部。诊断不可用不得阻断业务或伪造写入结果；内存压力/OOM 后可能丢失尚未落盘记录，OOM 原因必须由可信宿主证据确认。
- **读取与权限**：原 `POST /api/v1/system/diagnostics` 摘要接口保持兼容；新增需现有 Instance/Web 鉴权、Boot Guard 及有界分页的观测只读 API。只暴露安全白名单事件投影，不开放原始日志、任意文件或查询正文；MCP OAuth Token 不获得普通管理 API 权限。可观测性记录不是审计账本。
- **与旧决定关系**：本决定**定向替代 D97 中的 JSON Lines/轮转作为现行正式持久化、全量 Docker stderr、「不新增诊断数据库、无 Web 查询」及「本阶段不引入 OpenTelemetry」的限制**；D97 的真实业务结果、Request ID、日志白名单、认证隔离、不改变事务结果和 Phase 19 历史验收均保持有效。
- **唯一真源和状态**：[Observability](observability.md#运行观测数据与查询d126phase-35-目标) 拥有采集、关联、SQLite 和查询合同，[Runtime logs](runtime.md#logs) 拥有目录与生命周期，[Web](web.md#运行观测工作台d126phase-35-目标) 拥有交互；[Phase 35](../development/phases/35-observability-workbench.md) 为新开发/验收计划。设计已写入不等于代码实现、镜像发布或生产部署。

<a id="d127-host-neutral-mcp-oauth"></a>

### D127 通用 MCP OAuth 客户端身份与授权（2026-11-07）

> 2026-11-30：[D129](#d129-oauth-long-lived-recovery) 定向替换本决定的 Access/Refresh 生命周期与 D124 的刷新重试窗口，其余协议及迁移边界保持有效。

- **问题与用户决定**：实际接入 Muse 时，KG OS 当前的 ChatGPT 专属 Client ID 和回调允许列表阻碍标准 MCP OAuth 客户端授权，跳过授权又会被正常的 MCP Bearer 校验拒绝。用户要求参考 Nexum 设计与源码，将 KG OS 升级为 **Host-neutral MCP OAuth**；先写设计与新的开发计划并审查，不在本轮实现代码。
- **对外协议一致**：用户进一步确认 KG OS 与 Nexum 的**外部 MCP OAuth 协议及生命周期可以直接保持一致**，差别主要是服务端用户身份与业务授权映射。Discovery、CIMD、DCR、PKCE、Token/Refresh、Bearer 错误及 Host 恢复行为以 Nexum 实际代码和 MCP/OAuth 规范为目标基线；不为 KG OS 引入厂商白名单、专用 OAuth 方言或额外的客户端操作流程。
- **身份与注册**：按 MCP 2026-07-28，Client ID Metadata Document（CIMD）优先，RFC 7591 Dynamic Client Registration（DCR）兼容。CIMD 接受经严格 HTTPS 文档、精确 Client ID/redirect 验证的公开客户端；DCR 在 `/oauth/register` 注册受限公共客户端，HTTPS/本机 Loopback 回调精确匹配，**兼容可选 `application_type=web/native`，但不强制提供且不以其放宽或收紧 Loopback 校验**。不使用 Client Secret、静态手工 Host 配置或自动同意；DCR 名称不等于经认证的品牌。
- **权限、Scope 与有效期**：继续使用 KG OS Instance 根身份、Web 登录/CSRF、OAuth Code/PKCE、`iss`/resource 绑定与 MCP/API Token 隔离；Scope 改为 Nexum 一致的 **`mcp` / `mcp offline_access`**，代表完整的 KG OS MCP 读写而非 Agent 权限。**新签发 Access Token 硬有效期 15 分钟、`expires_in=840` 秒**，新 Code 有效期 5 分钟，Refresh 滚动 30 天；仅请求 `mcp` 也可签发 Refresh，不因 Refresh 扩大 Scope。旧 `kgos:access` / 24 小时参数不再是新连接的目标。签名客户端重试、公共客户端轮换和明确授权仍有效；不引入多用户/Agent/领域权限体系。
- **安全、存储与升级**：新增公开 IP 绑定且无重定向的安全 CIMD/JWKS Fetch、注册抗滥用与 Web 回调风险展示；复用原独立 `.kgos/mcp-oauth.db`、Family/Code/Token、撤销及错误分类，新增 DCR Client 记录与事务化 schema v1→v2。新的 OAuth `resource` 绑定真实 `<issuer><MCP Path>` Endpoint（默认 `/mcp`，支持现有自定义路径），旧数据库只迁移元数据绑定，原 Family/Token 的旧 Origin audience 和过期时间保持不变，仅保留旧 Access 到期前的读取兼容。旧 Access 按原有效期自然到期，不签发新的旧 Scope Token；旧 Refresh 不自动变更 Scope，原 Host 需要标准 OAuth 重新授权一次，协议恢复必须实测。损坏/失败 fail closed，不清空数据库；旧二进制不保证直接回读新 schema。
- **边界、替代与取舍**：本决定定向替换 [D95](#d95-unified-mcp-web-authorization)、[D124](#d124-mcp-resilience) 的 ChatGPT 专属客户端校验以及 `kgos:access`/24 小时 Access **未来发行合同**，不改写 Phase 17/34 历史验收及不冲突的存储/故障恢复。统一协议让标准 Host 能连接两个产品；代价是旧连接必须一次性重新授权，并需为匿名 DCR、公开元数据 Fetch 承担存储与 SSRF 防护。不移植 Nexum 用户、Agent Grant、套餐或外部登录服务。
- **真源和阶段**：协议、Web 最小接口及安全/迁移合同由 [MCP](mcp.md#host-neutral-mcp-oauth) 唯一维护，工作项与真实 Host 验收由 [Phase 36](../development/phases/36-host-neutral-mcp-oauth.md) 负责。Phase 36 与 [Phase 35](../development/phases/35-observability-workbench.md) 允许并行，不把设计写入等同于已实现、已通过真实 Muse 测试或已发行。

<a id="d128-oauth-metadata-no-ssrf-ip-filter"></a>

### D128 MCP OAuth 元数据出站不再过滤 SSRF 目的 IP（2026-11-08）

- **原因与决定**：KG OS Prod v0.3.18 使用 ChatGPT CIMD 时，运行网络可把 `chatgpt.com` DNS 解析为保留网段 Fake-IP，原 D127 的公网 IP 过滤拒绝正常的 OAuth 元数据验证。用户明确决定移除 MCP OAuth CIMD/JWKS 的 SSRF 目的地址限制，不再按目标 DNS/IP 属于公有、私有、回环或保留网段拒绝请求。
- **保留边界**：只接受有效 HTTPS URI，继续验证 TLS/代理证书、Client ID 文档身份、redirect 精确匹配、JWKS 签名及 OAuth Code/PKCE/Scope/Resource；不跟随重定向，维持超时、响应大小、并发与有界缓存。此调整不取消 DCR 回调规则、注册来源限流、Instance 身份或 MCP/API 权限。
- **取舍与风险**：放弃 IP 类别过滤意味着恶意客户端能够让服务端尝试访问可路由的内网 HTTPS 地址，存在 SSRF/内部网络探测风险；不在 KG OS 加例外白名单或以 Host 名称特判替代过滤。生产服务器网络隔离由部署者负责。此决定**只定向替换 D127 对 CIMD/JWKS 出站 DNS/IP 公网校验及相关阻断验收的要求**，不改写历史发布/验收事实；当前行为由 [MCP](mcp.md#host-neutral-mcp-oauth) 维护，实施与验收由 [Phase 36](../development/phases/36-host-neutral-mcp-oauth.md) 维护。

<a id="d129-oauth-long-lived-recovery"></a>

### D129 MCP OAuth 长效授权与刷新恢复（2026-11-30）

- **依据**：生产 FRP 日志出现连接超时及重连，OAuth 日志出现 `invalid_grant/replay` 和 `revoked`；完整客户端请求归属及因果关系尚未证实。用户明确选择延长凭证生命周期和安全重试窗口，减少长期连接的刷新频率并提高对短暂网络故障的容错能力。
- **决定**：以 [MCP 长期连接与刷新恢复](mcp.md#oauth-长期连接与刷新恢复) 为唯一行为真源。定向替换 D127 的 Access/Refresh 参数以及 D124 的两个重试窗口；不要求 Nexum 同步采用 KG OS 时间参数。保留原有签名时效、身份/Scope/Resource 绑定、轮换、撤销、公开客户端严格一次性消费及容量保护。
- **取舍**：更长的 Bearer 生命周期增加泄露后的潜在使用时间，较长的内存回执保留时间增加占用；用户接受长效授权取舍。回执仅在原固定窗口内返回当前且未撤销的同一代凭证，提示时间扣除已过去时间，不把重复请求变成延期或重新签发。无需持久化原始凭证、迁移数据库、放宽 JWT 时效或增加配置层。
- **验收**：沿用 [Phase 36](../development/phases/36-host-neutral-mcp-oauth.md)，使用可控时钟验证首次签发、滚动续期、准确过期、旧凭证原期限、签名重试窗口边界、撤销/并发及拒绝公开客户端重放；真实网络/Host 恢复及发行部署分别验收。
