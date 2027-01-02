import assert from 'node:assert/strict'
import test from 'node:test'

import {
  AGENT_TOOL_LABEL_KEYS,
  diffStatFromText,
  docTitleFromDiff,
  humanizeToolError,
  plainSnippet,
} from './agentActivityDisplay'

test('humanizeToolError strips backend error prefix and cut-off notice', () => {
  assert.equal(
    humanizeToolError('error code: 1010, error message: 文档分块偏移不一致，请先在知识库重新解析后再编辑'),
    '文档分块偏移不一致，请先在知识库重新解析后再编辑',
  )
  assert.equal(
    humanizeToolError('待确认任务 新建文档《README》：执行失败：error code: 1010, error message: 目标文件夹不存在'),
    '待确认任务 新建文档《README》：执行失败：目标文件夹不存在',
  )
  assert.equal(
    humanizeToolError('Tool call was not executed: the model output was cut off'),
    'the model output was cut off',
  )
})

test('plainSnippet flattens markdown excerpts into one line', () => {
  const text = plainSnippet('# 8.4 I/O 控制方式概述\n\n**考纲定位**：章节框架 | 方式 |\n\n![图](../../images/a.png)', 200)
  assert.equal(text, '8.4 I/O 控制方式概述 考纲定位：章节框架 方式')
  assert.ok(plainSnippet('一'.repeat(200), 90).endsWith('…'))
})

test('diffStatFromText reads both edit and overwrite diff formats', () => {
  assert.deepEqual(diffStatFromText('编辑《8.1 概述.md》：+1/-0 行。'), { add: 1, remove: 0 })
  assert.deepEqual(diffStatFromText('全文覆盖《8.6 中断驱动方式概述.md》：+74 行 / -12 行'), { add: 74, remove: 12 })
  assert.equal(diffStatFromText('没有数字'), null)
})

test('docTitleFromDiff extracts the quoted document title', () => {
  assert.equal(docTitleFromDiff('编辑《8.1 概述.md》：共 1 处章节修改'), '8.1 概述.md')
  assert.equal(docTitleFromDiff(''), '')
})

test('every tool label key is present for core tools', () => {
  assert.equal(AGENT_TOOL_LABEL_KEYS.list_documents, 'agentWorkspace.toolListDocuments')
  assert.equal(AGENT_TOOL_LABEL_KEYS.edit_document_section, 'agentWorkspace.toolEditSection')
  assert.equal(AGENT_TOOL_LABEL_KEYS.overwrite_document, 'agentWorkspace.toolOverwriteDocument')
})
