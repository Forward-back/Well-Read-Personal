---
status: accepted
---

# Markdown 编辑器内核改用 CodeMirror 6

## 背景

全局 `MarkdownEditor` 原先用「透明 textarea + 高亮覆盖层」自研：覆盖层与 textarea 的 `white-space` 不一致、横向滚动不同步、折叠只隐藏覆盖层、跳转硬编码 22px 行高，导致点击/光标落点系统性错位；包裹命令不检测已有标记，加粗二次点击持续追加 `**`；受控回写重置原生撤销栈，IME 与回写冲突。2026-11-30 owner 要求改用成熟开源 Markdown 编辑器内核。

## 决策

1. **编辑内核改用 CodeMirror 6**（`@codemirror/view` + `@codemirror/lang-markdown`），直接接入现有 Vue 组件，不引入带 UI 的编辑器组件。
2. **保留外壳与渲染链**：`MarkdownEditor` 的对外 props/emits、头部三态、搜索条、分屏、大纲、浮动工具条、状态栏、草稿/提交/409 链路与 `renderDocumentPreviewMarkdown` 预览不变；只替换源码编辑区。
3. **单一 `EditorView` 跨模式复用**：编辑/分屏/预览用 `v-show` 切换，不销毁重建，保持撤销栈与光标；外部值回写走 `ExternalSync` 注解且不写入历史；IME 组合期只合并最新外部值。
4. **只做源码优先编辑**：折叠只保留标题逐个折叠；不做 WYSIWYG、双链面板、AI 回写、图片粘贴、多标签或多光标。
5. **独立构建分包**：CodeMirror、Lezer 与运行时小依赖进入 `vendor-editor`，生产构建按 gzip ≤150 KB 告警阈值记录体积。

## 考虑过的替代方案

- **继续修自研 textarea + 覆盖层**：需同时解决测量、滚动同步、折叠、撤销、IME 与选区坐标，长期维护成本高于引入内核。
- **md-editor-v3**：内部已是 CM6，但自带 markdown-it 预览与整套 UI，与现有 marked + DOMPurify + KaTeX 渲染链及 TDesign 视觉重复。
- **Vditor / Milkdown**：WYSIWYG 导向，会规范化 Markdown，与源码优先、版本 diff 与草稿链路冲突。

## 后果

- 编辑器获得内核级光标/点击定位、撤销重做、搜索替换、IME、标题折叠与精确选区坐标；命令层可单测。
- 新增 CodeMirror 6 依赖与 `vendor-editor` 分包，主包体积受控但前端构建产物增加；体积需在构建时记录。
- 预览仍走原渲染链，编辑与预览的语法高亮由两套实现分别负责，属于可接受的小幅不一致。
- 技能页、精读报告与手工编辑器暂不迁移；本批完成后另行评估。
