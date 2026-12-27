# CLAUDE.md — AI Agent 操作指南

本文件面向在本仓库工作的 AI Agent。术语、身份与访问规则见[术语与约定](docs/01-项目总览/术语与约定.md)与[个人版账号与访问](docs/02-需求与设计/00-通用与界面/个人版账号与访问.md)。

## 1. 仓库形态

WellRead Personal 是单 owner、本地部署的个人知识库系统，根目录为 monorepo：

| 目录 | 职责 |
|---|---|
| `app/` | Go 后端、docreader、CLI、Go SDK、Swagger、迁移 |
| `frontend/` | Vue 3 SPA；共享壳层（顶栏 + 左功能栏 + 右辅助栏 + 中央窗）与五分区设置 |
| `rag/` | Flask 检索/生成侧车；语料/模型/索引在 `data/rag/`（gitignore） |
| `mcp/` | MCP 外部接入层；17 个 MCP 工具（知识面只读，会话面仅自有会话） |
| `deployments/` | 六服务 compose、hotreload overlay、systemd、env example |
| `scripts/` | 跨服务构建/运维脚本 |
| `docs/` | 01 总览、02 需求与设计、03 进度、04 历史归档、05 演示、06 架构决策 |

本地运行数据在仓库内 `data/rag/`（gitignore），不进入 git、不进入镜像。

## 2. 开工前阅读顺序

1. [当前进度](docs/03-进度与交接/当前进度.md)：当前阶段、待办、验证基线、风险。
2. [系统总览](docs/01-项目总览/系统总览.md)：服务生态、身份、问答/入库/精读链路。
3. 与任务对应的 `docs/02-需求与设计/` 文档。
4. 涉及认证/外部接入：[个人版账号与访问](docs/02-需求与设计/00-通用与界面/个人版账号与访问.md)。
5. 历史归档只用于追溯，不作为当前实现依据。

## 3. 硬性规则

