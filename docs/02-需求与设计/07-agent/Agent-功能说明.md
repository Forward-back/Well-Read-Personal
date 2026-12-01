# Agent：功能说明

> 状态：当前
> 最后更新：2026-11-30
> 目标读者：产品、后端、前端、Agent / RAG 开发者
> 关联：[Agent 原型](Agent插件VSCode原型.html)、[Agent 版本控制技术方案](Agent-版本控制技术方案.md)、[系统总览](../../01-项目总览/系统总览.md)

## 1. 定位与边界

「智能体 / Agent」是 WellRead Personal 第 7 个一级功能，面向知识库 Markdown 文档的对话式编辑。它不是普通问答的替代，也不是精读 agent：

- 问答：检索并回答，不直接修改文档。
- 精读：固定 `grill-with-docs`，围绕阅读计划推进。
- Agent：在独立工作台读取文档、理解结构、生成修改建议，按风险级执行写入并落版本；可撤销、可回滚。
- MCP 工具面保持 17 个不变；Agent 不新增外部工具，也不走精读链路。
- 个人版单 owner；内部 tenant 只作归属；不引入角色、ACL、共享空间、协作者或分支合并。

首版只处理 Markdown（`.md`）文本，不处理二进制、图片重写或文档结构以外的知识库管理操作。

## 2. 入口与页面结构

左栏第 7 项：中文「智能体」、英文「Agent」、路由 `/platform/agent`、图标为简化机器人/节点图标，沿用左栏图标线与激活态。

Agent 页面使用独立工作台，不套 1200px 内容容器；外层仍用共享壳层（顶栏 + 左功能栏 + 右辅助栏 + 中央应用窗）。

页面自上而下：

1. **48px PageTopbar**：标题「智能体」、当前任务/模型摘要、主题切换、新任务、历史会话、版本历史、折叠对话。
2. **三栏工作区**：
   - 左：当前知识库文档树（250px 基准），展示文件夹、文档、修改标记；底部当前版本摘要。
   - 中：编辑器 / Diff。文档标签、面包屑、行号、插入块、行级增删、版本提示。
   - 右：Agent 对话面板（392px 基准，可拖拽/折叠）。会话头部、角色/范围 chips、消息、工具卡、Diff 预览、待确认卡、输入区。

原型仅表达布局与组件；配色采用全站浅色/深色 token，不用原型 VS Code 配色。窄屏（<1100px）先隐藏对话面板并提供展开入口；<760px 文档树收起，编辑器单列。

## 3. 交互模型

### 3.1 任务与会话

- 每次 Agent 对话属于一个任务；同一任务可跨多轮工具调用与多次文档变更。
- 任务保存：标题、目标、当前文档范围、模型、状态、创建/更新时间。
- 会话历史独立于问答历史；问答会话抽屉不展示 Agent 会话。
- Agent 会话与文档版本通过 `session_id` / `pending_task_id` 关联，供审计与回滚追溯。

### 3.2 风险分级

| 级别 | 场景 | 执行方式 |
|---|---|---|
| L0 只读 | 列出文档、读取结构、读取分块、检索、提炼知识点 | 直接执行，不落版本 |
| L1 局部编辑 | 编辑某段落、插入摘要、创建 Markdown 文档 | 执行后自动 commit；通知卡提供撤销（前向 revert） |
| L2 结构变更 | 拆分/合并文档、前向回滚；跨文档回链/批量改写未开放 | `dry_run` 返回 Diff + `pending_task_id`；用户确认后签发 `confirm_token`，`apply_change` 成功才 commit |
| L3 高风险 | 删除、覆盖全文、恢复；彻底删除仅回收站人工操作 | 同 L2，且需二次确认并明确影响范围 |

确认规则：

- Agent 不能自行生成或预测 token；token 只在用户确认后由服务端签发，10 分钟一次性有效。
- pending task 默认 24h 过期；过期变 `cancelled` 并在对话中通知。
- 执行前重新校验 `current_seq`；与 dry_run 不一致返回 409，旧任务失效，需重新预览/重算。
- L1 撤销通过版本服务生成前向 revert，不移动指针、不删除历史。

### 3.3 典型流程

1. 用户打开文档或选择知识库，可先在输入栏为会话选择技能（可选），再输入指令。
2. Agent 调 L0 工具读取结构/章节/分块并流式回复。
3. L1：执行编辑 → 新版本 vN → 编辑器高亮插入块 → 对话卡出现「撤销本次修改」。
4. L2/L3：先 `dry_run` → 展示结构化 Diff 与影响范围 → 用户确认 → 服务端签发 token → `apply_change` 执行 → commit → 通知结果。
5. 用户可从版本历史查看每个版本、Diff、作者/来源与 revert 入口。

