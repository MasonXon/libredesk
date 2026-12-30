import { nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useConversationStore } from '@main/stores/conversation'
import { MACRO_CONTEXT } from '@main/constants/conversation'
import { getTextFromHTML } from '@shared-ui/utils/string.js'
import api from '@main/api'

const hasKeys = (obj, keys) => Boolean(obj) && keys.every(key => key in obj)

const validateMacroActions = (actions) => {
  if (!Array.isArray(actions)) return []
  return actions.filter(action =>
    hasKeys(action, ['type', 'value', 'display_value']) &&
    Array.isArray(action.value) &&
    Array.isArray(action.display_value)
  )
}

const validateAttachments = (attachments) => {
  if (!Array.isArray(attachments)) return []
  return attachments.filter(attachment =>
    hasKeys(attachment, ['id', 'size', 'uuid', 'filename', 'content_type'])
  )
}

const isDraftEmpty = (draft) => {
  const content = draft?.content || ''
  const hasText = getTextFromHTML(content).length > 0
  const hasInlineImage = /<img\b/i.test(content)
  const hasAttachments = draft?.meta?.attachments?.length > 0
  const hasMacroActions = draft?.meta?.macro_actions?.length > 0
  return !hasText && !hasInlineImage && !hasAttachments && !hasMacroActions
}

const draftKey = (uuid, type) => `${uuid}::${type}`

const metaSignature = (meta) =>
  JSON.stringify({
    macro_id: meta?.macro_id || 0,
    macro_actions: meta?.macro_actions || [],
    attachments: (meta?.attachments || []).map(a => a.uuid)
  })

const sameDraft = (a, b) => {
  if (isDraftEmpty(a) && isDraftEmpty(b)) return true
  return (a?.content || '') === (b?.content || '') && metaSignature(a?.meta) === metaSignature(b?.meta)
}

// Pending writes must survive unmount so an offline switch does not lose the retry.
const pendingDraftSyncs = new Map()

