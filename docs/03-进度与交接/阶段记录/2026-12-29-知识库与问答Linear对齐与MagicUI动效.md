# 知识库与问答 Linear 对齐与 Magic UI 动效（2026-12-29）

> 状态：当前（源码与 5180 热挂载验证完成；未提交、未重建镜像；其余页面后续）
> 最后更新：2026-12-29
> 目标读者：前端、产品、测试
> 关联：[当前进度](../当前进度.md)、[验证记录](../验证记录.md)、[界面规范](../../02-需求与设计/00-通用与界面/界面规范.md)

## 1. 对齐与边界

- owner 任务书：Linear 的 `DESIGN.md` 作为全局设计系统，GitBook `DESIGN.md` 只作阅读/编辑参考；阶段一落地设计系统，阶段二接入 Magic UI 动效。先以知识库页面为样板，再推广其余页面；本日完成知识库与问答，其余页面留后续。
- owner 对齐确认：保留默认主操作色亮绿 `#07c05f`，只清硬编码绿色；圆角严格 ≤4px；登录页不动；只改 UI 层，不动业务逻辑与数据结构；阶段二破例引入 React + `motion`，仅承载 Magic UI 动效，不替换 TDesign。
- 动效约束：每个页面 2-3 处，且必须组合多种组件；禁止精读正文区与问答输入框内动画；禁止 Meteors、粒子、弹跳等夸张特效；所有动画尊重 `prefers-reduced-motion`；颜色使用设置里的强调色或可自定义 props。

## 2. 阶段一：Linear 设计系统（知识库 + 问答）

- 新增 `frontend/src/assets/theme/linear-feature.css`（由 `knowledge-linear.css` 改名），作用域 `.app-shell:is([data-feature="knowledge"], [data-feature="chat"])`：
  - 亮色保留 UI 设置的画布 `--w-detail-bg`；surface `#ffffff / #f5f6f7 / #eceef1`；发丝线 `#e1e4e8 / #cfd3d9`；墨色 `#0d0e11 / #4b5058 / #6b717a`。
  - 暗色画布 `#010102`；surface `#0f1011 / #141516 / #18191a`；发丝线 `#23252a / #34343a`；文字 `#f7f8f8 / #d0d6e0 / #8a8f98`。
  - 知识库与问答的 `--w-card-radius / --w-control-radius / --w-panel-radius` 统一 4px。
- 圆角：全局 TDesign `--td-radius-medium/large/extraLarge/round` 改 4px；AppShell 应用窗 `10→4`、头像按钮 `8→4`、移动导航 `16/8/6→4` 等；知识库与问答范围内大圆角批量改 4px（含输入框、会话栏、工具结果卡、聊天 Markdown 与引用样式）。
- 去硬编码品牌绿：知识库内 `rgba(7,192,95,…)`、`#07c05f`、`#5edb95` 改 `--td-brand-color` / `color-mix`；问答工具结果与 Gaze 编辑结果同改；`AppShell` 侧栏光晕、头像 hover、移动导航与 `SessionDrawer` 的 `--w-green-*` 改 `--w-page-accent*`；知识库图谱文档节点默认绿改 Linear 薰衣草蓝 `#5e6ad2`（暗色 `#828fff`）。
- 去静态阴影：知识库卡片/列表/数据源卡片、问答输入容器与标题图标等；浮层与模态阴影保留。
- 知识库详情页筛选图标激活与面包屑 hover 不再使用 `--td-success-color`，改主操作色；成功态/完成态保留语义色。
- 已知边界：真实正圆（`border-radius: 50%` 状态点/单选/图例点）保留；亮色画布继续跟随 UI 设置。

## 3. 阶段二：Magic UI 动效