## 4. 工具面（P0/P1）

| 工具 | 级别 | 说明 |
|---|---|---|
| `use_skill` | L0 | 列出可用技能或按 ID/名称加载技能说明到当前上下文，不执行脚本 |
| `list_documents` | L0 | 当前知识库文档树与元数据 |
| `get_document` | L0 | 文档全文/结构/版本 |
| `search_documents` | L0 | 知识库检索，返回可引用片段 |
| `extract_knowledge_points` | L0 | 从指定章节提炼知识点，不写库 |
| `edit_document_section` | L1 | 按标题/段落编辑；返回新版本与撤销入口 |
| `create_document` | L1 | 在指定知识库/文件夹创建 Markdown |
| `preview_change` | L1/L2 辅助 | 不落库 Diff 预览 |
| `revert_document` | L2 | 前向 revert 到指定版本（用户确认） |

P1 已落地（2026-11-28）：`split_document`、`merge_documents`、`revert_document`（L2）与 `delete_document`、`restore_document`、`overwrite_document`（L3，均 dry-run + 用户确认）；跨文档批量改写不在当前工具面。

已落地（2026-11-30）：新增只读 `use_skill` 工具（12→13），仅把会话级技能提示词加载进上下文，不执行脚本；技能不改变工具白名单、风险分级、确认链与 L1 上限。规则见 [ADR 0011](../../06-架构决策/0011-Agent会话级技能只注入提示词不执行脚本.md)。

## 5. 工具卡与对话展示

工具卡必须包含：

- 工具名与内部函数名；
- 风险级（L0/L1/L2/L3）与状态（运行中/完成/待确认/失败）；
- 输入范围、返回摘要、影响文档与版本；
- L1 撤销入口；L2/L3 的 Diff 预览、`pending_task_id`、token 状态、确认/驳回/设置过期。

Diff 卡使用行级增删、上下文折叠与统计；点击行可定位编辑器。确认卡必须展示「预览所见 = commit 所得」，不能只写「已修改」。

## 6. 版本与编辑器联动

- 编辑器顶部/底部展示当前 `vN` 与未提交标记；Agent 写入后立即刷新版本。
- 版本历史：列表分页、作者/来源（user/agent/system）、op_type、变更行数、时间、任务 ID；不返回全文。
- 版本详情：全文重建、与任一版本 Diff、revert；revert 走 L2 确认。
- L1 撤销与版本历史共用同一 revert 服务，不实现独立「内存撤销」。
- Agent 任务内多步编辑建议合并为单个 commit，避免版本碎片。

## 7. 数据与接口（设计口径）

### 7.1 建议表

- `agent_sessions`：会话/任务头（owner、标题、知识库范围、模型、状态、时间）。
- `agent_messages`：角色、内容、状态、流式元数据、创建时间。
- `agent_tool_calls`：工具名、风险级、参数/结果摘要、状态、关联消息、版本/pending_task。
- `agent_pending_tasks`：`pending_task_id`、工具、dry_run 结果、目标文档/版本、状态、过期时间、确认记录；token 只存哈希/消费状态，不存明文。
- 版本相关表沿用[版本控制技术方案](Agent-版本控制技术方案.md)的 `document`/`doc_version`/`content_blob`/`version_patch`/`doc_lineage`（实际落地按 §9.1 复用 `doc_versions`）。

### 7.2 接口分组

- `GET/POST /api/v1/agent/sessions`、`GET /api/v1/agent/sessions/:id`：会话与历史。
- `POST /api/v1/agent/sessions/:id/messages`：发送消息，SSE/流式返回消息、工具卡与 pending 状态。
- `POST /api/v1/agent/pending/:id/confirm` / `reject`：确认/驳回；确认服务签发 token。
- `GET/PUT /api/v1/settings/agent`、`POST /api/v1/settings/agent/reset`、`PUT/DELETE /api/v1/settings/agent/styles/:key`：智能体工作台个性化设置，仅 JWT。
- 文档读取复用现有 knowledge/chunk API；写入走版本服务 commit 入口。
- 版本接口沿用技术方案 §2.5；Agent 不直接写 `doc_version`，统一经版本服务。

首版不新建独立向量库或模型配置；复用当前知识问答模型与检索能力，模型选择在会话头部显示。

## 8. 页面状态与失败处理

