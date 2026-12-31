# AGENTS.md — 仓库 Agent 操作规范（唯一来源）

本仓库所有 AI Agent 的开发规范以此文件为唯一来源，`CLAUDE.md` 只做指向。

## 1. 仓库形态

WellRead Personal：单 owner、本地部署的个人知识库系统，根目录 monorepo。

| 目录 | 职责 |
|---|---|
| `app/` | Go 后端、docreader、CLI、Go SDK、Swagger、迁移 |
| `frontend/` | Vue 3 SPA；共享壳层（顶栏 + 左功能栏 + 右辅助栏 + 中央窗）与五分区设置 |
| `rag/` | Flask 检索/生成侧车；语料/模型/索引在 `data/rag/` |
| `mcp/` | MCP 外部接入层（工具面口径见 §3） |
| `deployments/` | 六服务 compose、hotreload overlay、systemd、env example |
| `scripts/` | 跨服务构建/运维脚本 |
| `docs/` | 01 总览、02 需求与设计、03 进度、04 历史归档、05 演示、06 架构决策 |

`data/rag/` 是本地运行数据（gitignore），不进 git、不进镜像。

## 2. 开工前阅读顺序

1. [当前进度](docs/03-进度与交接/当前进度.md)：阶段、待办、验证基线、风险。
2. [系统总览](docs/01-项目总览/系统总览.md)：服务生态与主链路。
3. 任务对应的 `docs/02-需求与设计/` 文档；认证/外部接入读[个人版账号与访问](docs/02-需求与设计/00-通用与界面/个人版账号与访问.md)。`docs/04-历史归档/` 只作追溯，不作当前实现依据。

## 3. 硬性规则

- **后端是安全边界**：前端隐藏不是授权；登录态、owner 身份与单 Key 路由白名单最终由后端判定。
- **单 owner**：无角色、部门、能力契约、共享空间、ACL；不要重新引入 `requiredCaps`、角色 if-else 或多账号概念。内部 tenant 只作归属，用户不可见、不可切换。
- **RAG 不负责解析/分块**：`/ingest` 必须携带 App 生成的 chunks；RAG 只做嵌入、索引、检索、重排与 RAG 模式答案生成。检索请求不带 `acl_scope`、部门、密级，不要恢复 fail-closed scope。
- **精读与技能隔离**：精读固定 `grill-with-docs`、不加载技能；技能只进智能体工作台会话、只注入提示词不执行脚本；普通问答不加载技能；三者不共享可执行工具。
- **MCP 知识面只读**：工具面口径唯一来源是[个人版账号与访问](docs/02-需求与设计/00-通用与界面/个人版账号与访问.md)，签名清单见[工具参考](mcp/docs/工具参考.md)；不要重新加知识写入、建库、模型、租户或共享空间工具。
- **密钥与数据**：`.env`、模型 Key、数据库口令、owner 初始密码不提交；单 Key 只显示掩码，明文只在生成/重置时出现一次；`Data/`、`models/`、`faiss_index.bin` 不进 git，本地数据放 `data/rag/` 且不要删除。
- **文档来源**：产品/需求文档只从 app 业务侧与当前产品文档获取；`rag/test/`、`data/rag/Data` 是测试数据，不能当需求。
- **只推个人仓库**：origin = `git@github.com:Forward-back/Well-Read-Personal.git`；不加其他上游；提交前确认不含 `.env`、密钥、`data/rag/`、`backups/`。
- **高风险动作先确认**：删除/移动大量文件、重置数据库、重建数据卷、轮换凭据、修改部署与 CI，先向 owner 说明影响。
- **UI 细则不在本文件维护**：组件路线、字号/圆角/阴影下限、颜色三种身份、页面级例外与暗色基线只看[界面规范](docs/02-需求与设计/00-通用与界面/界面规范.md) §3/§6 与 ADR [0005](docs/06-架构决策/0005-UI组件沿用TDesign并停止shadcn-vue迁移.md)/[0009](docs/06-架构决策/0009-精读工作台改用Notion极简与莫兰迪语义点缀.md)/[0020](docs/06-架构决策/0020-Linear设计系统推广范围与页面例外.md)/[0021](docs/06-架构决策/0021-落地页改为个人看板与总跳转台.md)。每页动工前先与 owner 确认信息密度。

### 3.1 功能取舍与交付原则

