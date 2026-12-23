import { defineAsyncComponent } from 'vue'

const MarkdownEditorAsync = defineAsyncComponent(() => import('./MarkdownEditor.vue'))

export default MarkdownEditorAsync
