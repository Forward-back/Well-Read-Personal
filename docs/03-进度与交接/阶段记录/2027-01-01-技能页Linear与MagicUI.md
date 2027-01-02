# 技能页 Linear 与 Magic UI（2027-01-01）

> 状态：当前
> 最后更新：2027-01-01
> 目标读者：前端、设计、产品
> 关联：[当前进度](../当前进度.md)、[技能](../../02-需求与设计/06-技能/技能.md)、[界面规范](../../02-需求与设计/00-通用与界面/界面规范.md)、[ADR 0020](../../06-架构决策/0020-Linear设计系统推广范围与页面例外.md)

## 1. 本批范围

按 ADR 0020 把技能页（`/platform/skills` 的目录、详情、编辑三个视图）并入 Linear 与 Magic UI。审查后与 owner 对齐四件事：完整 Linear + Magic UI；Magic UI 挂在目录标题、「添加技能」按钮与详情调用数；目录整行可点进详情；共享 `MarkdownEditor` 状态栏 11.5px 改为 12px，全站一起改。

## 2. 落地内容

- `frontend/src/views/skills/Skills.vue`：`--skp-radius-card` 8→4px（卡片、面板、字母块、控件统一 4px），预览 `pre` 8→4、`img` 6→4；`--skp-danger` 改 `var(--td-error-color-7, #c9353f)`（亮色 #c9353f、暗色 #de6670，对各自画布约 5.0 / 5.33）；`.skp-btn`、`.skp-skill-row`、`.skp-skill-cell`、`.skp-fullscreen-btn` 的 hover 收进 `@media (hover: hover) and (pointer: fine)`；`.skp-btn` 补背景/边框/文字/transform 过渡与 `:active:not(:disabled)` 的 `scale(0.98)`；开关从 `transition: 0.2s` 加 `left` 位移改为 `transform: translateX()` 加显式属性过渡；新增 `prefers-reduced-motion` 关掉过渡与按压缩放。
- `frontend/src/views/skills/SkillCatalogView.vue`：PageTopbar 标题槽换 `MagicBlurFade`（0.25 秒）；「添加技能」按钮外包 `.magic-beam-target` 挂 `MagicBorderBeam`（`--skp-accent` → `--skp-accent-deep`）；目录行与网格卡整行可点进详情，操作区用 `@click.stop` 拦住；行与卡补 `cursor: pointer`；筛选按钮补 `aria-pressed`，列表/网格切换补 `aria-label` 与 `aria-pressed`，搜索框补 `aria-label`。
- `frontend/src/views/skills/SkillDetailView.vue`：近 30 天调用次数换 `MagicNumberTicker`（颜色 `--skp-accent-deep`）；开关补 `role="switch"` 与 `aria-checked`，轨道加 `data-accept-circle` 登记为功能形状（胶囊保留）；调用趋势加 `hasUsage`，12 周全 0 时显示「近 12 周暂无调用。」空态，不渲染空坐标系；趋势条容器 `role="img"` 加 `aria-label`，x 轴标签 `aria-hidden`。
- `frontend/src/components/markdown/MarkdownEditor.vue`：状态栏 11.5→12px（技能、知识库、智能体、精读共用）。
- i18n：新增 `skillCatalog.trendEmpty`（`zh-CN.ts` 与 `en-US-extra.ts`）。

## 3. 验证

- 5173 审计 `--prefix=sk3`，目录/详情/编辑 × 亮暗六组：`rOver4=0`、`textUnder12=0`、`lightOnDark=0`、`floatShadow=0`，静态阴影只有壳层 `app-window`，控制台 0 错误。修前目录 `rOver4=4`、详情 `rOver4=4`、编辑 `rOver4=1` 且 `textUnder12=2`（共享编辑器状态栏 11.5px）。
- DOM 实测：目录 `magic-blur-host=1`、`magic-beam-host=1`；点行正文可进详情；详情 `magic-number-host=1`、开关 `role="switch"`/`aria-checked="true"`、危险文字 `rgb(201, 53, 63)`；点「编辑」按钮直接进编辑页不串详情；编辑器状态栏 `font-size: 12px`。
- `npm run type-check` 通过；`npm run check-i18n` 缺键 0；`npm test` 667 / 0 失败；`npm run build` 通过；`node scripts/check-doc-links.mjs` 0 断链。

## 4. 待办

- 等 owner 视觉签收后再提交；未重建镜像。
- 技能页文案审查已做，见[技能页文案审查](2027-01-01-技能页文案审查.md)。
- 剩余页面：智能体、设置、帮助。
