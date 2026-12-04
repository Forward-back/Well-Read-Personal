import { onBeforeUnmount, onMounted, reactive, ref, shallowRef, type Ref } from 'vue'
import { Annotation, Compartment, EditorState, Transaction, type StateEffect } from '@codemirror/state'
import { EditorView, keymap, type ViewUpdate } from '@codemirror/view'
import { foldedRanges, unfoldEffect } from '@codemirror/language'
import {
  createBaseExtensions,
  setSearchQueryEffect,
} from './markdownEditorExtensions'
import { minimalChange, type TextChange, type TextEdit } from './markdownEditorCommands'

export type EditorCommandKind = 'bold' | 'italic'

export interface EditorSelectionInfo {
  from: number
  to: number
  coords: { left: number; top: number; bottom: number } | null
}

export interface UseCodeMirrorOptions {
  host: Ref<HTMLElement | null>
  getValue: () => string
  isReadonly: () => boolean
  onDocChange: (text: string) => void
  onSelectionChange: (info: EditorSelectionInfo) => void
  onCommand: (kind: EditorCommandKind) => void
  onSearchToggle: () => void
}

export interface CodeMirrorController {
  view: Readonly<Ref<EditorView | null>>
  docText: Readonly<Ref<string>>
  cursorLine: Readonly<Ref<number>>
  selection: { from: number; to: number }
  applyEdit: (edit: TextEdit) => void
  applyChanges: (changes: TextChange[]) => void
  setExternalValue: (text: string) => void
  setReadonly: (readonly: boolean) => void
  setSearchQuery: (query: string) => void
  selectRange: (from: number, to: number) => void
  jumpToLine: (lineIndex: number) => void
  requestMeasure: () => void
  focus: () => void
  scrollDOM: () => HTMLElement | null
  /** Vertical offset (px) of a 0-based line's top relative to the visible
   *  scroller; negative when the line sits above the viewport. */
  lineViewportTop: (lineIndex: number) => number | null
}

/** Marks transactions whose value came from the parent, so they skip emit and history. */
const ExternalSync = Annotation.define<boolean>()

