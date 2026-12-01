# Markdown 编辑器内核升级（CodeMirror 6，进行中）

> 状态：重构中
> 最后更新：2026-11-30
> 目标读者：前端、后端、测试、产品
> 关联：[当前进度](../当前进度.md)、[Agent 功能说明](../../02-需求与设计/07-agent/Agent-功能说明.md)、[技能](../../02-需求与设计/06-技能/技能.md)、[ADR 0013](../../06-架构决策/0013-Markdown编辑器内核改用CodeMirror6.md)、[文档人工编辑与草稿](2026-11-29-文档人工编辑与草稿.md)

## 1. 范围

owner 2026-11-30 反馈 Agent 工作台文档编辑体验问题严重：点击/光标落点不准、对同一文本加粗两次会持续追加 `**`、编辑器能力简陋（撤销等基础能力缺失）。本批把全局 `MarkdownEditor` 的编辑内核从「透明 textarea + 高亮覆盖层」换成 CodeMirror 6，保留组件对外 API、草稿/提交/409 链路、预览渲染、工具栏、大纲、状态栏与「问 Gaze」。

只改全局编辑器的编辑内核与内部实现；不改后端、不迁移技能/精读等旧编辑面、不做双链反链面板/AI 回写/图片粘贴/多标签。

## 2. 旧实现根因（2026-11-30 诊断）

1. 覆盖层 `white-space: pre-wrap` 与 textarea `white-space: pre` 不一致，横向滚动不同步，点击落点与高亮行系统性错位。
2. 标题折叠只隐藏覆盖层的行，textarea 仍保留全部行，折叠后下方文本错位；行号/搜索跳转硬编码 22px 行高，字体加载或系统缩放后失准。
3. `wrapSelection` 只做包裹、不检测已有标记，加粗二次点击持续追加 `**`；`prefixLines` 无缩进/多行整块语义。
4. 受控 `value` 回写重置原生撤销栈；浮动工具条按鼠标坐标定位；IME 组合期与受控回写冲突。
5. 每次输入全量重渲染覆盖层 HTML，大文档 O(n) 开销；原生拼写检查与覆盖层互相干扰。

## 3. 选型

调研（2026-11-30，npm 实测版本，均 MIT）后选择 **CodeMirror 6**（`@codemirror/view` 6.44.2 + `@codemirror/lang-markdown` 6.5.3）：源码编辑器内核、无自带 UI，GFM/折叠/搜索/历史栈/IME/精确选区坐标均在内核内，可与现有 marked + DOMPurify + KaTeX 预览和 TDesign 视觉共存。

未选：md-editor-v3（自带预览与整套 UI，与现有渲染链重复）、Vditor / Milkdown（WYSIWYG 会规范化 Markdown，与源码优先定位冲突）。取舍见 [ADR 0013](../../06-架构决策/0013-Markdown编辑器内核改用CodeMirror6.md)。

## 4. 已完成（2026-11-30）

### 4.1 依赖与构建

- 安装 `@codemirror/state@^6.7.6`、`view@^6.44.2`、`language@^6.13.1`、`commands@^6.11.2`、`search@^6.7.3`、`lang-markdown@^6.5.3`、`autocomplete@^6.20.4`、`@lezer/highlight@^1.2.5`；未安装 `codemirror` 元包。npm 报告 23 个新增包；既有漏洞未自动修复（不在本批范围）。
- `frontend/vite.config.ts` 增加 `vendor-editor` 手动分包：`@codemirror`、`@lezer`、`style-mod`、`w3c-keyname`、`crelt` 一并归入，避免运行时小依赖漏进主 chunk。

### 4.2 纯函数命令层（已写、未运行测试）

新增 `frontend/src/components/markdown/editor/markdownEditorCommands.ts`：

