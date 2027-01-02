# 智能体页 Linear 与 Magic UI（2027-01-01）

> 状态：当前
> 最后更新：2027-01-01
> 目标读者：前端、设计、产品
> 关联：[当前进度](../当前进度.md)、[界面规范](../../02-需求与设计/00-通用与界面/界面规范.md)、[Agent 功能说明](../../02-需求与设计/07-agent/Agent-功能说明.md)、[ADR 0020](../../06-架构决策/0020-Linear设计系统推广范围与页面例外.md)

## 1. 本批范围

先用 impeccable 检测器、5173 亮暗审计（ag1/ag2）与 emil 动效检查审智能体页，再与 owner 对齐四件事：保留 GitHub Primer 亮暗配色与三栏布局，只把控件层并入 Linear；Magic UI 三处挂在目录标题、聊天头「新建会话」与计划卡进度；选中行的 3px 左色条全部保留；空态说明放宽到 340px。

## 2. 落地内容

`frontend/src/views/agent/AgentWorkspace.vue`：

- 圆角：`.agent-chat__empty-icon` 8→4px、`.agent-composer__box` 6→4px、输入框 `6px 6px 0 0`→`4px 4px 0 0`、`.agent-mode-popover` 6→4px、`.agent-plan-card` 6→4px。
- 交互：28 条 hover 规则收进 `@media (hover: hover) and (pointer: fine)`，其中 6 条与 `focus-visible` / `focus-within` 合写的拆开，焦点状态常驻、只把 hover 分流；`.agent-btn`、`.agent-icon-btn`、`.agent-bar-btn`、`.agent-send`、`.agent-mode-trigger`、`.agent-composer__skill` 补过渡与 `:active:not(:disabled)` 的 `scale(0.98)`；新增 `prefers-reduced-motion` 关掉过渡与按压缩放。
- a11y：目录搜索框与 composer textarea 补 `aria-label`；模式触发按钮补 `aria-haspopup="menu"` 与 `aria-expanded`，菜单加 `aria-label`，菜单项改 `role="menuitemradio"` 加 `aria-checked`。
- Magic UI：PageTopbar `#title` 换 `MagicBlurFade`；聊天头「新建会话」按钮外包 `.magic-beam-target.agent-new-session-beam`（3px 圆角）挂 `MagicBorderBeam`（`--ag-accent` → `--ag-accent-emphasis`）；计划卡进度换 `MagicNumberTicker`（`--ag-muted`）。
- 空态：`.agent-chat__empty p` 的 `max-width` 260→340px，1440 宽下不再把「令。」单独折行。
- 保留：GitHub Primer 亮/暗配色、三栏布局、选中行与 diff 行的 3px inset 左色条（检测器 `[side-tab]` 告警，按 owner 决定保留）。

## 3. 验证

- `npx impeccable detect src/views/agent/AgentWorkspace.vue`：1 条 `[side-tab]`（`.agent-tree__row.is-active`），按 owner 决定保留。
- 5173 审计 `--prefix=ag3` 亮暗：`rOver4=0`、`textUnder12=0`、`lightOnDark=0`、`floatShadow=0`，静态阴影仅壳层 `app-window`，控制台 0 错误。修前 `rOver4=3`（空态图标 8、composer box 6、textarea 6）。
- DOM 探针：`magic-blur-host=1`、`magic-beam-host=1`；搜索框与 textarea 的 `aria-label` 有值；mode trigger `aria-haspopup="menu"`；空态 p `max-width` 340px；composer box 与空态图标 4px、beam wrapper 3px。计划卡 ticker 只在计划卡渲染时挂载（默认无会话时为 0）。
- `npm run type-check` 通过；`npm test` 667 / 0 失败；`npm run build` 通过。

## 4. 待办

- 等 owner 视觉签收后再提交；未重建镜像。
- 智能体页文案还没按 oil-tone 审。
- 剩余页面：设置、帮助。
