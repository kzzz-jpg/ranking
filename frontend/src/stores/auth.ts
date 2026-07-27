import { defineStore } from 'pinia'
import { api } from '../api'

interface AuthState {
  id: number | null
  ready: boolean
}

export const useAuthStore = defineStore('auth', {
  state: (): AuthState => ({ id: null, ready: false }),
  getters: {
    isLoggedIn: (s) => s.id !== null,
  },
  actions: {
    async check() {
      try {
        const r = await api.me()
        this.id = r.id
      } catch {
        this.id = null
      } finally {
        this.ready = true
      }
    },
    async login(username: string, password: string) {
      await api.login(username, password)
      await this.check()
    },
    async logout() {
      await api.logout()
      this.id = null
    },
  },
})