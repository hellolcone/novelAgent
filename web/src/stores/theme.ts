import { computed, onScopeDispose, ref, watch } from 'vue'
import { defineStore } from 'pinia'
import { useStorage } from '@vueuse/core'

export type ThemeMode = 'system' | 'light' | 'dark' | 'sepia'

const COLOR_SCHEME_STORAGE_KEY = 'color-scheme'
const READING_THEME_STORAGE_KEY = 'na-reading-theme'

export const useThemeStore = defineStore('theme', () => {
  const systemDark = ref(
    typeof window !== 'undefined'
      ? window.matchMedia('(prefers-color-scheme: dark)').matches
      : false,
  )

  function readInitialMode(): ThemeMode {
    if (typeof window === 'undefined') return 'light'
    try {
      if (localStorage.getItem(READING_THEME_STORAGE_KEY) === 'sepia') {
        return 'sepia'
      }
      const stored = localStorage.getItem(COLOR_SCHEME_STORAGE_KEY)
      if (stored === 'light' || stored === 'dark' || stored === 'system') {
        return stored
      }
    } catch {
      // Ignore storage access errors
    }
    // Default to warm golden-cream light theme to match the Novel Agent prototype
    return 'light'
  }

  const mode = ref<ThemeMode>(readInitialMode())

  // Studio typography preferences
  const editorFontSize = useStorage<number>('na-editor-font-size', 17)
  const editorLineHeight = useStorage<number>('na-editor-line-height', 1.9)
  const editorMaxWidth = useStorage<number>('na-editor-max-width', 820)
  const focusMode = ref(false)

  const resolvedIsDark = computed<boolean>(() => {
    if (mode.value === 'sepia' || mode.value === 'light') return false
    if (mode.value === 'dark') return true
    return systemDark.value
  })

  const systemStatusLabel = computed<string>(() =>
    systemDark.value ? '跟随系统（当前深色）' : '跟随系统（当前浅色）',
  )

  function syncDomTheme(nextMode: ThemeMode, persist = true): void {
    if (typeof document === 'undefined') return
    const meta = document.querySelector<HTMLMetaElement>('meta[name="color-scheme"]')
    const root = document.documentElement

    if (nextMode === 'sepia') {
      root.dataset.readingTheme = 'sepia'
      if (meta) meta.content = 'light'
      if (persist) {
        try {
          localStorage.setItem(READING_THEME_STORAGE_KEY, 'sepia')
          localStorage.removeItem(COLOR_SCHEME_STORAGE_KEY)
        } catch {
          // Ignore
        }
      }
    } else {
      delete root.dataset.readingTheme
      if (persist) {
        try {
          localStorage.removeItem(READING_THEME_STORAGE_KEY)
          localStorage.setItem(COLOR_SCHEME_STORAGE_KEY, nextMode)
        } catch {
          // Ignore
        }
      }
      if (meta) {
        meta.content = nextMode === 'system' ? 'light dark' : nextMode
      }
    }

    root.classList.toggle('dark', resolvedIsDark.value)
  }

  function setMode(nextMode: ThemeMode): void {
    mode.value = nextMode
    syncDomTheme(nextMode, true)
  }

  watch(resolvedIsDark, (isDark) => {
    if (typeof document !== 'undefined') {
      document.documentElement.classList.toggle('dark', isDark)
    }
  })

  if (typeof window !== 'undefined') {
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    const onMediaChange = (ev: MediaQueryListEvent) => {
      systemDark.value = ev.matches
    }
    const onStorage = (ev: StorageEvent) => {
      if (
        ev.key === null ||
        ev.key === COLOR_SCHEME_STORAGE_KEY ||
        ev.key === READING_THEME_STORAGE_KEY
      ) {
        mode.value = readInitialMode()
        syncDomTheme(mode.value, false)
      }
    }
    media.addEventListener('change', onMediaChange)
    window.addEventListener('storage', onStorage)
    onScopeDispose(() => {
      media.removeEventListener('change', onMediaChange)
      window.removeEventListener('storage', onStorage)
    })

    syncDomTheme(mode.value, false)
  }

  return {
    mode,
    systemDark,
    resolvedIsDark,
    systemStatusLabel,
    editorFontSize,
    editorLineHeight,
    editorMaxWidth,
    focusMode,
    setMode,
  }
})