- **少而可用**：每个功能要有真实场景、明确入口、可完成闭环与可观察结果；不做"完整矩阵""以后可能用"。
- **不做多余能力**：能复用现有链路就不新增实体、页面、开关或接口；新增项必须说明为何无法更低成本满足。
- **可扩展靠边界，不靠空壳**：稳定 ID、来源、版本、状态机、幂等、迁移、数据导出是扩展点；不预埋未使用的接口、表、配置或抽象层。
- **交付六件套**：主路径、空状态、失败与重试、删除/回滚/孤儿数据、可观测状态、验收证据；缺一项不算完成。
- **双向审查**：产品侧问谁用、不用会怎样、最短闭环；工程侧问数据归属、生命周期、并发幂等、迁移、性能、成本、可测试性。
- **盲区清单**：跨模块一致性、重复提交与重放、真实数据与小样本差异、环境可复现、密钥隐私、升级备份、误操作恢复、维护成本。
- **范围守门**：每批先写 MVP 与非目标；未列入的"顺手功能"单独记待办，不做。

## 4. 常用命令

```bash
make up / down / restart / ps / logs      # 六服务
make dev / dev-logs / dev-stop            # 热挂载开发（前端 5173 → 后端 6152）
make test                                 # = check-docs + test-app + test-frontend + test-rag + test-mcp
make check-docs images package-lite
make migrate-up / migrate-down / health
```

- **镜像只在必要时重建**：能在 5173 + 6152 热挂载验收的不重建；前端逐页重构未完成不重建，全部页面签收后统一重建一次；后端仅在签收后或有必须部署的改动时重建。
- 前端（在 `frontend/` 下）：`npm run type-check`、`npm test`、`node scripts/check-i18n.mjs`、`node scripts/ui-visual-audit.mjs`、`node scripts/motion-check.mjs`。
- RAG 语法检查 `cd rag && python -m compileall -q src`；MCP 测试与 Swagger 生成见各自子项目 README。
- 后端测试在 Linux 容器内跑 `go test ./internal/... ./docs/... -count=1`；Windows 本机可能因 duckdb/gojieba CGO 失败，记为环境限制，不为此改业务代码。

## 5. 路径与数据约定

- 构建上下文 app/docreader `../app`、frontend `../frontend`、rag `../rag`；RAG 数据挂载 `../data/rag:/app/external`（相对 `deployments/`）。
- 卷名、环境变量与索引路径以 [deployments/README](deployments/README.md) 与 [rag/README](rag/README.md) 为准。
- 根 `scripts/` 只放跨服务脚本；Go 构建脚本在 `app/scripts/`，前端脚本在 `frontend/scripts/`。

## 6. 文档规范

- 状态字段只用 `当前`、`优化中`、`重构中`、`规划`、`历史`；日期只写在文档头。
- ADR 头部两种写法均可（front-matter `status:` 或正文 `> 状态：`），但必须被门禁校验；标 `superseded` 必须就地链接取代它的那一篇。
- 当前文档名不带日期/Phase/批次；阶段记录放 `docs/03-进度与交接/阶段记录/`，归档进 `docs/04-历史归档/`。ADR 放 `docs/06-架构决策/`，编号连续，只记决策、替代方案与后果。
- `docs/` 下不放 README；根 `README.md` 是文档总入口，`AGENTS.md` 是 Agent 规范入口。**同一口径只维护一份**，其他文档引用而非复制。
- 文档与代码冲突时以代码/运行结果为准，把差异写进该文档的"当前实现与差距"，不要按旧文档改代码。

## 7. 改动流程

0. 每批开工前用大白话对齐四件事：做什么、怎么做、为什么、注意要点（含待确认的边界/技术/架构问题）。
1. 读当前进度与对应 02 文档，确认任务属于当前阶段。
2. 认证/外部接入：先改后端路由白名单与资源守卫，再改页面，补 401/403 测试。
3. 检索、精读、技能：按 §3 的口径执行，不越界。
4. 文档：更新对应功能文档的"当前实现与差距"，需要时补阶段记录，不新建重复文档。
5. 验证后记录命令、结果与限制；未验证的不写成已验证。

## 8. 子系统约定

- [app/cli/AGENTS.md](app/cli/AGENTS.md)：CLI 子系统本地约定；[OCR 使用约束](.claude/ocr-usage-policy.md)：用 open-code-review 技能前必读。