- 空态：未选文档显示知识库树与输入提示；无历史任务展示引导。
- 流式：消息流式出现，首 token 前显示运行态；工具卡逐个更新。
- 工具失败：显示错误摘要与重试；不静默吞错，不伪造成功。
- 待确认：固定确认卡；过期/驳回有明确状态；执行中禁止重复提交。
- 版本冲突：409 提示「文档已被修改」，提供重新预览；不覆盖他人/其他任务修改。
- 降级：模型不可用或检索失败时保留只读对话，禁止写入并提示配置。
- 删除/撤销：必须能从版本历史回溯；任何 L1 修改都有撤销入口。

## 9. 验收口径（P0）

- 左栏 7 项导航、`/platform/agent` 可进入；明暗与全站 token 对齐。
- 三栏工作台可折叠聊天、可调整聊天宽度；编辑器 Diff 与工具卡在窄屏可用。
- L0 直接执行；L1 成功产生新版本并出现撤销；L2 预览需确认，确认前不写库，确认后 token 一次性消费并 commit。
- 版本历史可列出、查看 Diff、revert；409 冲突可见并可重新预览。
- 刷新/重进后任务、消息、pending 状态与版本一致；失败有重试，过期任务不可执行。
- 不出现多 owner、角色、ACL、共享空间或 MCP 工具扩展。

## 9.1 当前实现与差距（2026-11-28）

视觉（2026-11-27，owner 已确认）：左栏第七项与 `/platform/agent`；PageTopbar；文档树/编辑器/对话三栏；对话栏竖向时间线（圆点颜色编码角色/状态/板块），Agent 回答无气泡、用户消息右对齐透明蓝框；对话头用问答 robot 图标并命名 Gaze；页头下三栏齐平全宽，左树固定，中/右可独立折叠并允许全收起，中右边界可拖拽并持久化；页头全部图标按钮；亮色 VS Code High Contrast Light，暗色 GitHub Primer dark-high-contrast；UI 设置含「智能体工作台」纸面/抬高面/边框与主操作色（仅亮色）。配色 token 与例外规则见[界面规范](../00-通用与界面/界面规范.md) §3.1；细节见[阶段记录](../../03-进度与交接/阶段记录/2026-11-27-Agent视觉对齐.md)。第 2 批（2026-11-29）：文件树按知识库文件夹树严格层级、多库显示库根并保留折叠状态；PageTopbar 仅留编辑器/对话折叠，新建/历史在对话头、版本在编辑器标签行；编辑器标签行与对话头统一 40px，删除面包屑与任务名；工具输出卡最宽为对话内容区 70%，读取文档工具卡只显示摘要行；模型选择器弹层使用 Agent 主操作色（亮 `#0F4A85`、暗 `#74B9FF`）。详见[阶段记录](../../03-进度与交接/阶段记录/2026-11-29-Agent视觉回归第2批.md)。

后端与真实数据（2026-11-28，编辑闭环 MVP）：

1. 会话与消息：复用 chat `sessions`/`messages` + `surface='agent'`（migration 11），问答/阅读列表排除 agent 会话；会话可选模型（KnowledgeQA，存 `summary_model_id`）。
2. SSE：`POST /api/v1/agent-workspace/sessions/:id/messages` 复用 ReAct 引擎与 AgentStreamHandler 事件（agent_query/thinking/tool_call/tool_result/answer/complete/error）。
3. 工具：L0 `list_documents`/`get_document`/`search_documents`/`extract_knowledge_points`；L1 `edit_document_section`（replace/append/prepend/delete，自动提交版本）与 `create_document`；每回合最多 3 次 L1。
4. 版本：扩展 `doc_versions` 快照链（migration 11 审计列 `session_id/message_id/tool_name`），新增内容替换事务、`/knowledge/:id/content`、`/versions`、`/versions/:id`、`/versions/compare`、`/versions/:id/rollback`；版本对话框支持列表、对比与任意版本回滚，工具卡支持「撤销本次修改」。
5. 写后索引：每次 L1 全文重切分、单事务替换 chunk 集与快照，`PublishKnowledgeChange` 等待 ≤5s 转后台，入库状态在工具卡与编辑器可见。
6. 前端：任务新建/历史/删除、文档树、编辑器真实内容、消息与工具卡回放、编辑结果条、版本对话框、会话级模型选择均接真实接口。

L2/L3 与回收站（2026-11-28）：