export function useCodeMirror(options: UseCodeMirrorOptions): CodeMirrorController {
  const view = shallowRef<EditorView | null>(null)
  const docText = ref(options.getValue())
  const cursorLine = ref(1)
  const selection = reactive({ from: 0, to: 0 })
  const readonlyCompartment = new Compartment()
  let pendingExternal: string | null = null

  function indentSelection(target: EditorView): boolean {
    const { state } = target
    const range = state.selection.main
    if (range.empty) {
      target.dispatch({
        changes: { from: range.head, insert: '  ' },
        selection: { anchor: range.head + 2 },
      })
      return true
    }
    const firstLine = state.doc.lineAt(range.from)
    const lastLine = state.doc.lineAt(range.to)
    if (firstLine.number === lastLine.number) {
      target.dispatch({ changes: { from: firstLine.from, insert: '  ' } })
      return true
    }
    const changes: TextChange[] = []
    for (let number = firstLine.number; number <= lastLine.number; number += 1) {
      changes.push({ from: state.doc.line(number).from, to: state.doc.line(number).from, insert: '  ' })
    }
    target.dispatch({ changes })
    return true
  }

  function onUpdate(update: ViewUpdate): void {
    if (update.docChanged) {
      const text = update.state.doc.toString()
      docText.value = text
      const external = update.transactions.some((tr) => tr.docChanged && tr.annotation(ExternalSync))
      if (!external) options.onDocChange(text)
    }
    if (update.selectionSet || update.docChanged || update.focusChanged) {
      const range = update.state.selection.main
      selection.from = range.from
      selection.to = range.to
      cursorLine.value = update.state.doc.lineAt(range.head).number
      let coords: EditorSelectionInfo['coords'] = null
      if (!range.empty && update.view.hasFocus) {
        const rect = update.view.coordsAtPos(range.from)
        if (rect) coords = { left: rect.left, top: rect.top, bottom: rect.bottom }
      }
      options.onSelectionChange({ from: range.from, to: range.to, coords })
    }
  }

  function createState(): EditorState {
    const readonly = options.isReadonly()
    return EditorState.create({
      doc: options.getValue(),
      extensions: [
        keymap.of([
          {
            key: 'Mod-b',
            run: () => {
              options.onCommand('bold')
              return true
            },
          },
          {
            key: 'Mod-i',
            run: () => {
              options.onCommand('italic')
              return true
            },
          },
          {
            key: 'Mod-f',
            run: () => {
              options.onSearchToggle()
              return true
            },
          },
          { key: 'Tab', run: indentSelection },
        ]),
        ...createBaseExtensions(),
        readonlyCompartment.of([EditorView.editable.of(!readonly), EditorState.readOnly.of(readonly)]),
        EditorView.updateListener.of(onUpdate),
      ],
    })
  }

  function applyExternalValue(text: string): void {
    const target = view.value
    if (!target) return
    if (target.composing) {
      pendingExternal = text
      return
    }
    const change = minimalChange(target.state.doc.toString(), text)
    if (!change) return
    target.dispatch({
      changes: change,
      annotations: [ExternalSync.of(true), Transaction.addToHistory.of(false)],
    })
  }

  function onCompositionEnd(): void {
    if (pendingExternal === null) return
    const value = pendingExternal
    pendingExternal = null
    applyExternalValue(value)
  }

  onMounted(() => {
    const host = options.host.value
    if (!host) return
    const created = new EditorView({ state: createState(), parent: host })
    created.contentDOM.addEventListener('compositionend', onCompositionEnd)
    view.value = created
  })

  onBeforeUnmount(() => {
    const target = view.value
    if (!target) return
    target.contentDOM.removeEventListener('compositionend', onCompositionEnd)
    target.destroy()
    view.value = null
  })

  function applyEdit(edit: TextEdit): void {
    const target = view.value
    if (!target) return
    target.dispatch({
      changes: edit.changes,
      selection: { anchor: edit.selection.anchor, head: edit.selection.head },
    })
    target.focus()
  }

  function applyChanges(changes: TextChange[]): void {
    const target = view.value
    if (!target || !changes.length) return
    target.dispatch({ changes })
  }

  function setReadonly(readonly: boolean): void {
    const target = view.value
    if (!target) return
    target.dispatch({
      effects: readonlyCompartment.reconfigure([
        EditorView.editable.of(!readonly),
        EditorState.readOnly.of(readonly),
      ]),
    })
  }

  function setSearchQuery(query: string): void {
    view.value?.dispatch({ effects: setSearchQueryEffect.of(query) })
  }

  function selectRange(from: number, to: number): void {
    const target = view.value
    if (!target) return
    target.dispatch({
      selection: { anchor: from, head: to },
      effects: EditorView.scrollIntoView(from, { y: 'center' }),
    })
  }

  function jumpToLine(lineIndex: number): void {
    const target = view.value
    if (!target) return
    const line = target.state.doc.line(Math.min(target.state.doc.lines, Math.max(1, lineIndex + 1)))
    // Outline jumps land the heading at the top so the outline highlight
    // matches the clicked item.
    const effects: StateEffect<unknown>[] = [EditorView.scrollIntoView(line.from, { y: 'start' })]
    foldedRanges(target.state).between(0, target.state.doc.length, (from, to) => {
      if (from <= line.from && line.from < to) effects.push(unfoldEffect.of({ from, to }))
    })
    target.dispatch({ selection: { anchor: line.from }, effects })
    target.focus()
  }

  return {
    view,
    docText,
    cursorLine,
    selection,
    applyEdit,
    applyChanges,
    setExternalValue: applyExternalValue,
    setReadonly,
    setSearchQuery,
    selectRange,
    jumpToLine,
    requestMeasure: () => view.value?.requestMeasure(),
    focus: () => view.value?.focus(),
    scrollDOM: () => view.value?.scrollDOM ?? null,
    lineViewportTop: (lineIndex: number) => {
      const target = view.value
      if (!target) return null
      const lineNo = Math.min(target.state.doc.lines, Math.max(1, lineIndex + 1))
      const line = target.state.doc.line(lineNo)
      return target.lineBlockAt(line.from).top - target.scrollDOM.scrollTop
    },
  }
}
