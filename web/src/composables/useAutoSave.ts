import { onBeforeUnmount, onMounted } from 'vue'
import { ElMessage } from 'element-plus'
import { useStudioStore } from '@/stores/studio'
import { useSettingsStore } from '@/stores/settings'

export function useAutoSave() {
  const studio = useStudioStore()
  const settingsStore = useSettingsStore()

  async function saveNow(): Promise<void> {
    if (!studio.activeChapterId) return
    const saveSummary = Boolean(settingsStore.settings.writing.saveSummaryOnSave)
    const saveChunks = Boolean(settingsStore.settings.writing.saveChunksOnSave)
    try {
      const saved = await studio.saveActiveChapter({ saveSummary, saveChunks })
      if (!saved) return
      const tags: string[] = []
      if (saveSummary) tags.push('摘要')
      if (saveChunks) tags.push('正文切块')
      ElMessage.success({
        message:
          tags.length > 0 ? `章节已保存（已触发 ${tags.join(' + ')} 记忆同步）` : '章节已保存',
        duration: 1600,
      })
    } catch {
      // Handled by client interceptor
    }
  }

  function onKeyDown(e: KeyboardEvent): void {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 's') {
      e.preventDefault()
      void saveNow()
    }
  }

  function onBeforeUnload(e: BeforeUnloadEvent): void {
    if (!settingsStore.settings.writing.warnUnsaved) return
    if (studio.saveState === 'dirty' || studio.saveState === 'saving') {
      e.preventDefault()
      e.returnValue = ''
    }
  }

  onMounted(() => {
    window.addEventListener('keydown', onKeyDown)
    window.addEventListener('beforeunload', onBeforeUnload)
  })

  onBeforeUnmount(() => {
    window.removeEventListener('keydown', onKeyDown)
    window.removeEventListener('beforeunload', onBeforeUnload)
  })

  return {
    saveNow,
  }
}
