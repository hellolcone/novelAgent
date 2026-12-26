import { computed, ref, shallowRef, watch } from 'vue'
import { defineStore } from 'pinia'
import { useDebounceFn } from '@vueuse/core'
import { novelApi } from '@/api/novel'
import { chapterApi } from '@/api/chapter'
import { characterApi } from '@/api/character'
import type { Chapter, Character, CharacterBody, Novel, NovelBody } from '@/types/novel'

export type SaveState = 'saved' | 'saving' | 'dirty' | 'error'
export type AdoptMode = 'cursor' | 'append' | 'replace'

export interface AdoptionSnapshot {
  chapterId: number
  previousContent: string
  label: string
  createdAt: number
}

export function countNovelWords(text: string): number {
  if (!text) return 0
  let count = 0
  for (let i = 0; i < text.length; i++) {
    const code = text.charCodeAt(i)
    if (
      code === 32 ||
      (code >= 9 && code <= 13) ||
      code === 160 ||
      code === 12288 ||
      code === 65279
    ) {
      continue
    }
    count++
  }
  return count
}

function stripChapterContent(chapter: Chapter): Chapter {
  if (!chapter.content) return chapter
  return { ...chapter, content: '' }
}

export const useStudioStore = defineStore('studio', () => {
  const currentNovel = ref<Novel | null>(null)
  const chapters = ref<Chapter[]>([])
  const characters = ref<Character[]>([])
  const activeChapterId = ref<number | null>(null)

  const loadingStudio = ref(false)
  const loadingChapter = ref(false)

  // Controlled editor draft state for the active chapter
  const draftTitle = ref('')
  const draftOutline = ref('')
  const draftContent = shallowRef('')
  const activeSummary = ref('')
  const saveState = ref<SaveState>('saved')
  const lastSavedAt = ref<number | null>(null)
  const liveWordCount = ref(0)

  // 单调草稿版本号与请求序号，防止保存期打字被误标「已保存」或并发切章/切书串写
  let draftRevision = 0
  let activeSavePromise: Promise<Chapter | null> | null = null
  let chapterRequestSeq = 0
  let studioRequestSeq = 0

  // Undo stack specifically for AI adoption operations
  const adoptionSnapshots = ref<AdoptionSnapshot[]>([])

  const sortedChapters = computed<Chapter[]>(() =>
    [...chapters.value].sort((a, b) => a.seq - b.seq || a.id - b.id),
  )

  const activeChapter = computed<Chapter | null>(
    () => chapters.value.find((ch) => ch.id === activeChapterId.value) ?? null,
  )

  const updateWordCountDebounced = useDebounceFn(
    (text: string) => {
      liveWordCount.value = countNovelWords(text)
    },
    250,
    { maxWait: 800 },
  )

  watch(draftContent, (text) => {
    updateWordCountDebounced(text)
  })

  const canUndoAdoption = computed<boolean>(() => {
    const top = adoptionSnapshots.value[adoptionSnapshots.value.length - 1]
    return Boolean(top && top.chapterId === activeChapterId.value)
  })

  function hydrateDraft(chapter: Chapter | null): void {
    draftRevision++
    if (!chapter) {
      draftTitle.value = ''
      draftOutline.value = ''
      draftContent.value = ''
      activeSummary.value = ''
      liveWordCount.value = 0
      saveState.value = 'saved'
      return
    }
    draftTitle.value = chapter.title
    draftOutline.value = chapter.outline ?? ''
    draftContent.value = chapter.content ?? ''
    activeSummary.value = chapter.summary ?? ''
    liveWordCount.value = countNovelWords(draftContent.value)
    saveState.value = 'saved'
    lastSavedAt.value = chapter.updated_at ? chapter.updated_at * 1000 : Date.now()
  }

  function markDirty(): void {
    if (!activeChapterId.value) return
    draftRevision++
    if (saveState.value !== 'saving') {
      saveState.value = 'dirty'
    }
  }

  async function saveActiveChapter(opts?: {
    saveSummary?: boolean
    saveChunks?: boolean
  }): Promise<Chapter | null> {
    const chapterId = activeChapterId.value
    if (!chapterId) return null

    // 若上一轮保存仍在途，先等待其完成；完成后若期间有新编辑或本次要求摘要/切块同步，则继续执行本次保存
    if (activeSavePromise) {
      await activeSavePromise.catch(() => null)
      if (activeChapterId.value !== chapterId) return null
      const needsSyncFlags = Boolean(opts?.saveSummary || opts?.saveChunks)
      if (saveState.value !== 'dirty' && saveState.value !== 'error' && !needsSyncFlags) {
        return activeChapter.value
      }
    }

    const savingRevision = draftRevision
    saveState.value = 'saving'
    const runSave = (async (): Promise<Chapter | null> => {
      try {
        const updated = await chapterApi.update(chapterId, {
          title: draftTitle.value.trim() || '未命名章节',
          outline: draftOutline.value,
          content: draftContent.value,
          save_summary: Boolean(opts?.saveSummary),
          save_chunks: Boolean(opts?.saveChunks),
        })
        const idx = chapters.value.findIndex((c) => c.id === chapterId)
        if (idx !== -1) {
          chapters.value[idx] = stripChapterContent(updated)
        }
        if (activeChapterId.value === chapterId) {
          activeSummary.value = updated.summary ?? activeSummary.value
          lastSavedAt.value = Date.now()
          // 若保存请求在途期间用户又继续输入，保持 dirty 状态以便续约保存，不丢失新编辑
          saveState.value = draftRevision === savingRevision ? 'saved' : 'dirty'
        }
        return updated
      } catch (err) {
        if (activeChapterId.value === chapterId) {
          saveState.value = 'error'
        }
        throw err
      } finally {
        activeSavePromise = null
      }
    })()

    activeSavePromise = runSave
    return runSave
  }

  async function selectChapter(chapterId: number): Promise<void> {
    if (activeChapterId.value === chapterId) return
    if (activeSavePromise) {
      await activeSavePromise.catch(() => null)
    }
    if (activeChapterId.value && saveState.value === 'dirty') {
      await saveActiveChapter().catch(() => null)
    }

    const reqSeq = ++chapterRequestSeq
    loadingChapter.value = true
    activeChapterId.value = chapterId
    const localMatch = chapters.value.find((c) => c.id === chapterId) ?? null
    hydrateDraft(localMatch)

    try {
      const full = await chapterApi.get(chapterId)
      const idx = chapters.value.findIndex((c) => c.id === chapterId)
      if (idx !== -1) {
        chapters.value[idx] = stripChapterContent(full)
      }
      if (reqSeq === chapterRequestSeq && activeChapterId.value === chapterId) {
        hydrateDraft(full)
      }
    } finally {
      if (reqSeq === chapterRequestSeq) {
        loadingChapter.value = false
      }
    }
  }

  async function loadStudio(novelId: number, preferredChapterId?: number): Promise<void> {
    const reqSeq = ++studioRequestSeq
    loadingStudio.value = true
    currentNovel.value = null
    chapters.value = []
    characters.value = []
    activeChapterId.value = null
    adoptionSnapshots.value = []
    lastSavedAt.value = null
    hydrateDraft(null)

    try {
      const [novelRes, chaptersRes, charactersRes] = await Promise.allSettled([
        novelApi.get(novelId),
        chapterApi.listByNovel(novelId),
        characterApi.listByNovel(novelId),
      ])
      if (reqSeq !== studioRequestSeq) return

      if (novelRes.status === 'fulfilled') {
        currentNovel.value = novelRes.value
      } else {
        throw novelRes.reason
      }

      if (chaptersRes.status === 'fulfilled') {
        chapters.value = chaptersRes.value.chapters ?? []
      }

      if (charactersRes.status === 'fulfilled') {
        characters.value = charactersRes.value.characters ?? []
      }

      const ordered = sortedChapters.value
      const target =
        (preferredChapterId && ordered.find((c) => c.id === preferredChapterId)) || ordered[0]

      if (target) {
        await selectChapter(target.id)
      }
    } finally {
      if (reqSeq === studioRequestSeq) {
        loadingStudio.value = false
      }
    }
  }

  async function createNextChapter(customTitle?: string): Promise<Chapter | null> {
    if (!currentNovel.value) return null
    if (activeChapterId.value && saveState.value === 'dirty') {
      await saveActiveChapter().catch(() => null)
    }

    const maxSeq = chapters.value.reduce((max, item) => Math.max(max, item.seq), 0)
    const nextSeq = maxSeq + 1
    const created = await chapterApi.create(currentNovel.value.id, {
      seq: nextSeq,
      title: customTitle?.trim() || `第 ${nextSeq} 章`,
      outline: '',
      content: '',
    })
    chapters.value.push(stripChapterContent(created))
    activeChapterId.value = created.id
    hydrateDraft(created)
    return created
  }

  async function removeChapter(chapterId: number): Promise<void> {
    await chapterApi.remove(chapterId)
    chapters.value = chapters.value.filter((c) => c.id !== chapterId)
    if (activeChapterId.value === chapterId) {
      const next = sortedChapters.value[0] ?? null
      activeChapterId.value = null
      hydrateDraft(null)
      // 列表接口不含章节正文，切到下一章必须通过 selectChapter 拉取完整正文，避免空草稿覆盖原正文
      if (next) {
        await selectChapter(next.id)
      }
    }
  }

  async function updateNovelSettings(payload: NovelBody): Promise<Novel | null> {
    if (!currentNovel.value) return null
    const updated = await novelApi.update(currentNovel.value.id, payload)
    currentNovel.value = updated
    return updated
  }

  async function addCharacter(payload: CharacterBody): Promise<Character | null> {
    if (!currentNovel.value) return null
    const created = await characterApi.create(currentNovel.value.id, payload)
    characters.value.push(created)
    return created
  }

  async function editCharacter(id: number, payload: CharacterBody): Promise<Character> {
    const updated = await characterApi.update(id, payload)
    const idx = characters.value.findIndex((c) => c.id === id)
    if (idx !== -1) {
      characters.value[idx] = updated
    }
    return updated
  }

  async function removeCharacter(id: number): Promise<void> {
    await characterApi.remove(id)
    characters.value = characters.value.filter((c) => c.id !== id)
  }

  function applyAiContent(
    aiText: string,
    mode: AdoptMode,
    selection?: { start: number; end: number },
  ): number {
    const clean = aiText.trim()
    if (!clean || !activeChapterId.value) return draftContent.value.length

    adoptionSnapshots.value.push({
      chapterId: activeChapterId.value,
      previousContent: draftContent.value,
      label: mode === 'append' ? '追加至章末' : mode === 'replace' ? '替换选中段落' : '插入光标处',
      createdAt: Date.now(),
    })
    if (adoptionSnapshots.value.length > 15) {
      adoptionSnapshots.value.shift()
    }

    const original = draftContent.value
    let nextCursor = original.length

    const clampedStart = selection
      ? Math.max(0, Math.min(selection.start, original.length))
      : original.length
    const clampedEnd = selection
      ? Math.max(clampedStart, Math.min(selection.end, original.length))
      : clampedStart

    if (mode === 'append') {
      const separator = original.length > 0 && !original.endsWith('\n\n') ? '\n\n' : ''
      draftContent.value = `${original}${separator}${clean}`
      nextCursor = draftContent.value.length
    } else if (mode === 'replace' && selection && clampedEnd > clampedStart) {
      const before = original.slice(0, clampedStart)
      const after = original.slice(clampedEnd)
      draftContent.value = `${before}${clean}${after}`
      nextCursor = before.length + clean.length
    } else {
      const pos = clampedStart
      const before = original.slice(0, pos)
      const after = original.slice(pos)
      draftContent.value = `${before}${clean}${after}`
      nextCursor = before.length + clean.length
    }

    markDirty()
    return nextCursor
  }

  function undoLastAdoption(): boolean {
    const lastIdx = adoptionSnapshots.value.length - 1
    const snapshot = adoptionSnapshots.value[lastIdx]
    if (!snapshot || snapshot.chapterId !== activeChapterId.value) return false

    draftContent.value = snapshot.previousContent
    adoptionSnapshots.value.pop()
    markDirty()
    return true
  }

  function formatParagraphIndent(): void {
    if (!draftContent.value.trim() || !activeChapterId.value) return
    const lines = draftContent.value.split('\n')
    const formatted = lines
      .map((line) => {
        const trimmed = line.replace(/^[\s\u3000]+/, '')
        return trimmed ? `\u3000\u3000${trimmed}` : ''
      })
      .join('\n')
    if (formatted === draftContent.value) return
    adoptionSnapshots.value.push({
      chapterId: activeChapterId.value,
      previousContent: draftContent.value,
      label: '段首缩进排版',
      createdAt: Date.now(),
    })
    if (adoptionSnapshots.value.length > 15) {
      adoptionSnapshots.value.shift()
    }
    draftContent.value = formatted
    markDirty()
  }

  function reset(): void {
    studioRequestSeq++
    chapterRequestSeq++
    activeSavePromise = null
    currentNovel.value = null
    chapters.value = []
    characters.value = []
    activeChapterId.value = null
    loadingStudio.value = false
    loadingChapter.value = false
    adoptionSnapshots.value = []
    lastSavedAt.value = null
    hydrateDraft(null)
  }

  return {
    currentNovel,
    chapters,
    sortedChapters,
    characters,
    activeChapterId,
    activeChapter,
    loadingStudio,
    loadingChapter,
    draftTitle,
    draftOutline,
    draftContent,
    activeSummary,
    saveState,
    lastSavedAt,
    liveWordCount,
    canUndoAdoption,
    loadStudio,
    selectChapter,
    saveActiveChapter,
    createNextChapter,
    removeChapter,
    updateNovelSettings,
    addCharacter,
    editCharacter,
    removeCharacter,
    markDirty,
    applyAiContent,
    undoLastAdoption,
    formatParagraphIndent,
    reset,
  }
})