- 依赖：`react`、`react-dom`、`motion`、`@types/react`、`@types/react-dom`；`vite.config.ts` 新增 `vendor-magic` 分包；`main.ts` 引入 `magic-ui.css`。
- 组件来源：Magic UI 仓库 `apps/www/registry/magicui/{border-beam,animated-shiny-text,blur-fade,number-ticker,shine-border}.tsx`，适配为 `createElement` 写法，经 Vue 包装组件动态挂载 React island；React 仅用于动效组件。
- 新组件：`BorderBeam`、`AnimatedShinyText`、`BlurFade`、`NumberTicker`、`ShineBorder`，均支持颜色 props；默认颜色为 `var(--td-brand-color)` 或继承文字色；`prefers-reduced-motion: reduce` 时跳过 React 挂载或关闭动画。
- 每页位置与触发：
  - **知识库列表**：`BorderBeam` 环绕顶栏新建按钮（`size=30`、`duration=5s`、`borderWidth=1`）；`AnimatedShinyText` 顶栏副标题（`shimmerWidth=120`、8s 循环）；`BlurFade` 顶栏标题（挂载入场）。
  - **知识库详情**：`BorderBeam` 环绕“添加文档”按钮（同上）；`AnimatedShinyText` 详情副标题（`shimmerWidth=140`、8s 循环）；`NumberTicker` 左侧目录树根节点文档数（滚入视口后从 0 滚动到目标值）。
  - **问答新会话**：`BorderBeam` 环绕会话栏“新建对话”按钮（`size=34`、`duration=5s`）；`AnimatedShinyText` 欢迎标题（`shimmerWidth=160`、8s 循环）；`BlurFade` 顶栏“问答”标题（挂载入场）。
  - **问答会话详情**：`BorderBeam` 会话栏“新建对话”按钮；`AnimatedShinyText` `ChatHeader` 会话标题（`shimmerWidth=120`、8s 循环）；`ShineBorder` `ChatHeader` 更多菜单按钮（`duration=6s`、`borderWidth=1`）。
- 问答输入框内无动画（`inputAnimations=0`）。

## 4. 验证

- `npm run type-check`：通过。
- `npm run check-i18n`：缺失 0（既有 en-US-only 企业残留 1229 不属本批）。
- `npm test`：631 通过，0 失败。
- `npm run build`：最终状态通过；`vendor-magic` 379.44 kB / gzip 125.01 kB，动态加载。
- 5180 浏览器审计（puppeteer，临时会话已清理，0 控制台错误）：
  - 知识库列表：`radiusOver4=0`、`borderBeam=1`、`shinyText=1`、`blurFade=1`。
  - 知识库详情：`radiusOver4=0`、`borderBeam=1`、`shinyText=1`、`numberTicker=1`。
  - 问答新会话：`radiusOver4=0`、`borderBeam=1`、`shinyText=1`、`blurFade=1`、输入框动效=0。
  - 问答详情：`radiusOver4=0`、`borderBeam=1`、`shinyText=1`、`shineBorder=1`、输入框动效=0。
  - 主色切 `#5e6ad2`：品牌绿计算命中 0；暗色实测窗口 `rgb(1,1,2)`、surface1 `#0f1011`、surface2 `#141516`、stroke `#23252a`、ink `#f7f8f8`。
- 环境记录：5173 被另一项目 GuideSense Overlay 的 Vite 占用（`E:\Self_Projects\GuideSense\src\renderer\overlay`），本批验证与热挂载使用 `http://127.0.0.1:5180`。

## 5. 文件范围（工作区未提交）

