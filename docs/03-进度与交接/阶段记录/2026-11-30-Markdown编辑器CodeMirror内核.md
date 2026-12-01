# Markdown 编辑器内核升级（CodeMirror 6，进行中）

> 状态：重构中
> 最后更新：2026-12-01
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

### 4.2 纯函数命令层（已写、18 项测试通过）

新增 `frontend/src/components/markdown/editor/markdownEditorCommands.ts`：

- `toggleInline`：先查选区外完整标记对，再查选区内标记对，命中即删除，否则包裹；一元星号按 CommonMark 嵌套做奇偶判断（斜体只摘一层，加粗摘两层且保留外层斜体），避免把 `**bold**` 撕成半个 marker；半截标记只补缺失一侧，不嵌套。
- `toggleLinePrefix`：H2/无序列表/引用的逐行切换，保留缩进、空行不动，多行整块 toggle；H2 替换其他标题级别，列表把有序/无序统一为 `- `。
- `toggleCodeBlock`：选区或光标所在围栏内则去围栏，否则按行包裹；空行插入占位代码块。
- `scanHeadings`：ATX 标题大纲，跳过围栏代码块，清理尾部 `##`。
- `minimalChange`：外部值回写用单区间最小 diff，纯回声返回 `null`。

新增 `markdownEditorCommands.test.ts`（node:test），覆盖：加粗二次取消、选区含 marker、斜体与加粗互不误判（含 `**bold**`、`***bold italic***`、紧贴 marker）、`[[wiki]]` 完整/半截标记、空选区占位、H2 切换/替换/取消、多行列表与引用、缩进保留、代码块往返与光标在围栏内去围栏、围栏内标题不入大纲、minimalChange 边界。

2026-12-01 首次运行，16 项中 3 项失败，已修复：

- `toggleInline` 增加空光标包围对解包（`enclosingPairEdit`）：光标贴在完整标记对内侧时按加粗/斜体移除该层标记，不再落入"补全另一侧"分支产生 `****bold**`；斜体按星号游程奇偶判定，`***bold***` 光标在内按加粗只摘粗体层得到 `*bold*`。
- `toggleCodeBlock` 解包改为移除关闭围栏前的换行（围栏后仅有文档末尾换行时一并移除），包裹→解包可精确往返，不再残留尾随 `\n`。
- 补 2 个用例（空光标斜体对、粗斜体嵌套）后 18/18 通过，`type-check` 通过。

## 5. 已完成：扩展层、组合式与组件接线（2026-12-01）

