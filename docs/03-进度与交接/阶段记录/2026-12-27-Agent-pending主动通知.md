# Agent pending 主动通知 P1-E（2026-12-27）

> 状态：当前（源码与验证完成；未重建镜像）
> 最后更新：2026-12-27
> 目标读者：前端、后端、测试
> 关联：[当前进度](../当前进度.md)、[验证记录](../验证记录.md)、[Agent 功能说明](../../02-需求与设计/07-agent/Agent-功能说明.md)

## 范围与改动

- owner 对齐：会话 pending 列表返回该会话全部状态任务（含终态，替代逐条 `getAgentPending`）；读取时过期归一执行完整终态副作用（持久化 expired + 终态系统消息 + 计划步骤阻塞）；SSE 连接首帧发当前快照避免 GET 与 SSE 建立间隙漏事件。
- 后端：`AgentPendingRepository` 新增 `ListBySession`（全部状态、按创建时间升序）与 `ExpireIfPending`（条件更新，避免并发重复终态副作用）；`AgentPendingService` 新增 `ListBySession`，抽取 `expirePendingTask` 供 `ListBySession`、`Get`、`Confirm` 过期分支与 `PurgeExpired` 共用。
- 新增接口：`GET /api/v1/agent-workspace/sessions/:id/pending`（返回 `data.pending`）；`GET /api/v1/agent-workspace/sessions/:id/events`（SSE：首帧 `pending_snapshot`，之后 1s 轮询会话任务状态、状态首次进入终态时推 `pending_terminal`，15s 心跳）；均校验自有 Agent 工作区会话。
- 前端：新增 `listAgentSessionPending` / `streamAgentSessionPendingEvents`；Agent 工作台监听当前会话切换，拉一次列表后建立 SSE 订阅，快照与终态事件更新 `pendingMap`，终态 applied 刷新文档/版本/计划，其余终态刷新当前计划；移除消息加载时 `syncPendingStatusesFromMessages` 的 N+1 查询；会话切换/卸载关闭旧连接；SSE 网络错误自动重连，400/401/403/404 停止。
- Swagger 重新生成。

## 验证

- 后端测试：新增 `TestListBySessionNormalizesExpiredPendingTasks`（仅归一当前会话过期任务、重复读幂等、`Get` 同样归一）与 `TestExpirePendingTaskNoOpForFutureOrTerminal`；容器 `go test ./internal/application/repository ./internal/application/service ./internal/handler/session ./internal/router -count=1` 通过（service 29.122s）；`go test ./docs` 通过。
- 前端：`vue-tsc --build` 通过；`check-i18n` 缺失 0。
- 真实 dev 库冒烟：`GET /sessions/ed1569e9.../pending` 返回 200（applied 历史任务）；SSE 取到 `pending_snapshot`（3 条）；临时插入 10s 后过期任务后收到 `pending_terminal`（expired），随后清理测试任务与产生的终端消息。
- 5173 浏览器：打开 Agent 工作台会话触发 `/sessions/:id/pending` 与 `/sessions/:id/events` 均 200，页面 0 报错。