1. 确认链：`agent_pending_tasks`（迁移 12）+ dry-run；confirm 时服务端签发一次性 token（10 分钟、只存哈希）并立即消费，pending 24h 过期；执行前复核 base_version，不一致 409。
2. 工具：split/merge/revert（L2）、delete/restore/overwrite（L3）共六个 dry-run 工具；拆分/合并生成新文档、源文档进回收站，`doc_lineage` 记 split_from/merged_from。
3. 回收站：人工单删/批删与 Agent 删除统一进回收站，保留 30 天；知识库页提供列表、恢复与彻底删除；每日 housekeeping 清理过期任务与到期文档。
4. 流式：回答与思考沿用 ChatStream → SSE 全流式（真实轮次 402 answer 帧 / 490 thinking 帧）。

未落地：

1. 行级 diff/patch 存储与 fingerprint 增量重切（当前 chunk 级 diff + 全文重切）；待确认卡展示 diff 摘要而非行级高亮。
2. live-run/stop 与中途刷新续流；标题自动生成；pending 过期主动推送（当前靠确认/轮询）。
3. 「清空知识库」仍走旧异步销毁；回收站彻底删除保留 `doc_versions` 审计链。
4. 快照仅 text chunk，回滚不恢复 parent-text 展开元数据；应用侧向量索引在回收站删除时清理、恢复后依赖重新解析重建。

详见[阶段记录](../../03-进度与交接/阶段记录/2026-11-28-Agent后端MVP.md)。签名：owner 2026-11-28 通过真实链路验收（建任务 → L0 列文档 → L1 编辑 → 撤销回滚）。

**工作区与多知识库（2026-11-29，已实现、5173 验收通过）：**

1. 迁移 13：`agent_workspaces`（标题、KB/文档范围、owner）+ `sessions.workspace_id`；旧 16 个 Agent 会话各迁入一个工作区（`ws_`+会话 UUID 32 位），保留原 KB 范围。
2. 工作区 API：`GET/POST /agent-workspace/workspaces`、`GET/PUT/DELETE /workspaces/:id`、`GET/POST /workspaces/:id/sessions`；会话列表支持 `workspace_id` 过滤；会话视图带 `workspace_id`/`is_pinned`/`pinned_at`。
3. 范围：工作区持有知识库（至少 1 个、排除 FAQ）；会话只持有标题/模型/消息；Agent 回合以工作区 KB/文档范围为唯一范围；删除工作区级联会话/消息/pending，不删文档与版本。
4. 前端：左栏下半部工作区列表，多库 chips 新建/编辑工作区；新建会话只保留在对话头历史左侧，会话加载/重命名/删除/置顶（右键浮卡）在工作区列表；历史只列当前工作区会话；未打开会话显示全部知识库，打开会话只显示工作区 KB；多库显示库根且库根/文件夹可折叠；目录支持标题搜索；左栏宽度与目录/工作区上下分区可拖拽；工作区/会话高亮互斥，置顶会话常驻高亮；Agent 初始收起编辑器，点文档展开并默认编辑、大纲收起，中栏与会话栏默认等宽；首版不做工作区置顶与跨工作区移动会话。
5. 验证：迁移 13 dirty=false、dev 313 路由；后端测试全绿、前端 type-check/602/build 通过；5173 真实登录验收双库创建、范围编辑、双会话、重命名、置顶、删除回全库，控制台 0 错误；真实回合绑定双库完成。详见[阶段记录](../../03-进度与交接/阶段记录/2026-11-29-Agent工作区多知识库与目录.md)。

**人工编辑与全局编辑器（2026-11-29，已实现、5173 验收通过）：**

1. 全局 `MarkdownEditor` 按[MD 编辑器原型](MD编辑器原型.html)核心子集实现：编辑/分屏/预览、工具栏/选区浮条、行号与当前行、标题折叠、大纲、搜索替换、状态栏、1.2s 自动草稿、`[[wiki]]` 高亮与插入；默认模式 Agent `edit`、知识库详情 `split`；暗色跟随全局主题。
2. 草稿：迁移 14 `doc_drafts`，草稿 GET/PUT/DELETE/commit；草稿独立于 chunks，不参与检索与 Agent 工具；提交经版本服务生成 `user_edit` 版本，409 校验 base 版本，成功后清草稿。
3. 入口：Agent 文档标签行与知识库详情内容区各一个提交按钮；Agent 草稿打开优先恢复；知识库详情新增编辑态并复用同一组件。
4. 范围外：多标签、双链反链面板、AI 回写、图片粘贴暂不做；技能/精读报告/手工知识编辑器后续迁移到同一组件。

**智能体设置与用户名（2026-11-30，已实现、5173 验收通过）：**