- **后端是安全边界**：前端隐藏不是授权；登录态、owner 身份与单 Key 路由白名单最终由后端判定。
- **单 owner**：没有角色、部门、能力契约、共享空间、ACL 或协作权限；不要重新引入 `requiredCaps`、角色 if-else 或多账号概念。
- **内部 tenant 只作归属**：用户不可见、不可切换；不要新增多租户/工作区功能。
- **RAG 不负责解析/分块**：`/ingest` 必须携带 App 生成的 chunks；RAG 负责嵌入、索引、检索、重排与 RAG 模式答案生成，不要在 RAG 重新加文件解析、分块或元数据抽取。
- **检索不带权限过滤**：RAG 请求不接收 `acl_scope`、部门、密级；不要恢复 fail-closed scope 逻辑。
- **精读与技能隔离**：精读固定 `grill-with-docs`，不加载技能；技能仅用于 Agent 工作台会话，仅注入提示词、不执行脚本；普通问答不加载技能；三者不共享可执行工具。
- **MCP 知识面只读**：工具面固定 17 个；知识库、文档、分块、检索与 Agent 读取只读；会话面仅允许自有会话的创建/读取/列表/删除；不要重新加知识写入、删除、建库、模型、租户或共享空间工具。
- **密钥不落库/不落文档**：`.env`、模型 Key、数据库口令、owner 初始密码不提交；单 Key 只显示掩码，明文只在生成/重置时出现一次。
- **RAG 数据不进入 git/镜像**：不把 `Data/`、`models/`、`faiss_index.bin` 加进 git；本地数据放 `data/rag/`，不要删除。
- **文档来源**：产品/需求文档只从 app 业务侧与当前产品文档获取；`rag/test/`、`data/rag/Data` 是独立测试数据，不能当作业务需求或演示数据。
- **只推个人仓库**：origin = `git@github.com:Forward-back/Well-Read-Personal.git`；不要添加或推送其他上游；提交前确认不含 `.env`、密钥、`data/rag/`、`backups/`。
- **高风险动作先确认**：删除/移动大量文件、重置数据库、重建数据卷、轮换凭据、修改部署与 CI，先向用户说明影响。
- **UI 组件**：全前端统一使用 TDesign Vue Next；Tailwind 只做布局与间距，不引入第二套组件库。禁止新增 `shadcn-vue`/`reka-ui` 等依赖，禁止同页混用两套组件；Markdown 人工编辑统一使用全局 `MarkdownEditor`（原型核心子集：编辑/分屏/预览、工具栏、行号、大纲、搜索替换、标题折叠）；现有复习页 shadcn 试点在复习 V3 同批替换并清理。视觉目标以 TDesign 组件栈为基础；详情页主操作色默认全局亮绿 `#07c05f`，可在「设置 → UI 设置 → 详情页外观」按问答、知识库、精读、复习、技能、智能体分别覆盖，智能体默认 VS Code 高对比蓝 `#0F4A85`；共享壳层为 PostHog 布局语言（[ADR 0007](docs/06-架构决策/0007-PostHog布局语言落地页与壳层改造.md)）：顶栏 + 左功能栏（首页、问答、知识库、精读、复习、技能、智能体）+ 右辅助栏（帮助、设置、主题、GitHub、回到顶部、退出登录）+ 中央应用窗；落地页 `/` 内容改用 Notion 极简语言（[ADR 0008](docs/06-架构决策/0008-落地页改用Notion极简语言.md)），仍挂在共享壳层内；精读工作台按 [ADR 0009](docs/06-架构决策/0009-精读工作台改用Notion极简与莫兰迪语义点缀.md) 使用页面级 Notion/Morandi 例外；复习页按[纸感复习手帐原型](docs/02-需求与设计/04-复习/复习功能-notion风原型.html) 使用页面级纸感手帐例外：米白纸页 `#FBF9F5`、1.3px 发丝线、无阴影（阴影只给模态与下拉浮层）、wob 抖动圆角、复习模块文字最小 14px；智能体工作台使用页面级高对比例外：亮色按 VS Code `Light High Contrast`、暗色按 GitHub Primer `dark-high-contrast`；页头下三栏齐平全宽，左树固定，中/右可独立折叠并允许全收起，中右边界可拖拽，对话栏为竖向时间线（彩色圆点编码角色/状态/板块）、Agent 回答无气泡、用户消息右对齐透明蓝框，亮色纸面 `#FFFFFF`、墨 `#292929`、交互/边框 `#0F4A85`、警告 `#895503`、危险 `#B5200D`、新增 `#096D48`，暗色 canvas `#010409`、muted `#151B23`、border `#B7BDC8`、fg `#FFFFFF`、accent `#74B9FF`、emphasis `#194FB1`、success `#2BD853`、attention `#F0B72F`、danger `#FF9492`，Agent 纸面/抬高面/边框与主操作色在 UI 设置单独控制（仅亮色）；页面画布由 UI 设置统一控制。除精读工作台与智能体工作台内容区外，所有页面使用壳层统一容器（最大 1200px 居中、左右 24px），复习页不单独叠加 10% 版心；问答、知识库、精读、复习、技能、智能体统一使用 48px PageTopbar（标题 16px、副信息 13px、透明底、底边发丝线）；主操作、选中与聚焦跟随该页主操作色（默认亮绿，智能体默认高对比蓝），表单聚焦只保留 TDesign 外层一层边框、内层原生输入不得再叠 outline，砖红/陶土橙/沙黄/灰豆绿/灰紫只作莫兰迪语义色；设置只走右栏并作为普通详情页；详情页支持顶栏全屏、页面画布与三级字色由 UI 设置控制、壳层滚动条视觉隐藏；深色模式按[深色模式配色示意](docs/02-需求与设计/00-通用与界面/深色模式配色示意.html) 使用全站统一中性暖炭 token，除智能体工作台使用 GitHub dark-high-contrast 外，页面不再各自定义暗色基底。功能详情页内容按后续批次逐页对齐。每个页面动工前先与 owner 确认信息密度；页头、密度、状态、空态与交互硬规则见[界面规范](docs/02-需求与设计/00-通用与界面/界面规范.md) §3 与 §6。完整规则见[界面规范](docs/02-需求与设计/00-通用与界面/界面规范.md) §6、[ADR 0005](docs/06-架构决策/0005-UI组件沿用TDesign并停止shadcn-vue迁移.md)、[ADR 0007](docs/06-架构决策/0007-PostHog布局语言落地页与壳层改造.md)、[ADR 0008](docs/06-架构决策/0008-落地页改用Notion极简语言.md) 与 [ADR 0009](docs/06-架构决策/0009-精读工作台改用Notion极简与莫兰迪语义点缀.md)。

### 3.1 功能取舍与交付原则

- **少而可用**：每个功能必须有真实使用场景、明确入口、可完成的闭环与可观察结果；不做“完整矩阵”“以后可能用”的功能。
- **不做多余能力**：能复用现有链路的，不新增实体、页面、开关或接口；新增项必须说明现有能力为何无法以更低复杂度满足。
- **可扩展靠边界，不靠空壳**：稳定 ID、来源、版本、状态机、幂等、迁移与数据导出是扩展点；不预埋未使用的接口、表、配置或抽象层。
- **交付六件套**：主路径、空状态、失败与重试、删除/回滚/孤儿数据、可观测状态、验收证据；缺一项不算完成。
- **双向审查**：产品侧问谁在什么场景用、不用会怎样、最短闭环是什么；工程侧问数据归属、生命周期、并发与幂等、迁移、性能、成本与可测试性。
- **盲区清单**：每次交付前检查资深产品经理与全栈工程师容易漏的项：跨模块数据一致性、重复提交与重放、真实数据与小样本差异、环境可复现、密钥与隐私、升级与备份、用户误操作恢复、长期维护成本。
- **范围守门**：每批先写 MVP 与非目标；未列入的“顺手功能”不做，单独记入待办。

