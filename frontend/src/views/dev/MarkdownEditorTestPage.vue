<template>
  <div class="editor-harness">
    <header class="editor-harness__bar">
      <span class="editor-harness__title">MarkdownEditor harness (dev only)</span>
      <button type="button" @click="toggleReadonly">{{ readonly ? 'readonly on' : 'readonly off' }}</button>
      <button type="button" data-testid="external" @click="bumpExternal">external set</button>
      <button type="button" data-testid="large" @click="loadLarge">load 5000 lines</button>
      <button type="button" data-testid="reset" @click="reset">reset</button>
      <span class="editor-harness__meta">
        chars <b data-testid="char-count">{{ text.length }}</b> · save {{ saveState }} · external {{ externalSeq }} ·
        ask {{ lastAsk || '—' }}
      </span>
    </header>
    <div class="editor-harness__body">
      <MarkdownEditorAsync
        v-model="text"
        :readonly="readonly"
        :save-state="saveState"
        :show-outline="false"
        default-mode="edit"
        show-ask-gaze
        @ask-gaze="onAskGaze"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import MarkdownEditorAsync from '@/components/markdown/MarkdownEditorAsync'

const SEED = `# 标题一

第一段包含 **加粗** 与 *斜体*，还有一个 [[wiki 链接]]、\`行内代码\` 与 ==高亮内容==。

## 标题二

- 列表项 A
- 列表项 B

> 引用段落

\`\`\`
code line 1
code line 2
\`\`\`

## 标题三

结尾段落，用于搜索测试。

### ✅ 三级标题

#### 四级标题

##### 五级标题

###### 六级标题

| 特性 | 管什么 | 典型内容 |
| --- | :--- | ---: |
| 机械特性 | 接口的物理形状 | 形状尺寸、引脚数目与排列 |
| 电气特性 | 信号的电气参数 | 信号电压范围、阻抗匹配 |

- [ ] 未完成任务
- [x] 已完成任务

> [!note] 提示
> 这是 callout 内容。

\`\`\`mermaid
graph TD
  A[开始] --> B[结束]
\`\`\`

看看 [[wiki 链接]] 与 ![[diagram.png]]。`

const text = ref(SEED)
const readonly = ref(false)
const saveState = ref<'saved' | 'saving' | 'error'>('saved')
const externalSeq = ref(0)
const lastAsk = ref('')
let saveTimer: ReturnType<typeof setTimeout> | null = null

watch(text, () => {
  saveState.value = 'saving'
  if (saveTimer) clearTimeout(saveTimer)
  saveTimer = setTimeout(() => {
    saveState.value = 'saved'
    saveTimer = null
  }, 700)
})

function toggleReadonly() {
  readonly.value = !readonly.value
}

function bumpExternal() {
  externalSeq.value += 1
  text.value = `${SEED}\n\nexternal ${externalSeq.value}`
}

function loadLarge() {
  const lines: string[] = []
  for (let index = 0; index < 5000; index += 1) {
    lines.push(index % 50 === 0 ? `## Section ${index}` : `line ${index} 内容示例 with **bold** and *italic* [[wiki]]`)
  }
  text.value = lines.join('\n')
}

function reset() {
  externalSeq.value = 0
  lastAsk.value = ''
  text.value = SEED
}

function onAskGaze(payload: { text: string; start: number; end: number }) {
  lastAsk.value = `${payload.text.slice(0, 12)}@${payload.start}`
}
</script>

<style scoped>
.editor-harness {
  display: flex;
  flex-direction: column;
  height: calc(100vh - 120px);
  min-height: 480px;
  padding: 12px 24px 24px;
}

.editor-harness__bar {
  flex: none;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 0 10px;
  font-size: 12.5px;
  color: var(--td-text-color-secondary, #666);
}

.editor-harness__title {
  font-weight: 600;
}

.editor-harness__bar button {
  padding: 3px 10px;
  border: 1px solid var(--td-component-stroke, #e5e5e5);
  border-radius: 3px;
  background: var(--td-bg-color-container, #fff);
  color: inherit;
  font-size: 12.5px;
  cursor: pointer;
}

.editor-harness__meta {
  margin-left: auto;
}

.editor-harness__body {
  flex: 1;
  min-height: 0;
  border: 1px solid var(--td-component-stroke, #e5e5e5);
  border-radius: 6px;
  overflow: hidden;
  background: var(--td-bg-color-container, #fff);
}
</style>
