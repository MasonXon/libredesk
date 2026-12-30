// @vitest-environment jsdom

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { createApp, h, nextTick, ref } from 'vue'
import { useConversationStore } from '@main/stores/conversation'
import api from '@main/api'
import { clearPendingDraftSyncsForTests, useDraftManager } from './useDraftManager'

let app
let host
let conversationUUID
let messageType
let conversationStore
let manager
let saveDraft
let deleteDraft
let saveDraftForPageUnload
let deleteDraftForPageUnload

const settle = async () => {
  for (let i = 0; i < 5; i += 1) await nextTick()
}

const mount = async (seedDraft) => {
  const pinia = createPinia()
  setActivePinia(pinia)
  conversationStore = useConversationStore()
  vi.spyOn(api, 'getAllDrafts').mockResolvedValue({
    data: {
      data: seedDraft
        ? [{ conversation_uuid: 'conversation-a', type: 'reply', ...seedDraft }]
        : []
    }
  })
  host = document.createElement('div')
  document.body.append(host)
  app = createApp({
    setup () {
      manager = useDraftManager(conversationUUID, messageType)
      return () => h('div')
    }
  })
  app.use(pinia)
  app.mount(host)
  await conversationStore.fetchAllDrafts()
  await settle()
}

beforeEach(() => {
  setActivePinia(createPinia())
  conversationUUID = ref('conversation-a')
  messageType = ref('reply')
  manager = null
  saveDraft = vi.spyOn(api, 'saveDraft').mockResolvedValue({})
  deleteDraft = vi.spyOn(api, 'deleteDraft').mockResolvedValue({})
  saveDraftForPageUnload = vi.spyOn(api, 'saveDraftForPageUnload').mockResolvedValue({})
  deleteDraftForPageUnload = vi.spyOn(api, 'deleteDraftForPageUnload').mockResolvedValue({})
})

afterEach(() => {
  app?.unmount()
  host?.remove()
  clearPendingDraftSyncsForTests()
  vi.restoreAllMocks()
  manager = null
})

