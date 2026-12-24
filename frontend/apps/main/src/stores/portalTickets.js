import { defineStore } from 'pinia'
import api from '@main/api'
import { handleHTTPError } from '@shared-ui/utils/http.js'

export const usePortalTicketsStore = defineStore('portalTickets', {
  state: () => ({
    tickets: [],
    total: 0,
    count: 0,
    countLoaded: false,
    page: 1,
    totalPages: 1,
    statusFilter: 'open',
    loading: false,
    loadingMore: false,
    error: '',
    initialized: false,
    fetchSeq: 0,
    countSeq: 0
  }),
  actions: {
    async fetchList(status = this.statusFilter, page = 1) {
      if (status !== this.statusFilter) {
        this.tickets = []
        this.page = 1
        this.totalPages = 1
      }
      const seq = ++this.fetchSeq
      this.loadingMore = false
      this.statusFilter = status
      this.loading = true
      this.error = ''
      try {
        const response = await api.getPortalTickets({ status, page })
        if (seq !== this.fetchSeq) return
        const data = response?.data?.data || {}
        this.tickets = data.tickets || []
        this.total = data.total || 0
        this.page = data.page || page
        this.totalPages = data.total_pages || 1
      } catch (error) {
        if (seq !== this.fetchSeq) return
        this.error = handleHTTPError(error).message
      } finally {
        if (seq === this.fetchSeq) {
          this.loading = false
          this.initialized = true
        }
      }
    },
    async fetchCount(force = false) {
      if (this.countLoaded && !force) return
      const seq = ++this.countSeq
      this.countLoaded = true
      try {
        const response = await api.getPortalTickets({ status: '', page: 1 })
        if (seq !== this.countSeq) return
        this.count = response?.data?.data?.total || 0
      } catch {
        if (seq !== this.countSeq) return
        this.countLoaded = false
      }
    },
    async loadMore() {
      if (this.loading || this.loadingMore || this.page >= this.totalPages) return
      const seq = this.fetchSeq
      this.loadingMore = true
      this.error = ''
      try {
        const response = await api.getPortalTickets({
          status: this.statusFilter,
          page: this.page + 1
        })
        if (seq !== this.fetchSeq) return
        const data = response?.data?.data || {}
        this.tickets.push(...(data.tickets || []))
        this.total = data.total || this.total
        this.page = data.page || this.page + 1
        this.totalPages = data.total_pages || this.totalPages
      } catch (error) {
        if (seq !== this.fetchSeq) return
        this.error = handleHTTPError(error).message
      } finally {
        if (seq === this.fetchSeq) {
          this.loadingMore = false
        }
      }
    },
    refresh() {
      return this.fetchList(this.statusFilter, 1)
    },
    reset() {
      const seq = this.fetchSeq + 1
      const countSeq = this.countSeq + 1
      this.$reset()
      this.fetchSeq = seq
      this.countSeq = countSeq
    },
    markRead(number) {
      const ticket = this.tickets.find((item) => String(item.reference_number) === String(number))
      if (ticket) ticket.unread_count = 0
    }
  }
})