## 4. 常用命令

```bash
make up / down / restart / ps / logs
make dev / dev-logs / dev-stop
make test-app / test-frontend / test-rag / test-mcp / test
make images / package-lite
make migrate-up / migrate-down
make health
```

- 前端开发：`cd frontend && npm run dev`，`/api` 代理到 6152。视觉对齐阶段统一用 `http://localhost:5173` 查看，不为单点视觉修正重建前端镜像；批量签收后再重建 `gaze-ui:personal`。
- RAG 语法：`cd rag && python -m compileall -q src`。
- MCP 测试：`cd mcp && uv sync --extra test && uv run pytest -q`。
- Swagger：`cd app && GOSUMDB=off go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -g cmd/server/main.go -o ./docs --parseDependency --parseInternal`，然后 `go test ./docs/`。
- 后端测试：Linux 容器内 `go test ./internal/... ./docs/... -count=1`；Windows 本机可能因 duckdb/gojieba CGO 失败，记录为环境限制，不要为此改业务代码。

## 5. 路径约定

- compose 项目名固定 `app`，沿用原命名卷（`app_postgres-data` 等）。
- 构建上下文：app/docreader `../app`；frontend `../frontend`；rag `../rag`。
- 前端镜像不再使用 contracts named context。
- RAG 挂载：`../data/rag:/app/external`（相对于 `deployments/`）；`RAG_DATA_DIR=/app/external/Data`、`LOCAL_MODELS_DIR=/app/external/models`；FAISS 索引写 `dirname(DATA_DIR)/faiss_index.bin`。
- 根 `scripts/` 只放跨服务脚本；Go 构建脚本在 `app/scripts/`；前端脚本在 `frontend/scripts/`。

## 6. 文档规范

- 文档状态只用：`当前`、`优化中`、`重构中`、`规划`、`历史`；日期只写在文档头。
- 当前文档名不带日期、Phase、批次；新阶段记录放 `docs/03-进度与交接/阶段记录/`，企业期历史记录已归档到 `docs/04-历史归档/阶段记录/`。
- 架构决策放 `docs/06-架构决策/`，编号连续；每条只记录决策、替代方案与后果。
- `docs/` 下不放 README；根 `README.md` 是唯一文档总入口。
- 每份文档一个主题；产品/功能文档写“为什么用、怎么用、业务规则、界面意图、差距、验收”，不复制 API 字段/数据库表结构。
- 账号与访问规则只维护一份，其他文档引用[个人版账号与访问](docs/02-需求与设计/00-通用与界面/个人版账号与访问.md)。
- 历史归档保留原貌；需要时加“历史快照/旧路径对照”，不按当前口径重写。
- 文档与代码冲突时：以当前代码/运行结果为准，把差异写入对应文档的“当前实现与差距”，不要按旧文档直接改代码。

## 7. 改动流程

0. 每批开工前先用大白话对齐四件事：做什么、怎么做、为什么这么做、有哪些注意要点（含待确认的边界/技术/架构问题）。
1. 读当前进度与对应 02 文档，确认任务属于当前阶段。
2. 涉及认证/外部接入：先改后端路由白名单与资源守卫，再改页面；补 401/403 测试。
3. 涉及检索：确认请求不带权限参数，App 负责解析/分块，RAG 负责索引、检索与 RAG 模式答案生成。
4. 涉及精读/技能：保持 `grill-with-docs` 隔离；技能只进 Agent 工作台会话，且只注入提示词、不执行脚本。
5. 涉及文档：更新对应功能文档的“当前实现与差距”，需要时更新阶段记录，不新建重复文档。
6. 验证后记录命令、结果与限制；未验证的不要写成已验证。

## 8. 相关入口

- [系统总览](docs/01-项目总览/系统总览.md)
- [术语与约定](docs/01-项目总览/术语与约定.md)
- [个人版账号与访问](docs/02-需求与设计/00-通用与界面/个人版账号与访问.md)
- [复习：规则与数据](docs/02-需求与设计/04-复习/复习-规则与数据.md)
- [架构决策](docs/06-架构决策)
- [当前进度](docs/03-进度与交接/当前进度.md)
- [部署手册](deployments/README.md)
- [RAG 文档](rag/README.md)、[MCP 文档](mcp/README.md)
- [app/README](app/README.md)、[frontend/README](frontend/README.md)
- [OCR 使用约束](.claude/ocr-usage-policy.md)：Agent 使用 open-code-review 技能前必读

@.claude/ocr-usage-policy.md