- `toggleInline`：先查选区外完整标记对，再查选区内标记对，命中即删除，否则包裹；一元星号按 CommonMark 嵌套做奇偶判断（斜体只摘一层，加粗摘两层且保留外层斜体），避免把 `**bold**` 撕成半个 marker；半截标记只补缺失一侧，不嵌套。
- `toggleLinePrefix`：H2/无序列表/引用的逐行切换，保留缩进、空行不动，多行整块 toggle；H2 替换其他标题级别，列表把有序/无序统一为 `- `。
- `toggleCodeBlock`：选区或光标所在围栏内则去围栏，否则按行包裹；空行插入占位代码块。
- `scanHeadings`：ATX 标题大纲，跳过围栏代码块，清理尾部 `##`。
- `minimalChange`：外部值回写用单区间最小 diff，纯回声返回 `null`。

新增 `markdownEditorCommands.test.ts`（node:test），覆盖：加粗二次取消、选区含 marker、斜体与加粗互不误判（含 `**bold**`、`***bold italic***`、紧贴 marker）、`[[wiki]]` 完整/半截标记、空选区占位、H2 切换/替换/取消、多行列表与引用、缩进保留、代码块往返与光标在围栏内去围栏、围栏内标题不入大纲、minimalChange 边界。

## 5. 未完成（下次继续）

1. `markdownEditorExtensions.ts`：行号/当前行/历史/选区、GFM 语法高亮（CSS 变量主题）、标题-only 折叠 gutter（`codeFolding` + 自定义 gutter + `foldable`/`foldEffect`/`unfoldEffect`）、wiki `MatchDecorator` 装饰、readonly `Compartment`、搜索状态、自定义高优先级快捷键（Mod-B/I/F、Tab 2 空格与多行缩进）与 `markdownKeymap`/`defaultKeymap`/`historyKeymap`。
2. `useCodeMirror.ts`：单实例 `EditorView` 跨编辑/分屏/预览复用（`v-show`，不销毁重建）；`ExternalSync` 注解 + `Transaction.addToHistory.of(false)` 隔离外部回写；IME 组合期只保留最新 pending 值、`compositionend` 一次性应用并补发；搜索计数/上下跳转/替换；`coordsAtPos` 浮动工具条；滚动联动；大纲跳转先展开折叠；`ResizeObserver` + `requestMeasure`。
3. `MarkdownEditor.vue` 接线：移除 textarea/覆盖层/gutter DOM 与旧高亮逻辑，保留头部三态、搜索条、分屏、预览、大纲、浮条、状态栏、`<900px` 响应式与对外 props/emits；父组件草稿/提交/409 不动。
4. 验证与文档：单测、`type-check`、`check-i18n`、生产 `build`（记录 `vendor-editor` raw 与 gzip，gzip 告警阈值 150 KB）；5173 浏览器验收（含 409 回填保留撤销栈）；验证记录与 owner 视觉签收；最后更新 Agent/技能文档的「当前实现」。完成后才考虑 P0-C 镜像重建。

## 6. 验证

- **尚未验证**：命令层测试文件已写但未运行；`type-check`、i18n 检查、build 未跑；浏览器未验收；未提交、未重建镜像、未做 owner 视觉签收。
- 下次继续时先跑 `cd frontend && npx tsx --test src/components/markdown/editor/markdownEditorCommands.test.ts`，修正命令层后再进入扩展与组件接线，避免在错误命令语义上继续叠加。

## 7. 边界与已知差距

- 当前线上与 5173 仍是旧 textarea + 覆盖层实现，§2 的问题在迁移完成前依旧存在；不得把本文件当成已交付能力。
- 预览继续使用 `renderDocumentPreviewMarkdown`（marked + marked-katex + highlight.js + DOMPurify），不在本批替换。
- 技能页、精读报告与手工编辑器本批不迁移；技能页仍使用旧布局与自研编辑区。
- 明确不做：双链悬浮/反链面板、AI 自动回写、图片粘贴、多标签、多光标。
- Setext 标题（`===`/`---`）与现实现一致不识别、不折叠。
- `markdownKeymap` 会带来列表/引用回车续写与 Backspace 删除列表标记，属行为变化，需 owner 验收确认；Tab 采用单光标 2 空格、多行逐行缩进。
- 大文档（≥5000 行）需实测输入延迟与大纲扫描耗时；必要时后续为预览加防抖，不改草稿 1.2s。
