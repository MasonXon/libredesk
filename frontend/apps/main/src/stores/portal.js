import { defineStore } from 'pinia'
import api from '@main/api'
import { usePortalTicketsStore } from '@main/stores/portalTickets'

export const usePortalStore = defineStore('portal', {
  state: () => ({
    loaded: false,
    authenticated: false,
    user: null,
    redirectTo: '',
    config: null
  }),
  getters: {
    isContact: (state) => state.authenticated && state.user?.type === 'contact',
    isAgent: (state) => state.authenticated && state.user?.type === 'agent',
    email: (state) => state.user?.email || '',
    fullName: (state) =>
      [state.user?.first_name, state.user?.last_name].filter(Boolean).join(' ')
  },
  actions: {
    async fetchSession (force = false) {
      if (this.loaded && !force) return this.authenticated
      try {
        const response = await api.getPortalSession()
        const session = response?.data?.data || {}
        this.authenticated = Boolean(session.authenticated)
        this.user = session.user || null
        this.redirectTo = session.redirect_to || ''
      } catch {
        this.authenticated = false
        this.user = null
        this.redirectTo = ''
      } finally {
        this.loaded = true
      }
      return this.authenticated
    },
    async fetchConfig (force = false) {
      if (this.config && !force) return this.config
      const response = await api.getPortalConfig()
      this.config = response?.data?.data || null
      return this.config
    },
    setUser (user) {
      this.user = user
      this.authenticated = Boolean(user)
    },
    async logout () {
      try {
        await api.logout()
      } finally {
        this.resetTickets()
        this.loaded = true
        this.authenticated = false
        this.user = null
        this.redirectTo = ''
        this.config = null
      }
    },
    resetTickets () {
      usePortalTicketsStore().reset()
    }
  }
})
