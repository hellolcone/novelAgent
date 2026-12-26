import type { UserInfo } from '@/types/auth'

const LEGACY_TOKENS_KEY = 'novel_agent_tokens_v1'
const USER_KEY = 'novel_agent_user_v1'
const CHANNEL_NAME = 'novel_agent_auth_channel'

export type AuthSyncEvent = { type: 'USER_UPDATED'; user: UserInfo } | { type: 'LOGOUT' }

type AuthSyncListener = (event: AuthSyncEvent) => void

const listeners = new Set<AuthSyncListener>()
let channel: BroadcastChannel | null = null

function ensureChannel(): BroadcastChannel | null {
  if (typeof window === 'undefined' || typeof BroadcastChannel === 'undefined') {
    return null
  }
  if (!channel) {
    channel = new BroadcastChannel(CHANNEL_NAME)
    channel.onmessage = (ev: MessageEvent<AuthSyncEvent>) => {
      if (ev.data) {
        listeners.forEach((fn) => fn(ev.data))
      }
    }
  }
  return channel
}

export function subscribeAuthSync(listener: AuthSyncListener): () => void {
  ensureChannel()
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

function notifyAll(event: AuthSyncEvent, broadcast = true): void {
  listeners.forEach((fn) => fn(event))
  if (broadcast) {
    ensureChannel()?.postMessage(event)
  }
}

/** 清理早期双 Token 方案遗留在 localStorage 中的明文令牌，避免残余暴露 */
export function clearLegacyTokens(): void {
  try {
    localStorage.removeItem(LEGACY_TOKENS_KEY)
  } catch {
    // Ignore storage errors
  }
}

export function getStoredUser(): UserInfo | null {
  try {
    const raw = localStorage.getItem(USER_KEY)
    if (!raw) return null
    const parsed = JSON.parse(raw) as unknown
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return null
    const candidate = parsed as Partial<UserInfo>
    if (typeof candidate.id !== 'number' || typeof candidate.email !== 'string') return null
    return candidate as UserInfo
  } catch {
    return null
  }
}

export function setStoredUser(user: UserInfo, broadcast = true): void {
  try {
    localStorage.setItem(USER_KEY, JSON.stringify(user))
  } catch {
    // Ignore storage errors
  }
  notifyAll({ type: 'USER_UPDATED', user }, broadcast)
}

export function clearStoredAuth(broadcast = true): void {
  try {
    localStorage.removeItem(LEGACY_TOKENS_KEY)
    localStorage.removeItem(USER_KEY)
  } catch {
    // Ignore storage errors; still broadcast LOGOUT to clear in-memory auth state
  }
  notifyAll({ type: 'LOGOUT' }, broadcast)
}
