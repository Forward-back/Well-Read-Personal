# 落地页 Linear 对齐与 Magic UI（2026-12-30）

> 状态：当前（源码与 5173 验证完成，已提交 `52283831`；未重建镜像）
> 最后更新：2026-12-30
> 目标读者：前端、产品
> 关联：[当前进度](../当前进度.md)、[验证记录](../验证记录.md)、[界面规范](../../02-需求与设计/00-通用与界面/界面规范.md)

## 1. 范围与边界

- owner 确认昨日未完成 UI 重构先做首页落地页，逐页推进；沿用 12-29 口径：Linear 设计系统（圆角 ≤4px、去硬编码品牌绿、去静态阴影、Linear 中性色阶梯）+ Magic UI 动效，每页 3 处且 3 种组件。
- 保持落地页六段结构与原有文案、交互、iframe 架构图与 600px 响应式；不动业务逻辑与数据结构。

## 2. Linear 令牌与样式

- `linear-feature.css`：亮/暗令牌作用域加入 `.app-shell--landing`；暗色画布 `#010102` 同步覆盖 landing 的 `.app-window` / `.app-window__content`；TDesign 按钮/输入/文本域 4px 规则同样覆盖 landing。
- `WelcomeHome.vue` 样式改为 Linear token：中性色（面 / 发丝线 / 墨色三级）走 `--kb-surface-*` / `--kb-hairline*` / `--kb-ink*`；品牌绿与绿色 tint 走 `--td-brand-color` 与 `color-mix`，并新增本地派生 `--landing-accent-ink` / `--landing-accent-on-dark` / `--landing-accent-soft`；SVG 流动线品牌色改 CSS 变量，沙色 `#e8b86d` 保留为语义色。
- 圆角：落地页全部大圆角改 4px（按钮、输入框、chip、tab、产品预览、浮卡、Bento 卡、场景卡、图标块等）；仅 5px 状态圆点保留 `50%` 正圆。
- 阴影：移除全部静态与悬停 `box-shadow`（主按钮、输入框、产品预览、AI 气泡、浮卡、Bento 悬停、暗色产品预览）；悬停仍保留位移/边框反馈。
- 暗色块：原独立暖炭暗色值改为同一套 token 与语义色，减少两套主题分叉；蓝色/琥珀/丁香/墨色语义 tone 保留亮暗两套色值。

## 3. Magic UI 动效（每页 3 处、3 种组件）

- `MagicBlurFade`：hero 标题强调词（`hero__title-accent`，保留高亮下划线与原有标题文案结构）。
- `MagicBorderBeam`：hero 主 CTA「开始提问」按钮（`size=30`、`duration=5`、`borderWidth=1`，环绕按钮）。
- `MagicShinyText`：收尾 CTA 品牌字「WellRead」（`shimmer-width=90`、base 色 `--kb-ink`）。
- 动效均走现有 Magic UI 包装（reduced-motion 跳过 React 挂载或关闭动画）；hero 搜索输入框不加动画。

## 4. 验证（5173 热挂载 + 真实 dev 后端 6152）

- `npm run type-check`：通过。
- `npm run check-i18n`：缺失 0（既有 en-US-only 企业残留 1229）。
- `npm test`：635 通过，0 失败。
- `npm run build`：通过。
- 5173 浏览器审计（puppeteer，控制台/页面错误 0）：
  - Magic UI：`borderBeam=1`、`shinyText=1`、`blurFade=1`；hero 强调词 `随叫随到` 渲染且伪元素存在。
  - 圆角：除 4 个 5px 状态圆点（`50%` 正圆）外，无 >4px 圆角元素。
  - 版面：1440 与 600px 下 `.landing__scroll` 无横向溢出（1152/1152、528/528）。
  - 亮色：`.landing` 墨色 `#0d0e11`、窗口画布 `#f7f5f0`、主按钮 `#07c05f`（来自共享令牌）。
  - 暗色（切 `theme-mode=dark`）：`.landing` 文字 `#f7f8f8`、窗口画布 `#010102`、`--kb-ink #f7f8f8`、`--kb-surface-1 #0f1011`，Bento 卡片背景 `#0f1011`、边框过渡完成后回落到 Linear 发丝线。
- 未做：owner 视觉签收；前端镜像重建（按 owner 决定，等所有前端页面重构完成后统一重建）。

## 5. 后续

- 其余页面按 owner 指定顺序继续（逐页推进）：精读、复习、技能、智能体、设置、帮助等。
- 落地页无独立功能主操作色设置项，沿用共享默认主色（`--td-brand-color`），后续如需可接入 UI 设置。
- 镜像时机（owner 2026-12-30 确认）：能在 5173 热挂载 + 6152 后端热重载验收的改动不重建前后端镜像；前端页重构未完成不重建前端镜像，全部页面完成并签收后再统一重建；后端仅在签收后或有必须部署的改动时重建。本批未重建镜像。
