import { createApp } from 'vue'
import { createPinia } from 'pinia'
import { initI18n } from './i18n'
import { useAppSettingsStore } from './stores/appSettings'
import router from './router'
import { emitter } from './emitter'
import api from './api'
import localMessages from '../../../../i18n/en-US.json'
import localMessagesZh from '../../../../i18n/zh-CN.json'
import '@shared-ui/assets/styles/main.scss'
import '@shared-ui/utils/string.js'
import Root from './Root.vue'

const PORTAL_LOCALES = ['zh-CN', 'en-US']

const setFavicon = (url) => {
  let link = document.createElement("link")
  link.rel = "icon"
  document.head.appendChild(link)
  link.href = url
}

const cookieValue = (name) => {
  const prefix = `${name}=`
  return document.cookie
    .split(';')
    .map((part) => part.trim())
    .find((part) => part.startsWith(prefix))
    ?.slice(prefix.length)
}

async function initApp () {
  const config = (await api.getConfig()).data.data
  const path = window.location.pathname
  const isPortalPath = path === '/portal' || path.startsWith('/portal/')
  const configLang = config['app.lang']
  let lang = configLang || 'en-US'
  if (isPortalPath) {
    const cookieLang = cookieValue('libredesk_portal_locale')
    if (PORTAL_LOCALES.includes(cookieLang)) lang = cookieLang
    else if (PORTAL_LOCALES.includes(configLang)) lang = configLang
    else lang = 'en-US'
  }
  window.__APP_LANG__ = lang
  let remoteMessages = {}
  try {
    remoteMessages = (await api.getLanguage(lang)).data || {}
  } catch (error) {
    console.warn('Failed to load server language pack; using local messages', error)
  }

  // Set favicon.
  if (config['app.favicon_url'])
    setFavicon(config['app.favicon_url'])

  // Initialize i18n.
  const i18nConfig = {
    legacy: false,
    locale: lang,
    fallbackLocale: 'en-US',
    messages: {
      [lang]: {
        ...(lang === 'en-US' ? localMessages : {}),
        ...(lang === 'zh-CN' ? localMessagesZh : {}),
        ...remoteMessages,
        'globals.terms.settings': lang === 'zh-CN' ? '设置' : 'Settings',
        'conversation.myInbox': lang === 'zh-CN' ? '我的' : 'Mine',
        'report.overviewDescription':
          lang === 'zh-CN'
            ? '过去 {days} 天团队处理会话的情况。'
            : 'How the team handled conversations over the last {days} days.'
      }
    }
  }

  const i18n = initI18n(i18nConfig)
  const app = createApp(Root)
  app.config.globalProperties.emitter = emitter
  const pinia = createPinia()
  app.use(pinia)

  // Fetch and store app settings in store (after pinia is initialized)
  const settingsStore = useAppSettingsStore()

  // Store the public config in the store
  settingsStore.setPublicConfig(config)

  try {
    await settingsStore.fetchSettings('general')
  } catch (error) {
    // Pass
  }

  app.use(router)
  app.use(i18n)
  app.mount('#app')
}

initApp().catch((error) => {
  console.error('Error initializing app: ', error)
})
