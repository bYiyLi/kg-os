# 1 GiB 容量测试

容量入口在 Linux amd64 原生主机上运行，通过 Docker 创建随机命名的临时容器和 Volume。容器使用 1 GiB 内存、无 swap；初始化、造数、验收和 SIGKILL 重启均限定在这份临时数据中。Mac 使用 SSH 触发远程命令，源码同步与镜像构建按[远程开发环境](dev-environment.md)执行。

## 准备

使用待测源码构建独立测试镜像，安装该源码锁定的 Node/pnpm 依赖。记录源码 Commit、dirty 状态和镜像身份。测试自动保存镜像 ID、镜像 Manifest、CPU 数、内核、磁盘余量、每批确认的前后 Commit 和资源检查点。

在 OpenClaw 专用源码目录中执行最低档位。

```sh
KGOS_CAPACITY_IMAGE=kgos-capacity-optimized:local \
KGOS_CAPACITY_NODES=10000 \
KGOS_CAPACITY_REPORT=/data/apps/KgosDev/validation/capacity-10k.json \
  pnpm test:docker:capacity
```

`KGOS_CAPACITY_IMAGE` 必填。`KGOS_CAPACITY_NODES` 接受 10000、100000、1000000。默认 `KGOS_CAPACITY_MODE=dense-graph`，目标业务关系数量为节点数的五倍；`nodes-only` 独立测量零关系图的节点存储及读取能力。`KGOS_CAPACITY_BATCH` 默认 1000，范围 100–5000；关系批次使用独立的 `KGOS_CAPACITY_RELATIONSHIP_BATCH`，默认 25，范围 1–100。`KGOS_CAPACITY_SAMPLES` 默认 100，范围 10–1000。先以 10 次样本验证测试入口，再使用默认样本数取得正式延迟分布。P95/P99 必须与实际样本数一起阅读。

`KGOS_CAPACITY_CHECKS` 默认 `all`。选择 `storage` 时只做造数、计数及重启；选择 `writes` 时额外比较 1/10/25 条关系写事务。`KGOS_CAPACITY_FULLTEXT=off` 允许在独立诊断 fixture 中移除全文声明，对比同一写入负载的开销；正式默认 fixture 保留全文索引。

## 逐档运行

每档创建独立数据卷。高档位要求提供前一档的真实报告，并使用其中的数据库与 WAL 峰值估算下一档磁盘增长和恢复空间。稠密图模式要求前一档完整图计数已通过；节点模式要求前一档节点计数与重启已通过。

```sh
KGOS_CAPACITY_IMAGE=kgos-capacity-optimized:local \
KGOS_CAPACITY_NODES=100000 \
KGOS_CAPACITY_PREVIOUS_REPORT=/data/apps/KgosDev/validation/capacity-10k.json \
KGOS_CAPACITY_REPORT=/data/apps/KgosDev/validation/capacity-100k.json \
  pnpm test:docker:capacity
```

百万节点档使用 `KGOS_CAPACITY_NODES=1000000` 和十万节点报告。保留同机、同资源限制、同样本数的优化前后报告。独立重复正式档位，以核对数据和时延的可复现性。

## 负载与报告

造数采用公开 Graph 接口，业务键使用唯一约束。整数键和关系序号决定端点，其中每十条关系有一条连向同一热点节点；每百分之一节点具有额外 Domain Label 和长文本属性。导入结束后核对全部业务节点、业务关系及确定性端点。批次超时或结果未知时终止该次导入，报告最后确认 Commit 及可读取的实际数量。

`all` 检查先在完成节点导入的零关系图上运行 1/4/24/100 个 Ref 批读、全局和小 Domain 的高命中/零命中子串搜索、全文搜索、Patch、Diff/History、独立 Branch 并发和同 Branch Head 竞争，以及长读取的客户端取消。报告通过 `onlineDataset` 固定这一测量口径，线上探针使用独立 Label。稠密模式完成造边和计数后，再在完整图上运行同组线上与工作流检查，分别保留 `nodeDataset` / `nodeOperations` 和 `denseDataset` / `denseOperations`，然后重启校验。固定合成输入允许公开保留测量结果。

公共 `graph.query` 的响应只提供列和行，省略底层 PROFILE summary。脚本会执行 PROFILE 语句并明确记录扫描统计不可用；完整执行计划和 dbHits 需要 native Host 的独立测试证据。

默认 fixture 的 Embedding Provider 地址为不可达的保留示例域名，语义检索记录为 `not_configured`。语义索引和 Provider 网络延迟的验收需要另行配置获准使用的真实 Provider。取消用例记录客户端 Abort、后续读取恢复和 Head；底层中断行为仍须结合 native cancellation 测试判断。

每次报告包含成功样本数及其 P50/P95/P99、全部 attempts 耗时分布、失败样本、导入耗时、cgroup 内存峰值/OOM/CPU、进程 RSS，以及数据库与 WAL 大小。SIGKILL 恢复核对持久 Head 和 fixture 数量，同时记录当前 Snapshot 的公共节点总数及重启后首次对象读取耗时。若容器已退出或已报告 OOM，失败处理先记录 Docker 原始状态，再尝试重启并读取实际 Head/数量，最后清理临时卷。进程重启仍可能复用宿主文件缓存，报告不能据此声称完成物理磁盘冷读测试。

最终逐项报告最高通过档位和首次失败档位。存在 `partial`、未配置 Provider、超时或失败操作时，保留其原始结论。报告 JSON 写入 `KGOS_CAPACITY_REPORT`，未设置时写入 `.cache/capacity/`。容器和临时卷在脚本退出时清理；意外终止宿主进程后的残留对象应先根据报告中的测试身份核对，再清理。
