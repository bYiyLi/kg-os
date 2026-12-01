# Phase 40：AI-facing Documentation & Context Optimization

<!-- cspell:words mcpserver tiktoken -->

**状态：in_progress。** 独立于 Phase 39 的内部 Ontology Overview 性能优化。

## 目标与边界

以 [MCP 上下文职责](../../design/mcp.md#ai-facing-context-contract) 为设计输入，减少 AI 调用前及按需阅读中的重复信息，保留必要的技术语义和专业决策。以当前真实源码、MCP 工具清单、SDK 文档和八 Skill 为基准。

不改变五个 AI-facing Tool 与一个 app-only Tool、SDK 接口与方法清单、Ontology Overview 全 Branch/冻结分页合同、MCP 文本与结构化结果的兼容表示、Knowledge/State/授权/恢复语义；不新增 JavaScript 返回策略限制、工具、配置或依赖。不修改历史发行快照。

## Feature 与 Acceptance

| Feature | 工作内容 | 验收 |
| --- | --- | --- |
| P40-01 基线 | 真实 MCP Tool List、生成文档、官方引导与 Skill 体积 | 记录同一统计口径的改动前后 bytes；可用时固定 Tokenizer 与编码测量，不把 bytes 当 Token |
| P40-02 SDK Docs | 生成器消除同页重复的字段和签名说明，明确 Method/Type/Guide 职责 | 31 方法、76 类型、134 页、稳定路径、签名、字段说明、约束、示例、链接及版本完整；生成与 check 一致 |
| P40-03 MCP | 审核 Server Instructions、Tool Description、输入/输出 Schema 说明 | 真实 tools/list 与无 Skill MCP 客户端验证通过；公共字段、类型、权限、返回和失败行为不变；保留决策关键说明 |
| P40-04 Guidance | 保留六项强制行为与八 Skill 路由，消除重复 | 当前官方资产与可编辑 INSTALL 完整正文一致；历史冻结包不改；授权、检索、验证和恢复反例不丢失 |
| P40-05 Skill | 按职责、必要性和加载时机审核八个入口及相关资源 | 保留选择/专业判断/权限/完成边界；精确条件路由，资源可达，定向诊断不加载无关专业正文 |
| P40-06 Review | 文档、契约与 Skill 场景测试、完整质量门禁、真实宿主 A/B | 检查实际 diff 和本地测试；真实模型选择、执行及实际 Token/调用成本独立验证，未取得证据不得宣称改善；远端精确 SHA CI 按交付授权取证 |

## 验证与完成

本地采用 pnpm generate:docs / check:docs、现有真实 MCP 协议及 SDK/Skill 测试、安装资源与知识质量合同测试、Markdown/格式及 git diff --check；遵守仓库完整 pnpm validate 门禁。真实模型 A/B 固定任务、宿主、模型、输入和评价标准，不把静态检查替代实际行为。独立模型执行及发布、部署、Commit、Push 仍按实际授权与宿主权限处理。

## 当前证据

2026-12-01，Yi Mac / darwin-arm64，源码基线 6b69300 上有独立在途工作。修改前实际 TestDocsViaRealMCPProtocolNoSkill 通过；MCP tools/list 序列化 JSON 9,487 bytes（六工具，Input Schema 2,338 bytes、Output Schema 3,241 bytes，均按各 Schema JSON 长度求和）。SDK 109 页 118,482 bytes，其中类型目录及 76 个类型页共 78,458 bytes；Guide 7 页 39,699 bytes、Cypher 17 页 70,453 bytes。全局引导资产 4,146 bytes。当前 Python 环境未发现可用 tiktoken，不新增项目依赖。正式知识库连接未在本会话暴露；不切换到其它实例。

### 本轮实现与复核

- 已修改生成器及其生成物；109 个 SDK 页面中 138 个 TS/JS 代码块、12 个方法级 Constraints 段和全部具体类型路径与修改前逐项一致，31 方法、76 类型、134 页完整保留。未修改 SDK 源接口、Guide/Cypher 内容或历史安装快照。
- 实际 MCP 清单前后均执行无 Skill 客户端协议测试。完整清单 9,487 → 9,373 bytes（减少 1.2%）；以同一 JSON 序列化口径复算各 Schema，Input 2,328 → 2,137 bytes，Output 3,241 → 3,654 bytes。Input 初次统计为 Go JSON 编码长度 2,338 bytes，不能混用两种口径。Output 增量用于影响分页与版本判断的必要说明；递归忽略 description 后完整 Tool List 结构一致。复审已删除无决策价值的输出描述。
- SDK 118,482 → 68,234 bytes（减少 42.4%），类型目录/文档 78,458 → 37,293 bytes（减少 52.5%）；Global Guidance 4,146 → 3,163 bytes（减少 23.7%）；八 Skill 入口 48,267 → 42,271 bytes（减少 12.4%）。Doctor 入口 8,221 → 5,997 bytes，D6 细节条件加载资源 2,121 bytes；含新增资源的八 Skill 入口及该资源合计 44,392 bytes。未用文件体积推断实际模型 Token。
- 已核对引导词六项强制行为、同版 INSTALL 与冻结发行边界；保留全 Branch 发现、State pin、实际证据、具体授权、写后验证和不确定结果恢复。Doctor D6 仅在全面或定向 D6 检查加载；同步 Doctor 可达资源合同和分发白名单测试。
- Yi Mac 锁定 Node 24.15.0、pnpm 10.34.5、Go 1.27.4：文档生成/check 通过；`go test -tags=sqlite_fts5 -count=1 ./internal/mcpserver ./internal/kernel` 通过；Skill/分发/MCP Result 三个 Node 测试文件共 24/24 通过；最后一次 Tool List 对照的实际协议测试通过。全仓校验首次运行通过安装、依赖、类型、文档、ESLint、Prettier、依赖关系、仓库及 Markdown 检查，在新 Phase 文档的 tiktoken 专有名词拼写检查处失败；已补充文件级词典声明，485 个文件拼写检查通过。
- 未执行独立真实模型/宿主 A/B，不声称模型行为或实际上下文 Token 改善；未提交、推送、发布或部署。Phase 39 在途工作保留。

### 最终本地验收（2026-12-01 后续复验）

- 在锁定 Node 24.15.0、pnpm 10.34.5、Go 1.27.4、Rust 工具链的 Yi Mac 上，完整 `pnpm validate` **退出码 0**。安装/依赖、TypeScript、全仓 Lint、SDK 文档生成、秘密扫描、Web/MCP UI/原生构建、全仓 Go 测试、Go Race、Go 覆盖率门禁、Go 安全检查、Vitest coverage suite、MCP Contract **4/4**、TS Type Coverage **99.79%**、重复代码 **0 clones**、Knip、Playwright **85/85**、三语言许可证、npm 安全审计及 `check:diff` 均通过。
- 全仓 Go Race 与覆盖率同时覆盖 Observability Panic 事件测试和 Phase 39 Snapshot 回归。全仓安全审计修复了 MCP Client 传递的 Critical `cross-spawn`：通过 pnpm override 升至 **7.1.0** 并同步 lockfile；生产依赖审计无已知漏洞，全量依赖审计剩余 **4 low / 14 moderate**，无 high/critical。
- 为完成全仓门禁额外修复的独立问题已分别记录在 Phase 35（Panic 事件测试合同）和 Phase 39（合法 Snapshot 夹具、序列化预算去重）；依赖安全 override 是独立质量门禁修复，不改变 KG OS SDK 或 MCP 产品合同。
- Phase 40 的功能实现及本地完整质量门禁已通过；真实模型/宿主 A/B 与真实 Token 对照仍未执行，因此 Phase 40 仍为 `in_progress`。未提交、推送、发布或部署。
