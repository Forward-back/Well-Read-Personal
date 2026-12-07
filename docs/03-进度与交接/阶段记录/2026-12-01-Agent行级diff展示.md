# Agent 行级 diff 展示（2026-12-01）

> 状态：优化中（diff 面板 UI 待目视；确认延迟已修复并计时验证）
> 最后更新：2026-12-01
> 目标读者：前端、后端、测试、产品
> 关联：[当前进度](../当前进度.md)、[Agent 功能说明](../../02-需求与设计/07-agent/Agent-功能说明.md)、[Agent 版本控制技术方案](../../02-需求与设计/07-agent/Agent-版本控制技术方案.md)

## 1. 范围

P1 第二项（视觉对齐按 owner 决定跳过）：待确认卡与版本对比原先只有摘要文本（版本对比仅 `<pre>` 截断预览），本轮统一为行级 diff 展示。owner 对齐结论：**单栏 unified 展示**；待确认卡本轮覆盖 **overwrite + revert**（split/merge/delete 保留中文摘要）；**patch 存储不做**，diff 仅展示不落库。

## 2. 实现

### 2.1 后端

- 新增 `line_diff.go`：`buildLineDiff(old, new)` 与前端 `gazeLineDiff` 同算法（前缀/后缀裁剪、LCS、删除优先于新增；中段超 400 行降级为整段删+增；输出超 800 行截断并附 `skip` 标记行）。
- `types.DiffLine{type,text}`；`EncodePlan` 增加 diffLines 参数，dry_run 中新增 `diff_lines`（空则不写）。仅 `overwrite`（当前 markdown vs 新全文）与 `revert`（当前 markdown vs 目标版本重建文本）填充；split/merge/delete/restore 传 nil。
- `RevertPlan.TargetMarkdown` 已存在，planRevert 额外读取当前文档内容作为 diff 基准。

### 2.2 前端

- 新增共享组件 `src/components/LineDiffView.vue`：unified 行渲染（+/-/same/skip 着色、±统计、可选 max-height 滚动）。
- **版本对比**：Agent 版本对话框的 `<pre>` 预览替换为 `LineDiffView`，数据为 `diffGazeLines(compareData.from_markdown, to_markdown)`（后端 CompareVersions 本就返回两段完整 markdown）。
- **待确认卡（owner 2026-12-01 反馈后调整）**：会话里只保留**精简确认卡**——工具名/风险徽标/状态、两行截断摘要、过期时间与操作按钮（查看差异/确认执行/驳回），不再内联 diff；**行级 diff 移到编辑器面板**：点「查看差异」在编辑器页签下方打开「变更预览」覆盖层（标题 = plan.title，可关闭），`LineDiffView` 撑满面板内部滚动；确认/驳回该任务后自动关闭预览。`pendingCards` 携带 `diffLines` 与 `planTitle`（来自 `dry_run.diff_lines` / `dry_run.plan.title`）。

### 2.3 确认延迟修复（同日 owner 反馈"点确认像卡住"）

- **根因**：确认执行 → `CommitAgentMarkdown` → `publishKnowledgeChange` **同步等待** RAG 重嵌入与索引完成，上限 `engineSyncPublishWait = 5s`；本地/远程嵌入耗时经常占满这个等待窗口，点击确认到 toast 约 4–5 秒。次因是前端确认后顺序刷新多个只读接口（毫秒级）。
- **修复**：`PublishKnowledgeChange` 改为**后台同步**——先同步标记 `engine_sync_status=pending`，DB 事务提交后立即返回，`syncOne` 在 goroutine 里跑；失败仍走原有日志/重推/每日 reconcile。前端确认后的刷新逻辑不变。
- **代价**：提交后数秒内的检索可能读到旧索引，由「入库中」状态点与每日 reconcile 兜底（已知行为变化）。

## 3. 验证（截至 2026-12-01）

- 后端：容器内 `go build ./internal/...` 通过；`go test ./internal/application/service -run TestBuildLineDiff -count=1` 通过（基本增删改、前后缀/空文本、超限降级与截断标记）。
- 前端：`npm run type-check`、`check-i18n` 缺失 0 通过。
- **确认延迟计时**（API 级，等价链路）：草稿提交（与确认执行同一 `CommitAgentMarkdown`→`publishKnowledgeChange`）两次实测 **54ms / 49ms**（修复前真实页面联调记录为 4–5s）。
- **未完成**：变更预览面板、精简卡与真实确认卡的浏览器目视——真实 L3 回合需模型主动调用 overwrite，E2E 两次未稳定产出 pending 卡；待 owner/下次在 5173 真实触发一次 L3 overwrite/revert 目视（卡片精简 + 编辑器 diff + 确认响应）。
- 未提交、未重建镜像。

## 4. 边界

- split/merge/delete/restore 的确认卡仍为摘要文本（plan 数据不足以定义无歧义的行级基准）。
- 确认卡 diff 在 dry-run 时固化进 dry_run JSON；确认执行后不再重算。
- 行 diff 为纯展示；无 patch 存储，历史对比仍依赖版本快照（重建文本为分块拼接，可能与原稿空行略有差异）。

## 5. 下一步（2026-12-01 owner 已对齐、未实现，开发暂止于此）

### 5.1 Agent 写入模式（两档，默认写入前确认）

> 2026-12-02 更新：已扩为三档（计划模式 / 写入前确认 / 完全权限），并增加计划文档、草稿冲突合并与实时刷新；最新规格见[Agent 写入模式与计划文档](../../02-需求与设计/07-agent/Agent写入模式与计划文档.md)。以下两档内容仅作当日快照。

- 设置 → 智能体新增「写入模式」：**写入前确认（默认）** 与 **完全权限**。
- 写入前确认：**所有写操作**（含 L1 `edit_document_section` 与 `create_document`）先走 dry-run 待确认卡；编辑器面板查看行级 diff，确认后执行；沿用现状 409 版本复核。
- 完全权限：L1 编辑/新建直接执行；**L2/L3（删除/覆盖/拆分/合并/回滚）仍弹确认**（保留可逆性底线）。
- 实现要点（备忘）：agent_settings 加 `write_mode`（迁移 17，默认 `approve`）；pending 新增 EditSection/CreateDocument 两类 plan（dry-run 计算旧→新行级 diff，确认时以 base_version 复核执行）；完全权限分支 L1 直接执行、L2/L3 行为不变；设置页加开关。

### 5.2 实时刷新已知问题（owner 测试发现，未修复）

- 现象：Agent 在同一文档上执行 edit_document_section 成功写入，但编辑器直到刷新浏览器才显示新内容；对话卡正常出现。
- 已排查：实时 SSE 的 tool_result 已完整携带 `document_id`/版本信息（清洗表只剥大文本字段），`response_type→type` 归一化正常；候选根因在前端刷新分支（仅"被编辑文档==当前打开文档"时才重载，且不与目录/提示联动）或用户草稿覆盖显示。
- 修复方案（待实现）：任意文档变更后统一处理——刷新目录树；若为当前文档则重载内容；否则 toast「Agent 已修改《title》」；重载时若存在用户草稿应保留并提示版本已更新，避免草稿静默覆盖显示。