1. 迁移 15 `agent_settings`：每用户一行（PK `user_id`，`tenant_id` 归属），字段 `nickname`/`agent_name`/`reply_style`/`style_prompts`（JSON 覆盖）/`global_instruction`/`persona`；无行即全默认。
2. 设置页新增第七分区「智能体」（模型之后）四张卡：身份（对我的称呼、Gaze 名字，失焦保存）、回复风格（默认 + 6 内置，编辑提示词走统一抽屉、可重置）、全局指令、角色设定；另有整组重置。称呼为空回退用户名，用户名为空则省略称呼行；Agent 名为空回退 `Gaze`。
3. 提示词分层（`buildWorkspaceAgentSystemPrompt`）：固定硬规则（能力边界/工作方式/汇报）为代码常量，不可覆盖；身份块（名称、称呼、角色）→ 用户全局指令 → 回复风格依次追加；全局指令与风格块均声明从属于硬规则。默认风格不追加任何风格块。
4. API（JWT 专用，API Key 不可用）：`GET/PUT /settings/agent`、`POST /settings/agent/reset`、`PUT/DELETE /settings/agent/styles/:key`；名称上限 20 字、风格提示词 1000 字、全局指令与角色各 2000 字；`default` 风格不可自定义。
5. 用户名修改：`PUT /auth/me/username`（2–50 字、唯一），只影响显示名与称呼回退，登录仍用邮箱。
6. 前端：`agentIdentity` store 缓存设置供工作台显示；对话头 Gaze 名与空态文案使用自定义名；中英文 i18n 同步。详见[阶段记录](../../03-进度与交接/阶段记录/2026-11-30-Agent智能体设置与抽屉统一.md)。

**会话级技能（2026-11-30，已实现、5173 验收通过）：**

1. 迁移 16 `sessions.agent_skill_id`：会话最多绑定一项技能，空串表示不使用；创建/更新会话与 `PUT` 会话接口接受 `skill_id`，视图返回 `skill_id`/`skill_name`。
2. 绑定：只校验技能存在、已启用且说明非空；停用、删除或说明清空后回合直接报错要求重选，不静默降级。
3. 提示词：显式选择的技能块追加在固定硬规则、身份、全局指令与回复风格之后；技能块声明从属于硬规则，不能覆盖工具白名单、风险分级、确认链或 L1 上限。
4. `use_skill`（L0，12→13）：无参数列出可加载技能，按 `skill_id` 或名称加载说明；只读、不执行脚本；会话已选技能在回合开始即注入，无需重复调用。
5. 前端：输入栏技能选择器列出启用技能（范围仅智能体，问答不再提供），禁用技能灰显不可选；选中后按钮显示技能名，清空选「不使用技能」；选择随会话持久化，刷新与重进一致。视觉沿用智能体主操作色。输入框为空时输入 `/` 可呼出同宽技能卡片（与输入框左右对齐），支持搜索、`↑↓` 选择、`Enter` 应用、`Esc` 或点击外部关闭；卡片标记当前技能并列出禁用技能供参考。输入框宽度为会话栏 80%，左右各留 10%。
6. 边界：精读仍固定 `grill-with-docs`、不加载技能；技能只注入提示词，脚本执行留 P2 沙箱。详见[阶段记录](../../03-进度与交接/阶段记录/2026-11-30-Agent会话级技能.md)。

## 9.2 后续批次规划（未实现）

1. **镜像重建与部署验收**：前端镜像重建、部署与 owner 视觉签收（P0-C）。
2. **技能脚本执行（P2）**：依赖沙箱，本批不做；执行面与提示词注入面分离。
3. **Markdown 编辑器内核升级（进行中，2026-11-30）**：现有全局 `MarkdownEditor` 仍是 textarea + 高亮覆盖层，点击/光标定位、加粗二次点击持续追加 `**`、折叠错位与撤销失效等问题待修；选定 CodeMirror 6（[ADR 0013](../../06-架构决策/0013-Markdown编辑器内核改用CodeMirror6.md)），依赖、`vendor-editor` 分包、纯函数命令层与单测文件已完成，测试与扩展/`useCodeMirror`/组件接线、5173 验收待续；完成前不进入 P0-C 镜像重建。详见[阶段记录](../../03-进度与交接/阶段记录/2026-11-30-Markdown编辑器CodeMirror内核.md)。

## 10. 非目标

- 不做真实 git 仓库、branch、merge commit。
- 不做通用文件管理器、二进制编辑、图片/视频生成。
- 不替代问答、精读或技能页；不共享精读可执行工具。
- 不在首版实现 chunk 指纹复用/增量重切/归档压实；按版本方案 P1/P2 推进。
