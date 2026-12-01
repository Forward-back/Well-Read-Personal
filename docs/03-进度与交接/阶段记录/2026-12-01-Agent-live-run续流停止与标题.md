# Agent live-run、停止与自动标题（2026-12-01）

> 状态：当前
> 最后更新：2026-12-01
> 目标读者：前端、后端、测试、产品
> 关联：[当前进度](../当前进度.md)、[Agent 功能说明](../../02-需求与设计/07-agent/Agent-功能说明.md)、[Agent 后端 MVP](2026-11-28-Agent后端MVP.md)

## 1. 范围

P1 首项：Agent 工作台流式回合此前刷新即丢 live 流、无停止、无自动标题。本批让服务端回合脱离 HTTP 请求生命周期运行，事件经 StreamManager 缓冲，客户端可断点续流；新增停止与首轮自动标题。复用聊天面已有的 `continue-stream` / `stop` / session-title 事件与 StreamManager 基础设施，不改 SSE 事件协议。

## 2. 实现

### 2.1 后端

- `AgentWorkspaceChat`（`internal/handler/session/agent_workspace.go`）：回合改为独立 goroutine + 可取消 ctx；**落库移入 goroutine**（`RunTurn` 返回后统一 `completeAssistantMessage`），客户端断开不再提前标记完成；停止事件只取消 ctx，由 goroutine 落部分答案（`StreamedAnswer()` 取已流式累计的 answer segments）。注册 `startStopWatcher`，断线后从 StreamManager 轮询 stop 事件也能取消（与聊天面一致）。
- 标题：新建 Agent 会话默认标题改为空串（`agent_workspace.go`），`AgentWorkspaceChat` 对空标题或历史默认「新会话」的会话调用 `GenerateTitleAsync`（异步小模型，失败保留空标题），标题事件经 `AgentStreamHandler.handleSessionTitle` 写入 StreamManager；SSE 等待标题最多 3 秒。
- 前端渲染断点：实测 SSE 帧键为 `response_type`，而 `AgentWorkspaceStreamEvent` 解析读 `type`——此前 live 渲染实际依赖历史回放兜底。已在 `api/agent-workspace` 增加 `toAgentStreamEvent` 归一化，这是本轮功能成立的前提。

### 2.2 前端（AgentWorkspace）

- `resumeAgentWorkspaceStream(sessionID, messageID)`：GET `/api/v1/sessions/continue-stream/:id?message_id=`，与发送流共用 `applyTurnEvent` reducer。
- 选会话/刷新后 `loadMessages` 检测最后一条 assistant `is_completed=false` → 自动续流；续流期间隐藏该条历史消息（由 liveTurn 渲染，避免重复），完成后 `finishTurn` 重新拉取历史。
- 停止按钮：流式中显示「停止」（危险色描边），POST `sessions/:id/stop`；收到 stop 帧提示「已停止生成」并延迟 600ms 重载（给后端落库留时间）。
- 标题：`session_title` 事件更新工作区会话列表与当前会话；会话标题为空时列表显示「未命名会话」。

## 3. 验证（5173 + 热重载后端，真实模型）

- 端到端 1（UI）：发送 20 点长回答 → 流式中刷新页面 → 重新进入会话自动续流，回合正常完成，历史答案 1307 字；流式中「停止」按钮存在。
- 端到端 2（UI）：第二轮生成中点击「停止」→ toast「已停止生成」、流结束；首轮自动标题生成「操作系统I/O系统构成与演进详解」并出现在左侧会话列表。
- 端到端 3（API）：流式 84 字符后调用 stop → 2.5s 后历史最后一条 assistant `is_completed=true`、content 133 字（部分答案已落库）。
- `type-check`、`check-i18n`（缺失 0）通过；测试工作区已删除（DELETE 200）。
- 未提交、未重建镜像。

## 4. 边界

- 停止后的历史只保留部分**答案文本**；停止时的 agent_steps（思考/工具卡）不随历史回放（live 期间可见，重载后不显示）。
- 续流依赖 StreamManager 事件缓冲的 TTL；缓冲过期后 `continue-stream` 404，前端回退为直接加载历史。
- 标题生成使用会话当前模型（`SummaryModelID`），模型不可用时保留空标题（列表显示「未命名会话」）。
- 多端同时挂流未做合并（两端各自回放 StreamManager，可同时看到同一流）。