1. `markdownEditorExtensions.ts`：GFM `markdownLanguage` 高亮（`HighlightStyle`，颜色走 `--md-ed-*` 变量）、行号/当前行、history、标题-only `foldService` + `foldGutter`（▾/▸）、wiki `MatchDecorator` 装饰、搜索词 `StateField` + 匹配装饰插件、`EditorView.theme`（光标/选区/折叠占位/搜索面板）。
2. `useCodeMirror.ts`：单 `EditorView` 跨编辑/分屏/预览复用（`v-show` + `requestMeasure`）；readonly `Compartment`；`ExternalSync` 注解 + `Transaction.addToHistory.of(false)` 隔离外部回写；IME 组合期只保留最新 pending 值、`compositionend` 补发；Mod-B/I/F 与 Tab（单光标 2 空格、单行/多行整体缩进）；外部回写走 `minimalChange` 单区间 diff；`jumpToLine` 先对覆盖位置的折叠派发 `unfoldEffect`。
3. `MarkdownEditor.vue`：移除 textarea/覆盖层/gutter DOM 与旧高亮逻辑，接线 CM6；保留头部三态、搜索替换条（计数/上下跳/替换/全部替换，匹配装饰由 CM 插件渲染）、分屏拖拽与双向滚动联动、预览、大纲、`coordsAtPos` 浮条、状态栏、`<900px` 响应式与全部对外 props/emits；父组件草稿/提交/409 链路不变。
4. 验收工具：新增 dev-only 验收页 `/platform/dev/editor`（`MarkdownEditorTestPage.vue`，仅 DEV 路由）与 `scripts/acceptance/browser/markdown_editor_acceptance.js`（puppeteer-core，无鉴权、不写真实草稿）。
5. 预览阅读视图（同日 owner 反馈"预览太简陋、表格未渲染、标题层级无区分"后重构）：`documentPreviewMarkdown.ts` 增加表格滚动包装（`md-table-wrapper`）、任务清单勾选框（`md-task` span，替代被 DOMPurify 剥离的 input）、代码块语言类名；新增全局样式表 `src/components/markdown/markdown-preview.less`，按 Obsidian 阅读视图实现——六档字号阶梯（1.802/1.602/1.424/1.266/1.125/1em）与 owner 2026-12-01 确认的彩色层级调色板（h1 主色、h2 主色 70% 淡化+发丝线、h3 蓝灰 #53707f/暗色 #9fb6c4、h4 墨色、h5/h6 灰化）、标题 emoji 图标经 emoji 字体栈 + `font-variant-emoji: emoji` 强制彩色（不受标题色影响）、表格 `width:100%` 撑满渲染栏、表格边框/表头底色/对齐、`==highlight==`（Obsidian/Typora 扩展）预览渲染为 `<mark>` 且源码模式 `cm-md-mark` 装饰（2026-12-01 修复：tokenizer 未对内部文本执行 inline 词法导致空 `<mark>`，已用 `lexer.inlineTokens` 修复），DOMPurify 允许 `mark`/`kbd`/`data-mermaid`、引用左侧色条、任务勾选框、行内/块级代码与 highlight.js 明暗双色板、链接/分隔线/kbd/details/KaTeX。修复暗色变量失效：原 scoped `:global(html[theme-mode='dark']) .md-editor` 被编译为 html 根规则，输给 `.md-editor` 自身声明；改为全局样式表内显式覆盖，并在 Agent 工作台暗色块补充 `:deep(.md-editor)` 映射到 `--ag-*` 高对比 token（原暗色下编辑器纸面被 `--w-agent-surface`（仅亮色）强制为白色，白字白底）。
6. 真实页面联调（2026-12-01）：新增 `scripts/acceptance/browser/markdown_editor_real_pages_acceptance.js`（知识库详情）、`markdown_editor_agent_acceptance.js`（Agent 工作台）与 `markdown_editor_it_cleanup.js`（清理临时草稿/文档/知识库/工作区）。用 API 创建临时库与手工 Markdown 文档（含表格/任务清单），走真实登录与真实后端。知识库详情 14 项全过：打开文档默认分屏、1.2s 草稿自动保存、刷新恢复草稿、提交生成 `user_edit` 版本并清空草稿（服务端同步重切入库约 4–5s）、成功 toast「已提交并重新入库」、构造过期 base 触发 409「版本冲突」弹窗、点「加载最新版本」回填服务端内容、冲突后继续编辑正常；Agent 工作台 11 项全过：点击目录文档展开编辑器、草稿保存、刷新恢复、标签行「提交」、提交后编辑器保持打开并回显新内容；两页控制台/页面错误 0（预期 409 网络日志除外），明暗截图与目视检查通过，临时数据已全部清理（`kbStillListed=false`）。

## 6. 验证

