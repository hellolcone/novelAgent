import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { authApi } from '@/api/auth'
import { userApi } from '@/api/user'
import { useStudioStore } from '@/stores/studio'
import { useAgentRunStore } from '@/stores/agentRun'
import { usePipelineStore } from '@/stores/pipeline'
import type { ChangePasswordReq, LoginReq, RegisterReq, UserInfo } from '@/types/auth'
import {
  clearLegacyTokens,
  clearStoredAuth,
  getStoredUser,
  setStoredUser,
  subscribeAuthSync,
} from '@/utils/tokenStorage'

export const useAuthStore = defineStore('auth', () => {
  clearLegacyTokens()
  const user = ref<UserInfo | null>(getStoredUser())
  const initialized = ref(false)
  const loadingProfile = ref(false)
  const loggingOut = ref(false)
  let initPromise: Promise<void> | null = null

  function clearUserBoundStores(): void {
    try {
      useAgentRunStore().resetSession()
      useStudioStore().reset()
      usePipelineStore().reset()
    } catch {
      // Pinia may not be active during early bootstrap
    }
  }

  const isAuthenticated = computed<boolean>(() => user.value !== null)

  const displayName = computed<string>(() => {
    if (!user.value) return '未登录创作者'
    return user.value.username || user.value.email.split('@')[0] || user.value.email
  })

  subscribeAuthSync((event) => {
    if (event.type === 'USER_UPDATED') {
      user.value = event.user
    } else if (event.type === 'LOGOUT') {
      user.value = null
      clearUserBoundStores()
    }
  })

  async function login(payload: LoginReq): Promise<void> {
    const resp = await authApi.login({
      ...payload,
      device: payload.device ?? 'web-browser',
    })
    user.value = resp.user
    setStoredUser(resp.user)
    initialized.value = true
  }

  async function register(payload: RegisterReq): Promise<void> {
    const resp = await authApi.register(payload)
    user.value = resp.user
    setStoredUser(resp.user)
    initialized.value = true
  }

  async function fetchMe(silent = false): Promise<UserInfo | null> {
    loadingProfile.value = true
    try {
      const profile = await authApi.me(silent)
      user.value = profile
      setStoredUser(profile)
      return profile
    } catch {
      return null
    } finally {
      loadingProfile.value = false
    }
  }

  async function initAuth(): Promise<void> {
    if (initialized.value) return
    if (initPromise) return initPromise
    initPromise = (async () => {
      try {
        // 以 HttpOnly Cookie 会话为准向后端探测当前登录态：
        // 若有效则同步最新用户资料；若过期/被单点登录踢下线，401 拦截器会自动清空本地状态。
        const profile = await fetchMe(true)
        if (!profile && user.value) {
          clearStoredAuth(false)
        }
      } finally {
        initialized.value = true
        initPromise = null
      }
    })()
    return initPromise
  }

  async function updateUsername(username: string): Promise<UserInfo> {
    const updated = await userApi.updateProfile({ username })
    user.value = updated
    setStoredUser(updated)
    return updated
  }

  async function changePassword(payload: ChangePasswordReq): Promise<void> {
    await userApi.changePassword(payload)
  }

  async function logout(): Promise<void> {
    loggingOut.value = true
    try {
      await authApi.logout()
    } finally {
      clearStoredAuth()
      setTimeout(() => {
        loggingOut.value = false
      }, 0)
    }
  }

  function forceClear(): void {
    clearStoredAuth()
  }

  return {
    user,
    initialized,
    loadingProfile,
    loggingOut,
    isAuthenticated,
    displayName,
    login,
    register,
    fetchMe,
    initAuth,
    logout,
    updateUsername,
    changePassword,
    forceClear,
  }
})