describe('draft manager', () => {
  it('flushes pending save on unmount', async () => {
    await mount()
    manager.htmlContent.value = '<p>pending</p>'
    await settle()
    app.unmount()
    await settle()
    expect(saveDraft).toHaveBeenCalledWith(
      'conversation-a',
      'reply',
      { content: '<p>pending</p>', meta: {} }
    )
    expect(saveDraft).toHaveBeenCalledTimes(1)
  })

  it('does not clobber a draft with a loading snapshot', async () => {
    await mount({
      content: '<p>saved</p>',
      meta: {}
    })
    await settle()

    expect(manager.htmlContent.value).toBe('<p>saved</p>')
  })

  it('serializes delete after an earlier save', async () => {
    await mount()
    manager.htmlContent.value = '<p>saved</p>'
    await settle()
    app.unmount()
    await settle()
    manager.clearDraft()
    await settle()

    expect(saveDraft).toHaveBeenCalled()
    expect(deleteDraft).toHaveBeenCalledAfter(saveDraft)
  })

  it('flushes the previous conversation before loading the next', async () => {
    await mount()
    manager.htmlContent.value = '<p>from a</p>'
    await settle()
    conversationUUID.value = 'conversation-b'
    await settle()

    expect(saveDraft).toHaveBeenCalledWith(
      'conversation-a',
      'reply',
      { content: '<p>from a</p>', meta: {} }
    )
  })

  it('cancels a pending debounce after clearDraft', async () => {
    await mount()
    manager.htmlContent.value = '<p>temporary</p>'
    await settle()
    manager.clearDraft()
    await settle()

    expect(saveDraft).not.toHaveBeenCalled()
    expect(deleteDraft).toHaveBeenCalledTimes(1)
  })

  it('does not queue another delete while the first clear is pending', async () => {
    let resolveDelete
    deleteDraft.mockImplementation(() => new Promise((resolve) => { resolveDelete = resolve }))
    await mount({ content: '<p>saved</p>', meta: {} })
    manager.clearDraft()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    resolveDelete?.()
    await settle()

    expect(deleteDraft).toHaveBeenCalledTimes(1)
  })

  it('flushes on pagehide with the page-unload API', async () => {
    await mount()
    manager.htmlContent.value = '<p>before close</p>'
    await settle()
    window.dispatchEvent(new Event('pagehide'))
    await settle()

    expect(saveDraftForPageUnload).toHaveBeenCalledWith(
      'conversation-a',
      'reply',
      { content: '<p>before close</p>', meta: {} }
    )
  })

  it('does not send the same pagehide content after visibilitychange', async () => {
    await mount()
    manager.htmlContent.value = '<p>before close</p>'
    await settle()
    Object.defineProperty(document, 'visibilityState', {
      configurable: true,
      value: 'hidden'
    })
    document.dispatchEvent(new Event('visibilitychange'))
    await settle()
    window.dispatchEvent(new Event('pagehide'))
    await settle()

    expect(saveDraftForPageUnload).not.toHaveBeenCalled()
    delete document.visibilityState
  })

  it('sends pagehide unload while a hidden save is still in flight', async () => {
    let resolveSave
    saveDraft.mockImplementation(() => new Promise((resolve) => { resolveSave = resolve }))
    await mount()
    manager.htmlContent.value = '<p>hidden slow</p>'
    await settle()
    Object.defineProperty(document, 'visibilityState', {
      configurable: true,
      value: 'hidden'
    })
    document.dispatchEvent(new Event('visibilitychange'))
    await settle()
    window.dispatchEvent(new Event('pagehide'))
    await settle()

    expect(saveDraftForPageUnload).toHaveBeenCalledTimes(1)
    expect(saveDraftForPageUnload).toHaveBeenCalledWith(
      'conversation-a',
      'reply',
      { content: '<p>hidden slow</p>', meta: {} }
    )
    resolveSave?.()
    delete document.visibilityState
  })

  it('sends pagehide delete while a hidden delete is still in flight', async () => {
    let resolveDelete
    deleteDraft.mockImplementation(() => new Promise((resolve) => { resolveDelete = resolve }))
    await mount({ content: '<p>saved</p>', meta: {} })
    manager.clearDraft()
    await settle()
    window.dispatchEvent(new Event('pagehide'))
    await settle()

    expect(deleteDraftForPageUnload).toHaveBeenCalledTimes(1)
    expect(deleteDraftForPageUnload).toHaveBeenCalledWith('conversation-a', 'reply')
    resolveDelete?.()
  })

  it('sends pagehide unload after a hidden save fails', async () => {
    saveDraft.mockRejectedValueOnce(new Error('offline'))
    await mount()
    manager.htmlContent.value = '<p>hidden failed</p>'
    await settle()
    Object.defineProperty(document, 'visibilityState', {
      configurable: true,
      value: 'hidden'
    })
    document.dispatchEvent(new Event('visibilitychange'))
    await settle()
    window.dispatchEvent(new Event('pagehide'))
    await settle()

    expect(saveDraftForPageUnload).toHaveBeenCalledTimes(1)
    expect(saveDraftForPageUnload).toHaveBeenCalledWith(
      'conversation-a',
      'reply',
      { content: '<p>hidden failed</p>', meta: {} }
    )
    delete document.visibilityState
  })

  it('flushes when the page becomes hidden', async () => {
    await mount()
    manager.htmlContent.value = '<p>hidden save</p>'
    await settle()
    Object.defineProperty(document, 'visibilityState', {
      configurable: true,
      value: 'hidden'
    })
    document.dispatchEvent(new Event('visibilitychange'))
    await settle()

    expect(saveDraft).toHaveBeenCalledWith(
      'conversation-a',
      'reply',
      { content: '<p>hidden save</p>', meta: {} }
    )
    delete document.visibilityState
  })

  it('retries a failed save when the browser comes online', async () => {
    saveDraft.mockRejectedValueOnce(new Error('offline'))
    await mount()
    manager.htmlContent.value = '<p>retry me</p>'
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    expect(saveDraft).toHaveBeenCalledTimes(1)
    window.dispatchEvent(new Event('online'))
    await settle()

    expect(saveDraft).toHaveBeenCalledTimes(2)
  })

  it('does not resurrect old content after a successful delete', async () => {
    saveDraft.mockRejectedValueOnce(new Error('offline'))
    await mount()
    manager.htmlContent.value = '<p>old draft</p>'
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    manager.htmlContent.value = ''
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    window.dispatchEvent(new Event('online'))
    await settle()

    expect(saveDraft).toHaveBeenCalledTimes(1)
  })

  it('retries a failed save after switching back to the conversation', async () => {
    saveDraft.mockRejectedValueOnce(new Error('offline'))
    await mount()
    manager.htmlContent.value = '<p>conversation a</p>'
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    conversationUUID.value = 'conversation-b'
    await settle()
    conversationUUID.value = 'conversation-a'
    await settle()
    window.dispatchEvent(new Event('online'))
    await settle()

    expect(saveDraft).toHaveBeenCalledTimes(2)
    expect(saveDraft).toHaveBeenLastCalledWith(
      'conversation-a',
      'reply',
      { content: '<p>conversation a</p>', meta: {} }
    )
  })

  it('retries pending drafts immediately on pagehide', async () => {
    saveDraft.mockRejectedValueOnce(new Error('offline'))
    await mount()
    manager.htmlContent.value = '<p>close now</p>'
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    window.dispatchEvent(new Event('pagehide'))
    await settle()

    expect(saveDraftForPageUnload).toHaveBeenCalledWith(
      'conversation-a',
      'reply',
      { content: '<p>close now</p>', meta: {} }
    )
  })

  it('sends pagehide unload before an in-flight save resolves', async () => {
    let resolveSave
    saveDraft.mockImplementation(() => new Promise((resolve) => { resolveSave = resolve }))
    await mount()
    manager.htmlContent.value = '<p>slow save</p>'
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    window.dispatchEvent(new Event('pagehide'))
    await settle()

    expect(saveDraftForPageUnload).toHaveBeenCalled()
    const firstSave = saveDraft.mock.invocationCallOrder[0]
    const firstUnload = saveDraftForPageUnload.mock.invocationCallOrder.find(
      (callOrder) => callOrder > firstSave
    )
    expect(firstUnload).toBeDefined()
    resolveSave?.()
  })

  it('saves input typed while drafts were loading', async () => {
    let resolveDraftsReady
    const draftsReady = new Promise((resolve) => { resolveDraftsReady = resolve })
    vi.spyOn(api, 'getAllDrafts').mockReturnValue(new Promise(() => {}))
    const pinia = createPinia()
    setActivePinia(pinia)
    conversationStore = useConversationStore()
    Object.defineProperty(conversationStore, 'draftsReady', {
      configurable: true,
      value: draftsReady
    })
    host = document.createElement('div')
    document.body.append(host)
    app = createApp({
      setup () {
        manager = useDraftManager(conversationUUID, messageType)
        return () => h('div')
      }
    })
    app.use(pinia)
    app.mount(host)
    manager.htmlContent.value = '<p>typed while loading</p>'
    await settle()
    resolveDraftsReady()
    await settle()
    await settle()

    expect(saveDraft).toHaveBeenCalledWith(
      'conversation-a',
      'reply',
      { content: '<p>typed while loading</p>', meta: {} }
    )
    expect(saveDraft).toHaveBeenCalledTimes(1)
  })

  it('does not clobber user input with a loading snapshot', async () => {
    let resolveDraftsReady
    const draftsReady = new Promise((resolve) => { resolveDraftsReady = resolve })
    vi.spyOn(api, 'getAllDrafts').mockReturnValue(new Promise(() => {}))
    const pinia = createPinia()
    setActivePinia(pinia)
    conversationStore = useConversationStore()
    Object.defineProperty(conversationStore, 'draftsReady', {
      configurable: true,
      value: draftsReady
    })
    host = document.createElement('div')
    document.body.append(host)
    app = createApp({
      setup () {
        manager = useDraftManager(conversationUUID, messageType)
        return () => h('div')
      }
    })
    app.use(pinia)
    app.mount(host)
    manager.htmlContent.value = '<p>typed while loading</p>'
    await settle()
    resolveDraftsReady()
    await settle()
    app.unmount()
    await settle()

    expect(saveDraft).toHaveBeenCalledWith(
      'conversation-a',
      'reply',
      { content: '<p>typed while loading</p>', meta: {} }
    )
  })

  it('uses stored draft metadata when a load edit is skipped', async () => {
    let resolveDraftsReady
    const draftsReady = new Promise((resolve) => { resolveDraftsReady = resolve })
    vi.spyOn(api, 'getAllDrafts').mockReturnValue(new Promise(() => {}))
    const pinia = createPinia()
    setActivePinia(pinia)
    conversationStore = useConversationStore()
    conversationStore.setDraft('conversation-a', 'reply', {
      content: '<p>stored</p>',
      meta: {
        attachments: [{ id: 1, size: 2, uuid: 'file', filename: 'file.png', content_type: 'image/png' }],
        macro_id: 7,
        macro_actions: [{ type: 'text', value: ['x'], display_value: ['x'] }]
      }
    })
    Object.defineProperty(conversationStore, 'draftsReady', {
      configurable: true,
      value: draftsReady
    })
    host = document.createElement('div')
    document.body.append(host)
    app = createApp({
      setup () {
        manager = useDraftManager(conversationUUID, messageType)
        return () => h('div')
      }
    })
    app.use(pinia)
    app.mount(host)
    manager.htmlContent.value = '<p>typed while loading</p>'
    await settle()
    resolveDraftsReady()
    await settle()
    await settle()

    expect(manager.loadedAttachments.value).toHaveLength(1)
    expect(manager.loadedMacroActions.value).toHaveLength(1)
    expect(manager.loadedMacroID.value).toBe(7)
  })

  it('retries a pending clear after coming back online', async () => {
    deleteDraft.mockRejectedValueOnce(new Error('offline'))
    await mount({ content: '<p>saved</p>', meta: {} })
    manager.clearDraft()
    await settle()
    expect(deleteDraft).toHaveBeenCalledTimes(1)
    window.dispatchEvent(new Event('online'))
    await settle()

    expect(deleteDraft).toHaveBeenCalledTimes(2)
  })

  it('keeps a cross-conversation failure out of the current snapshot', async () => {
    saveDraft.mockRejectedValueOnce(new Error('offline'))
    await mount()
    manager.htmlContent.value = '<p>conversation a</p>'
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    conversationUUID.value = 'conversation-b'
    await settle()
    manager.htmlContent.value = '<p>conversation b</p>'
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    window.dispatchEvent(new Event('online'))
    await settle()

    expect(saveDraft).toHaveBeenCalledTimes(3)
    expect(saveDraft).toHaveBeenLastCalledWith(
      'conversation-a',
      'reply',
      { content: '<p>conversation a</p>', meta: {} }
    )
  })

  it('sends one pagehide request for each pending conversation', async () => {
    saveDraft.mockRejectedValueOnce(new Error('offline'))
    await mount({ content: '<p>saved</p>', meta: {} })
    manager.htmlContent.value = '<p>close now</p>'
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    window.dispatchEvent(new Event('pagehide'))
    await settle()

    expect(saveDraftForPageUnload).toHaveBeenCalledTimes(1)
    expect(saveDraftForPageUnload).toHaveBeenCalledWith(
      'conversation-a',
      'reply',
      { content: '<p>close now</p>', meta: {} }
    )
  })

  it('reopens an unsynced clear as empty instead of restoring the server draft', async () => {
    deleteDraft.mockRejectedValue(new Error('offline'))
    await mount({ content: '<p>saved</p>', meta: {} })
    manager.htmlContent.value = ''
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    app.unmount()
    host.remove()
    await settle()

    await mount({ content: '<p>saved</p>', meta: {} })
    await settle()

    expect(manager.htmlContent.value).toBe('')
    deleteDraft.mockResolvedValue({})
    window.dispatchEvent(new Event('online'))
    await settle()
    conversationUUID.value = 'conversation-b'
    await settle()

    expect(saveDraft).not.toHaveBeenCalled()
  })

  it('updates the store before an in-flight save resolves', async () => {
    let resolveSave
    saveDraft.mockImplementation(() => new Promise((resolve) => { resolveSave = resolve }))
    await mount()
    manager.htmlContent.value = '<p>first</p>'
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    manager.htmlContent.value = '<p>second</p>'
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()

    expect(conversationStore.getDraft('conversation-a', 'reply')).toEqual({
      content: '<p>second</p>',
      meta: {}
    })
    resolveSave?.()
  })

  it('does not cancel the current debounce for another conversation', async () => {
    saveDraft.mockRejectedValueOnce(new Error('offline'))
    await mount()
    manager.htmlContent.value = '<p>current draft</p>'
    await settle()
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()
    conversationUUID.value = 'conversation-b'
    await settle()
    manager.htmlContent.value = '<p>next conversation</p>'
    await settle()
    manager.clearDraft('conversation-a', 'reply')
    await new Promise(resolve => setTimeout(resolve, 600))
    await settle()

    expect(saveDraft).toHaveBeenLastCalledWith(
      'conversation-b',
      'reply',
      { content: '<p>next conversation</p>', meta: {} }
    )
  })
})