- **2026-12-01**：命令层单测 18/18、`npm run type-check`、`check-i18n`（缺失 0）、生产 `build`（1m23s）通过。`vendor-editor` 分包 526.94 kB / gzip 182.94 kB，超 150 KB gzip 告警线，已记录（后续可懒加载或裁掉 GFM 扩展后再评估）。
- **2026-12-01 浏览器验收（5173 + puppeteer，44 项全过，控制台 0 错误）**：CM6 挂载/行号/高亮；点击落点与状态栏行号；外部回写不进撤销栈；加粗二次取消（全选与选区各有断言）；撤销；Tab 2 空格与撤销；搜索计数 1/7 与匹配装饰；替换与撤销；大纲 7 项；标题折叠（35→1 行）；大纲跳转自动展开并落到第 17 行；**阅读视图**：表格包装 + solid 边框 + 撑满渲染栏 1126/1126px、表头 600 字重、标题字号 27.03 > 24.03 > 21.36 > 15、emoji 强制彩色呈现（font-variant-emoji=emoji）、`==高亮==` 转 `<mark>`（背景 accent-soft）与源码 `cm-md-mark` 装饰、callouts（`> [!note] 提示` 渲染卡片）、mermaid 围栏渲染为 SVG、`[[wiki]]` 徽标 ×2 与 `![[image]]` 嵌入图、任务勾选框 2/1；浮条（键盘选区，合成双击不触发 CM6 选词属工具限制）；问 Gaze；只读拦截输入；5000 行首击键 187–235ms；分屏渲染预览且单实例跨模式；暗色纸面 `#151b23` 生效；800px 无溢出；CDP IME 合成提交；页面异常 0。截图在 `%TEMP%/wellread_accept/markdown-editor-*.png` 与 `markdown-reading-table-{light,dark}.png`。
- **2026-12-01 真实页面联调（5173 + puppeteer + 真实后端，知识库详情 14 项 / Agent 工作台 11 项全过）**：临时库/文档由 API 创建并清理（无残留）。知识库详情：打开文档默认分屏（真实内容含表格/任务清单，阅读视图渲染正常）、输入触发 1.2s 草稿保存、刷新恢复、提交生成 `user_edit` 版本并清空草稿（服务端同步重切约 4–5s，测试等待 40s）、成功 toast、过期 base 409 弹窗「版本冲突」→「加载最新版本」回填、之后继续编辑正常；截图 `real-editor-kb-{open,preview,409}.png`。Agent 工作台：点击目录文档展开编辑器、草稿保存/刷新恢复、标签行提交、提交后编辑器保持打开并回显新内容；截图 `real-editor-agent-{open,submitted}.png`。两页控制台 0 错误、页面异常 0（预期 409 网络日志除外）。环境限制：联调中途 Docker Desktop 引擎 API 返回 500，`docker desktop stop` 后重启恢复（容器与绑定挂载未丢失，6151/6152 恢复 200），与编辑器无关。
- **待手动验收**：`markdownKeymap` 回车续写的实际手感、真实输入法环境；owner 交互与视觉签收。完成后才进入 P0-C 镜像重建。

## 7. 边界与已知差距

- 线上 `6151` 前端镜像仍是旧 textarea + 覆盖层实现；5173 已切换 CM6。未提交、未重建镜像、未做 owner 视觉/交互签收，不得按已部署能力宣传。
- 预览继续使用 `renderDocumentPreviewMarkdown`（marked + marked-katex + highlight.js + DOMPurify），不在本批替换。
- 技能页、精读报告与手工编辑器本批不迁移；技能页仍使用旧布局与自研编辑区。
- 明确不做：双链悬浮/反链面板、AI 自动回写、图片粘贴、多标签、多光标。
- 阅读视图语法覆盖：CommonMark + GFM（标题/表格/任务清单/删除线/自动链接）、KaTeX、`==高亮==`、**callouts**（note/info/tip/success/question/warning/danger/example/quote，支持 `-`/`+` 折叠）、**mermaid**（围栏渲染 SVG）、**`[[wiki]]` 徽标与 `![[image]]` 嵌入**（图片扩展名渲染为图，其余为徽标）；源码模式对 `[[wiki]]` 与 `==高亮==` 有装饰。**不支持**：脚注（`[^1]`）、上下标、定义列表、`%%` 注释；`[[wiki]]` 暂无跨文档跳转（徽标仅展示）；`![[image]]` 相对路径取决于资源是否可访问；编辑器预览不剥离 frontmatter（知识库阅读视图会剥离）；表格外层滚动仅在预览生效。无效 mermaid 在控制台报错并保留源码块。
- Setext 标题（`===`/`---`）与现实现一致不识别、不折叠。
- `markdownKeymap` 会带来列表/引用回车续写与 Backspace 删除列表标记，属行为变化，需 owner 验收确认；Tab 采用单光标 2 空格、单行/多行整行缩进。
- 大文档 5000 行首击键实测 218–235ms（headless），如后续体感慢可为预览加防抖或虚拟化评估，不改草稿 1.2s。
- 搜索匹配上限 500 条装饰、匹配计数上限 1000 条；超出只影响导航序号，不影响替换全部。
