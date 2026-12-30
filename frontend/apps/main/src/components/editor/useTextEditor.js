import { nextTick, onUnmounted, watch } from 'vue'
import { useEditor } from '@tiptap/vue-3'
import { useInlineImageUpload } from '@main/composables/useInlineImageUpload'
import { parsePlainTextToSlice } from './plainTextPaste'

export function useTextEditor({
  extensions,
  htmlContent,
  textContent,
  autoFocus = true,
  editable = true,
  insertContent = () => '',
  isInlineEnabled = () => false,
  linkedModel = 'messages',
  textBlockSeparator = '\n\n',
  ariaLabel = null,
  getSuggestions = null,
  enableMentions = () => false,
  getConversationSuggestions = null,
  conversationReferencesEnabled = () => false,
  onSend = () => {},
  onToggleMessageType = null,
  onUpdate = () => {},
  onBlur = () => {},
  onOtherFiles = () => {}
}) {
  // Tiptap serializes an empty doc as "<p></p>", but callers use '' as the empty contract.
  const readEditorHtml = (ed) => (ed?.isEmpty ? '' : ed.getHTML())
  let lastEmittedHtml = htmlContent.value
  let isComposing = false
  let pendingExternalContent = null
  let pendingExternalTimeout = null
  let externalVersion = 0
  let stagedExternalVersion = 0

  const applyExternalContent = (newContent) => {
    // An update we just emitted comes back through the watcher; it is not a new external change.
    if (newContent === lastEmittedHtml) return
    externalVersion += 1
    if (isComposing) {
      pendingExternalContent = newContent
      stagedExternalVersion = externalVersion
      return
    }
    pendingExternalContent = null
    if (!editor.value) return
    editor.value.commands.setContent(newContent || '', false)
    lastEmittedHtml = readEditorHtml(editor.value)
    htmlContent.value = lastEmittedHtml
    textContent.value = editor.value.getText({ blockSeparator: textBlockSeparator })
  }

  const flushPendingExternalContent = () => {
    if (pendingExternalContent === null || stagedExternalVersion !== externalVersion) return
    nextTick(() => {
      if (pendingExternalContent === null || stagedExternalVersion !== externalVersion) return
      const content = pendingExternalContent
      pendingExternalContent = null
      stagedExternalVersion = 0
      applyExternalContent(content)
    })
  }

  const { handlePaste, handleDrop, insertImages } = useInlineImageUpload({
    getEditor: () => editor.value,
    isInlineEnabled,
    linkedModel,
    onOtherFiles
  })

  const extractMentions = () => {
    if (!editor.value) return []
    const mentions = []
    const json = editor.value.getJSON()

    const traverse = (node) => {
      if (node.type === 'mention' && node.attrs) {
        mentions.push({ id: node.attrs.id, type: node.attrs.type })
      }
      if (node.content) node.content.forEach(traverse)
    }

    if (json.content) json.content.forEach(traverse)
    return mentions
  }

  const editor = useEditor({
    extensions,
    autofocus: autoFocus,
    editable,
    content: htmlContent.value,
    editorProps: {
      attributes: {
        class: 'outline-none',
        ...(ariaLabel ? { 'aria-label': ariaLabel } : {})
      },
      getSuggestions,
      enableMentions,
      getConversationSuggestions,
      conversationReferencesEnabled,
      handlePaste,
      handleDrop,
      clipboardTextParser: (text, $context) =>
        parsePlainTextToSlice(text, $context.doc.type.schema, $context.marks()),
      // Terminal and editor copies end with a newline; keeping it would paste an extra empty line.
      transformPastedText: (text) => text.replace(/\r\n?/g, '\n').replace(/\n$/, ''),
      handleDOMEvents: {
        compositionstart: () => {
          isComposing = true
          return false
        },
        compositionend: () => {
          isComposing = false
          clearTimeout(pendingExternalTimeout)
          // ProseMirror schedules its own 20ms composition flush; ours must settle after it.
          pendingExternalTimeout = setTimeout(flushPendingExternalContent, 30)
          return false
        }
      },
      handleKeyDown: (view, event) => {
        // Enter confirms an IME composition; shortcuts must not fire mid-word.
        if (event.isComposing || event.keyCode === 229) return false
        if (event.ctrlKey && event.key.toLowerCase() === 'b') {
          event.stopPropagation()
          return false
        }
        if (event.ctrlKey && event.key === 'Enter') {
          onSend()
          return true
        }
        if (
          onToggleMessageType &&
          (event.ctrlKey || event.metaKey) &&
          !event.shiftKey &&
          !event.altKey &&
          event.key.toLowerCase() === 'p'
        ) {
          event.preventDefault()
          onToggleMessageType()
          return true
        }
      }
    },
    onUpdate: ({ editor }) => {
      lastEmittedHtml = readEditorHtml(editor)
      htmlContent.value = lastEmittedHtml
      textContent.value = editor.getText({ blockSeparator: textBlockSeparator })
      onUpdate()
    },
    onBlur: () => {
      onBlur()
      // A missed compositionend (blur, disabled editor) must not leave external content staged forever.
      if (isComposing) {
        isComposing = false
        clearTimeout(pendingExternalTimeout)
        flushPendingExternalContent()
      }
    }
  })

  watch(
    htmlContent,
    (newContent) => {
      applyExternalContent(newContent)
    },
    { immediate: true }
  )

  watch(insertContent, (val) => {
    if (val) editor.value?.commands.insertContent(val)
  })

  onUnmounted(() => {
    clearTimeout(pendingExternalTimeout)
    pendingExternalContent = null
    editor.value?.destroy()
  })

  const focus = (position) => {
    editor.value?.commands.focus(position)
  }

  return { editor, insertImages, extractMentions, focus }
}