- 新增：`frontend/src/assets/theme/linear-feature.css`、`frontend/src/assets/theme/magic-ui.css`、`frontend/src/components/magicui/`（`BorderBeam.ts`、`AnimatedShinyText.ts`、`BlurFade.ts`、`NumberTicker.ts`、`ShineBorder.ts`、`MagicBorderBeam.vue`、`MagicShinyText.vue`、`MagicBlurFade.vue`、`MagicNumberTicker.vue`、`MagicShineBorder.vue`、`utils.ts`）。
- 全局：`frontend/src/main.ts`、`frontend/src/assets/theme/theme.css`、`frontend/src/views/shell/AppShell.vue`、`frontend/src/components/layout/PageTopbar.vue`、`frontend/src/components/layout/SessionDrawer.vue`、`frontend/vite.config.ts`、`frontend/package.json`、`frontend/package-lock.json`。
- 知识库：列表/详情/设置/图谱相关组件与共享 `doc-content.vue`、`KBInfoPopover.vue`、`knowledge-processing-timeline.vue`、`KbFolderTree.vue`、`KnowledgeBaseList.vue`、`KnowledgeBase.vue` 等（详见 `git diff --stat`）。
- 问答：`views/chat/**`、`views/creatChat/creatChat.vue`、`ChatHeader.vue`、`Input-field.vue`、`ChatReferencesDrawer.vue`、`components/chat/*`、`components/css/chat-*.less`、`chat-citations.test.mjs`。
- 整体 `git diff --stat`（未提交，含上述未跟踪文件前的 tracked 变更）：76 文件，+536 / −358；未跟踪新文件另计。

## 6. 后续与已知限制

- 其余页面（首页落地页、精读、复习、技能、智能体、设置、帮助等）本批未做，留后续按 owner 指定顺序继续。
- 登录页按 owner 要求不动。
- 未重建前后端镜像、未提交、未做 owner 视觉签收。
- 动效 React 分包约 124 kB gzip，首次进入知识库/问答时动态加载；已使用 reduced-motion 兜底。

## 7. OCR 审查与修复（2026-12-30）

- 范围：工作区模式 87 文件（+2327/−367），`--audience agent`、无 analysis；45 条 finding（high 4 / medium 13 / low 28），~7.99M tokens，输出至 `backups/ocr-20261230-linear-magicui.md`（gitignore）。
- magicui：`MagicShinyText` 改纯 Vue CSS shimmer 并删除 `AnimatedShinyText.ts`（修标题重复与 scoped 样式失效）；新增 `useReactIsland` 共享 composable（动态 import try/catch 降级、reduced-motion、挂载后移除 fallback），重写 `MagicBlurFade` / `MagicNumberTicker` / `MagicBorderBeam` / `MagicShineBorder`；`NumberTicker` 修起始值闪烁与 `decimalPlaces` 变更后卡住、嵌套三元展开、`formatNumber` 移入 `utils.ts`；`BlurFade` 去冗余 transition；`ShineBorder` 默认时长 8、去未用 `--border-width`、React 根改 `span`；`magic-ui.css` 去死规则、reduced-motion 遮罩加 `!important`。
- 令牌与样式：`linear-feature.css` 亮色选择器补 `html[theme-mode="light"]` 提高特异性、ink 跟随 `--w-detail-text-*` 覆盖；`html[theme-mode="dark"]:has(.app-shell:is(...))` 为 body 浮层（`.t-dialog__ctx`/`.t-popup`）镜像暗色 Linear 令牌；`KbFolderTree` 数字显式占位色 + `:deep(.kb-folder-row__count)`（hover 隐藏同步）；`KnowledgeBaseList` 恢复 `PageTopbar` title/meta prop 保 tooltip；`tool-results` `@card-radius` 4px；`DocumentListView`/`datasource-surface` 走 radius token；`Input-field` 内缘 3px、聊天内按钮 2px；`WebFetchResults` 成功态底色改 success；`GazeBrowser` 视图切换轨道改 `secondarycontainer`；去 `DataSourceSyncLogs` 阴影、`DataSourceSettings` 死 `box-shadow`、`KnowledgeBase` 无效 hover 边框；补 6 处 `!important` 空格。
- 测试：`chat-citations.test.mjs` 断言限定 `:deep(.citation)` 块；新增 `magicui.test.ts` 4 项（运行时降级、ticker 起始值、ShinyText 无 React、根元素 using phrasing content）。
- 未采纳：`GazeBrowser` 空态 64px 圆形 50%→4px 为 owner「圆角 ≤4px」规则下有意为之，保留。
- 验证：`vue-tsc --build` 通过、`check-i18n` 缺失 0、`npm test` 635 全过、`npm run build` 通过（`vendor-magic` 379.44 kB / gzip 125.01 kB）；未做浏览器复验、未重建镜像。