export function useDraftManager (conversationUUID, messageType, uploadedFiles = null) {
  const conversationStore = useConversationStore()
  const htmlContent = ref('')
  const textContent = ref('')
  const isLoading = ref(false)
  const loadedAttachments = ref([])
  const loadedMacroActions = ref([])
  const loadedMacroID = ref(0)

  // Live-key guard: the editor is transiently empty during open/switch and must not clobber a stored draft.
  const loadedKey = ref(null)
  const currentKey = () => draftKey(conversationUUID.value, messageType.value)
  const loadedSnapshot = ref(null)
  let saveTimeout = null
  let loadEditVersion = 0

  const buildDraft = () => {
    const meta = {}
    const macro = conversationStore.getMacro(MACRO_CONTEXT.REPLY)
    const macroActions = macro?.actions || []
    if (macro?.id > 0) meta.macro_id = macro.id
    if (macroActions.length > 0) meta.macro_actions = macroActions
    if (uploadedFiles?.value?.length > 0) {
      meta.attachments = uploadedFiles.value.map(file => ({
        id: file.id,
        url: file.url,
        size: file.size,
        uuid: file.uuid,
        filename: file.filename,
        content_type: file.content_type,
        disposition: file.disposition
      }))
    }
    return { content: htmlContent.value, meta }
  }

  const applyDraft = (draft) => {
    htmlContent.value = draft?.content || ''
    textContent.value = ''
    setLoadedMeta(draft)
  }

  const setLoadedMeta = (draft) => {
    loadedAttachments.value = validateAttachments(draft?.meta?.attachments)
    loadedMacroActions.value = validateMacroActions(draft?.meta?.macro_actions)
    loadedMacroID.value = Number(draft?.meta?.macro_id) > 0 ? Number(draft.meta.macro_id) : 0
  }

  const load = async (uuid, type) => {
    const initialEditVersion = loadEditVersion
    isLoading.value = true
    loadedKey.value = null
    await conversationStore.draftsReady
    const key = draftKey(uuid, type)
    const storedDraft = conversationStore.getDraft(uuid, type) || { content: '', meta: {} }
    // An unsynced local write is newer than the server list fetched on reopen.
    const pending = pendingDraftSyncs.get(key)
    const draft = pending ? pending.draft : storedDraft
    if (loadEditVersion === initialEditVersion) {
      applyDraft(draft)
    } else {
      setLoadedMeta(draft)
    }
    loadedKey.value = key
    const userEditedDuringLoad = loadEditVersion > initialEditVersion
    // Attachment and macro watchers settle asynchronously after applyDraft; capture the baseline after that tick.
    await nextTick()
    if (loadedKey.value === key) {
      loadedSnapshot.value = draft
    }
    isLoading.value = false
    if (userEditedDuringLoad) save(uuid, type)
    if (loadedKey.value === key) retryPendingDraftSync(key)
  }

  // Serialize every server write so a delete can never land before an earlier save and resurrect the row.
  let syncChain = Promise.resolve()
  const queueSync = (fn) => {
    syncChain = syncChain.then(fn, fn)
  }

  // Update the store synchronously; server sync runs in the background, never awaited.
  const persistDraft = (uuid, type, draft, unload = false) => {
    const key = draftKey(uuid, type)
    if (key === currentKey()) loadedSnapshot.value = draft
    if (isDraftEmpty(draft)) conversationStore.removeDraft(uuid, type)
    else conversationStore.setDraft(uuid, type, draft)
    pendingDraftSyncs.set(key, { key, uuid, type, draft, failed: false })
    const write = async () => {
      try {
        if (isDraftEmpty(draft)) {
          if (unload) await api.deleteDraftForPageUnload(uuid, type)
          else await api.deleteDraft(uuid, type)
        } else {
          if (unload) await api.saveDraftForPageUnload(uuid, type, draft)
          else await api.saveDraft(uuid, type, draft)
        }
        if (pendingDraftSyncs.get(key)?.draft === draft) pendingDraftSyncs.delete(key)
      } catch {
        if (pendingDraftSyncs.get(key)?.draft === draft) {
          pendingDraftSyncs.set(key, { key, uuid, type, draft, failed: true })
        }
      }
    }
    if (unload) {
      // keepalive must not wait behind a stalled axios request, so an older request can still land after it.
      write()
      return
    }
    queueSync(write)
  }

  const retryPendingDraftSync = (onlyKey = null) => {
    const filterKey = typeof onlyKey === 'string' ? onlyKey : null
    for (const pending of [...pendingDraftSyncs.values()]) {
      if (filterKey && pending.key !== filterKey) continue
      if (!pending.failed) continue
      persistDraft(pending.uuid, pending.type, pending.draft)
    }
  }

  const save = (uuid, type, unload = false) => {
    const draft = buildDraft()
    const key = draftKey(uuid, type)
    const pending = pendingDraftSyncs.get(key)
    if (sameDraft(draft, loadedSnapshot.value) && (!pending || sameDraft(pending.draft, draft))) return
    persistDraft(uuid, type, draft, unload)
  }

  const flushPendingSave = (uuid = conversationUUID.value, type = messageType.value, unload = false) => {
    clearTimeout(saveTimeout)
    saveTimeout = null
    const key = draftKey(uuid, type)
    if (!uuid || loadedKey.value !== key) return
    save(uuid, type, unload)
  }

  const scheduleSave = () => {
    clearTimeout(saveTimeout)
    saveTimeout = setTimeout(() => {
      saveTimeout = null
      flushPendingSave()
    }, 500)
  }

  const clearDraft = (uuid = conversationUUID.value, type = messageType.value) => {
    const isCurrentDraft = uuid === conversationUUID.value && type === messageType.value
    if (isCurrentDraft) {
      clearTimeout(saveTimeout)
      saveTimeout = null
    }
    if (!uuid) return
    const emptyDraft = { content: '', meta: {} }
    persistDraft(uuid, type, emptyDraft)
    if (isCurrentDraft) applyDraft(null)
  }

  const watchSources = [htmlContent, textContent, () => conversationStore.macros[MACRO_CONTEXT.REPLY]]
  if (uploadedFiles) watchSources.push(uploadedFiles)

  watch(
    watchSources,
    () => {
      if (!loadedKey.value) {
        loadEditVersion += 1
        return
      }
      if (!isLoading.value && loadedKey.value === currentKey()) scheduleSave()
    },
    { deep: true }
  )

  // Serialize switches: a rapid A->B->A must not interleave save and load.
  let chain = Promise.resolve()
  watch(
    [conversationUUID, messageType],
    ([uuid, type], oldVals) => {
      const [prevUuid, prevType] = oldVals || []
      chain = chain.then(async () => {
        if (prevUuid) flushPendingSave(prevUuid, prevType)
        if (uuid) await load(uuid, type)
        else applyDraft(null)
      }).catch(() => {})
    },
    { immediate: true }
  )

  useEventListener(document, 'visibilitychange', () => {
    if (document.visibilityState === 'hidden' && conversationUUID.value) {
      flushPendingSave(conversationUUID.value, messageType.value)
    }
  })

  useEventListener(window, 'pagehide', () => {
    if (!conversationUUID.value) return
    clearTimeout(saveTimeout)
    saveTimeout = null
    const savedKeys = new Set()
    const key = draftKey(conversationUUID.value, messageType.value)
    if (loadedKey.value === key) {
      const draft = buildDraft()
      if (!sameDraft(draft, loadedSnapshot.value)) {
        savedKeys.add(key)
        persistDraft(conversationUUID.value, messageType.value, draft, true)
      }
    }
    for (const pending of [...pendingDraftSyncs.values()]) {
      if (savedKeys.has(pending.key)) continue
      persistDraft(pending.uuid, pending.type, pending.draft, true)
    }
  })

  useEventListener(window, 'online', () => retryPendingDraftSync())

  onBeforeUnmount(() => {
    flushPendingSave()
    retryPendingDraftSync()
  })

  return {
    htmlContent,
    textContent,
    isLoading,
    clearDraft,
    loadedAttachments,
    loadedMacroActions,
    loadedMacroID
  }
}

export function clearPendingDraftSyncsForTests() {
  pendingDraftSyncs.clear()
}
