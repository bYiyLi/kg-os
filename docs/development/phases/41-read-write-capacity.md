# Phase 41 · 读写优化与 1 GiB 容量验收

<!-- cspell:words dbHits P95 P99 GOMEMLIMIT gcmem -->

状态为 `in_progress`。用户于 2026-12-01 批准实施。源码基线 `9b3320419c956498c9485658e045abfb7632c7e2`，产品版本 `0.3.24`。

## 目标与输入

修正空页合同、架构说明与提示词路径，减少 Object 批读和 Evolution 投影的重复查询，精简纯 Knowledge Patch 规划，补全 Web 搜索资源计量。在 OpenClaw 的隔离 Linux amd64 容器中，固定 1 GiB、无 swap，逐档验证 1 万节点／5 万关系、10 万／50 万、100 万／500 万。

设计输入来自 [Object](../../design/object.md#object-公共调用合同)、[Evolution](../../design/evolution.md#evolution-公共调用合同)、[Implementation](../../design/implementation.md)、[上下文职责](../../design/mcp.md#ai-facing-context-contract)及 [Web 搜索](../../design/web.md#搜索与局部探索合同)。现有公开接口、身份、严格 Head 与原子事务为验收依据。

## Feature 与 Acceptance

| Feature | 验收 |
| --- | --- |
| F41-01 公共合同与文档 | 空 Overview、Domain、Diff 返回数组；真实 MCP/SDK 可直接读取 length；架构图与当前服务入口一致 |
| F41-02 渐进加载 | Review 文档路径与版本字段分别正确；非默认 Branch 示例实际读取目标 State；普通搜索按需读取 procedure 参考；独立模型 A/B 记录实际调用、任务结果与可观测 Token |
| F41-03 批读与历史 | 1/4/24/100 Ref 顺序、原子失败和预算保持；PROFILE 核实定位成本；Ontology scope 的 Knowledge 回读为零；History 相邻快照复用；新旧游标均可用且稳定翻页 |
| F41-04 Knowledge Patch | 完整基线校验、expectedHead、Knowledge staged 回读和回滚通过；模型规模变化下对比规划分配与执行耗时 |
| F41-05 Web | 候选、关联补充和自动连边共用累计预算；空词与非空词、最后一步超限、取消及手动重试有定向验证 |
| F41-06 容量 | 真实公开 Graph 造数、节点/关系计数、各操作延迟及样本数、扫描量、内存/磁盘/WAL、取消与恢复；重复隔离运行；记录最高通过规模和首次失败规模 |

## 验证与 Review

先完成各模块定向测试，再执行仓库 `pnpm validate`。OpenClaw 使用独立镜像与临时 Volume；业务数据只写入这些测试实例。容量测试以操作分别记录结果，预期同 Branch stale 冲突单独计数。先以当前基线镜像运行，再对优化源码运行同组负载。失败后检查真实 Head 和资源状态，保留原始证据，按诊断决定可安全恢复的步骤。

检查实际 Git diff、公共错误和失败路径、示例与生成真源一致性、Markdown 链接。远端精确 SHA CI、Git Commit/Push 与发行按各自授权取证。

## 实施证据

本地实现与验证已取得下述证据。容量验收继续按操作与实际数据规模记录。

### 本地实现与验证

- Object 读取使用独立 `OPTIONAL MATCH`。真实 native 夹具中，1/4/24/100 个 Node 的读取均为 3 次 `lithograph.execute`。24 Node 的 PROFILE 为 48 dbHits，24 Relationship 为 72 dbHits。试验中的 UNWIND 和 UNION ALL 在锁定的 Lithograph v0.3.7 上产生全图扫描，最终实现采用经 PROFILE 验证的独立匹配。
- 同一 Ontology、4/24 个 Knowledge Node 发生变化时，Ontology Diff 均为 26 次底层执行，Knowledge 回读为零。原评审的 24 对象样本为 147 次。新旧游标在 24 个长正文对象上继续分页结果一致。
- 真实 MCP → QuickJS SDK 回归验证空 Overview、Domain、Diff 的 Array.isArray/length，以及非空总览、Domain 和 Diff 的最终页、完整计数与去重。
- 子串搜索 native PROFILE 在 50/500 节点上，高命中与零命中均扫描 100/1000 dbHits；同组 Graph View 将候选限定到十分之一后为 10/100 dbHits。公共 Graph JSON 未暴露 native summary，容量报告保留此统计缺项。
- 完整 `pnpm validate` 使用 Node 24.15.0、pnpm 10.34.5、Go 1.27.4，真实 exit 0。Go Race 通过，总语句覆盖 90.1%；Vitest 96 文件、935 测试通过，Web branch coverage 90.13%；Playwright 85/85；依赖安全门禁通过，审计仍有 4 low / 14 moderate。此后新增 MCP 空页和搜索 PROFILE 回归分别通过定向 native 测试，移除批读路径退役 helper 后对应测试也通过。

### 纯 Knowledge Patch 对照

Mac Apple M2 / Darwin arm64 / Go 1.27.4，每档 3 次，模型每个 Definition 具有 9 个 Property。fixture 创建排除在计时之外。使用同一测试与 Go overlay，仅将 patch_execute.go 替换为基线版本作对照。

| Definition | 基线 Go B/op | 优化 Go B/op | 基线 allocs/op | 优化 allocs/op | 基线／优化 ms/op |
| --- | ---: | ---: | ---: | ---: | ---: |
| 50 | 5,921,408 | 4,051,178 | 58,044 | 35,195 | 257.8 / 267.7 |
| 100 | 11,616,264 | 7,838,618 | 117,818 | 68,097 | 513.1 / 490.3 |

Go 分配 bytes 减少 31.6%–32.5%，分配次数减少 39.4%–42.2%。耗时变化在本次小样本中约 ±5%；完整基线校验与 native 成本仍在。Go B/op 与容器内存分别取证。额外尝试的 500 Definition fixture 创建超过 10 分钟，未取得完成数据；采样指向 native 写层 Schema 校验，最终正式对照采用 50/100 档。

### 独立模型行为

固定 codex-cli 0.159.2、gpt-6.1-terra、reasoning none，使用只读文档 stdio MCP。四任务各重复两次，改前/改后共 16 次，全部正常完成，工具错误为零。图脚本通过另行真实 MCP 集成测试验证。

普通搜索任务的文档调用由 4/3 次降为 2/2 次；文档响应由 20,677/19,407 bytes 变为 7,021/16,631 bytes。改后其中一次仍补读 procedure 总表。确需关系过程签名的任务，两版均两次实际读取总表；该任务的文档量和 Token 没有稳定下降。Review 版本字段与已知 Ref 任务两版都成功，改前模型在这些样本中自行理解了字段。CLI input_tokens 包含多次调用累计及缓存输入，逐次原值保存在 `.cache/capacity/prompt-ab-summary.json`，不据此给出普遍 Token 降幅。

### OpenClaw 容量证据

Linux amd64，容器 `memory.max=1073741824`、`memory.swap.max=0`。基线从干净 `9b33204` 源码快照构建，优化版来自本轮 dirty 工作区，均使用正式 Dockerfile。模型具有业务唯一键、全文索引，每百分之一节点增加小 Domain Label 和约 4 KiB 长正文。记录保存在 `.cache/capacity/`；运行方法见[容量测试](../../guide/capacity-testing.md)。

一万业务节点、零业务关系的独立读写夹具，双方各 10 次样本。两轮在同一宿主存在运行重叠，表中为受宿主并行负载影响的小样本观测。基线 History 首页三次超时后按失败策略停止该项，其他操作继续；优化版全部 10 次成功。

| 操作 | 基线 P95 | 优化 P95 |
| --- | ---: | ---: |
| 24 Ref 批读 | 1,075 ms | 91 ms |
| 100 Ref 批读 | 7,174 ms | 107 ms |
| 同 State Diff | 1,624 ms | 787 ms |
| History 首 10 项 | 3 次约 15 秒脚本超时 | 3,172 ms，10/10 成功 |
| 单对象 Patch | 1,075 ms | 1,241 ms |

此组证据支持读路径收益；Patch 延迟没有改善。样本数为 10，P99 在这些数据中等于最大值；正式默认 100 次与更大图的延迟分布尚未取得。报告同时记录首样本与后续样本，重启不能证明 OS page cache 冷读。

| 容量负载 | 实际结果 |
| --- | --- |
| 一万节点、零关系的存储与在线操作 | 优化版通过批读、搜索、Patch、历史、并发、取消及恢复；基线因 History 超时为 partial |
| 十万节点、每事务 1,000 节点 | 优化重复在确认 26,000 节点后 OOM，基线在 27,000 后 OOM；ExitCode 137、OOMKilled=true；重启回读相同已提交数量 |
| 十万节点、每事务 5,000 节点 | 优化两轮均在确认 35,000 后 OOM；重复轮重启约 1.11 秒，回读 35,000 节点／零关系 |
| 一万节点上的关系写诊断 | 单次 1/10/25 条关系事务成功，优化约 683/5,177/13,701 ms；100 条触发脚本期限；基线同量级 |
| 一万节点／五万关系完整稠密图 | 未完成导入与完整验收 |
| 十万节点／五十万关系、百万节点／五百万关系 | 前置规模出现 OOM，尚无通过证据 |

去掉全文索引的独立写入诊断仍为同量级，无法将关系写成本归因于全文维护。OOM 触发规模随批次/提交数量变化，26,000 或 35,000 均只代表本次夹具的确认数量，尚未确定固定容量上限。读取成功、节点存储通过与稠密图验收分别记录。语义检索 Provider 未配置，保留未测状态。

REST Graph Execute / REST Head 诊断绕过沙箱执行同组 1,000 节点造数循环，仍在确认 28,000 节点后 OOM，重启约 1.60 秒后实际回读 28,000 节点／零关系。该证据排除了仅由 MCP 脚本入口造成的解释，native、缓存和内存回收各自的贡献仍未分离。

最终优化镜像 `kgos-capacity-optimized:final` 由正式 Dockerfile 构建，OCI Manifest digest 为 `sha256:06358ba3112e715d9dcb7dcf68015fa7217fe1e1a0d2a96099cf9e0bd62dc9ad`。使用现有 host-network 参数、独立端口 48371、1 GiB/无 swap/临时 Volume，真实 31/31 SDK Smoke、OAuth 重启/刷新/撤销与持久化通过，容器和临时卷清理成功。默认 bridge 首次因宿主 docker0 缺失而未启动测试容器，采用脚本现有网络入口完成后续验证。最终 Go 检查与全包覆盖率重跑通过，总覆盖率仍为 90.1%。

尚缺一万节点／五万关系完整稠密档、更高档通过证据、正式 100 次完整在线延迟分布、物理冷盘读取和真实 Provider 语义检索。OOM 的细分内存贡献未完成定位。精确最终源码的远端 CI、提交、推送及发行均未执行，Phase 保持 `in_progress`。

### 收尾诊断与复核

补做的单独 Patch 对照按基线 → 最终优化版串行运行，一万节点同组 fixture，各 100 次，全部成功且 OOM 为零。基线 median/P95/P99 为 1016.51/1061.30/1076.58 ms；优化版为 1020.15/1060.65/1084.29 ms。较早 10 次样本的 P95 升高未在这组对照中重现，端到端写延迟也未显示收益。

最终镜像增加临时 `GOMEMLIMIT=384MiB` 的诊断仍在确认 25,000 节点后 OOM，恢复回读相同已提交数量。没有取得调整该 Go 软限制可通过十万档的证据。报告 `capacity-optimized-gcmem384-100k.json` 明确记录该环境；正式镜像默认配置沿用源配置。

最终报告、构建和 Smoke 日志均已取回 `.cache/capacity/`。OpenClaw 已核对本次测试容器和临时 Volume 均清理，测试镜像保留供复核。源码核心读、Evolution、Patch 和 Web 文件内容哈希经本地／远程核对。
