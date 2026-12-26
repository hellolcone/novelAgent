<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { DocumentAdd } from '@element-plus/icons-vue'
import { useStudioStore } from '@/stores/studio'
import type { AdoptMode } from '@/stores/studio'
import { useThemeStore } from '@/stores/theme'
import { useAutoSave } from '@/composables/useAutoSave'
import EditorToolbar from './EditorToolbar.vue'
import EditorStatusBar from './EditorStatusBar.vue'

const studio = useStudioStore()
const theme = useThemeStore()
const { saveNow } = useAutoSave()

const textareaRef = ref<HTMLTextAreaElement | null>(null)
const showOutline = ref(false)
const creatingFirst = ref(false)

let selectionStart = 0
let selectionEnd = 0
const selectedLength = ref(0)

watch(
  () => studio.activeChapterId,
  () => {
    selectionStart = 0
    selectionEnd = 0
    selectedLength.value = 0
  },
)

function syncSelection(): void {
  const el = textareaRef.value
  if (!el) return
  selectionStart = el.selectionStart ?? 0
  selectionEnd = el.selectionEnd ?? 0
  const nextLen = Math.max(0, selectionEnd - selectionStart)
  if (selectedLength.value !== nextLen) {
    selectedLength.value = nextLen
  }
}

function onTitleInput(val: string): void {
  studio.draftTitle = val
  studio.markDirty()
}

function onOutlineInput(val: string): void {
  studio.draftOutline = val
  studio.markDirty()
}

function onContentInput(event: Event): void {
  const target = event.target as HTMLTextAreaElement
  studio.draftContent = target.value
  syncSelection()
  studio.markDirty()
}

async function handleCreateFirstChapter(): Promise<void> {
  if (creatingFirst.value) return
  creatingFirst.value = true
  try {
    await studio.createNextChapter('第 1 章 序幕')
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    creatingFirst.value = false
  }
}

async function adoptAiText(text: string, mode: AdoptMode): Promise<void> {
  if (!studio.activeChapterId) {
    ElMessage.warning('请先创建或选择一个章节再采纳正文')
    return
  }
  if (mode === 'replace' && selectedLength.value === 0) {
    ElMessage.info('当前未框选正文段落，已改为插入到光标位置')
  }

  const nextPos = studio.applyAiContent(
    text,
    mode === 'replace' && selectedLength.value === 0 ? 'cursor' : mode,
    { start: selectionStart, end: selectionEnd },
  )

  await nextTick()
  const el = textareaRef.value
  if (el) {
    el.focus()
    el.setSelectionRange(nextPos, nextPos)
    selectionStart = nextPos
    selectionEnd = nextPos
    selectedLength.value = 0
  }
  ElMessage.success('已采纳至正文（底部可一键撤回）')
}

defineExpose({
  adoptAiText,
  hasSelection: computed(() => selectedLength.value > 0),
})
</script>

<template>
  <div class="h-full flex flex-col overflow-hidden bg-[var(--na-bg-editor)]">
    <!-- Empty state if novel has no chapter yet -->
    <div v-if="!studio.activeChapterId" class="flex-1 flex items-center justify-center p-6 md:p-10">
      <div
        class="w-full max-w-md surface-card !bg-[var(--na-bg-elevated)]/95 px-8 py-10 flex flex-col items-center text-center"
      >
        <div
          class="w-12 h-12 rounded-2xl bg-[var(--na-brand-soft)] text-[var(--na-brand)] flex items-center justify-center mb-4"
        >
          <el-icon :size="24"><DocumentAdd /></el-icon>
        </div>
        <h3 class="text-lg font-semibold m-0 mb-2 text-[var(--na-text-primary)]">
          开启本书的第一章
        </h3>
        <p class="text-sm muted-text m-0 mb-6 leading-relaxed">
          当前作品尚未选择或创建章节。新建章节后即可在纯净画布中撰写细纲与正文，或让右侧多角色 Agent
          协作生成初稿。
        </p>
        <el-button
          type="primary"
          size="large"
          :icon="DocumentAdd"
          :loading="creatingFirst"
          @click="handleCreateFirstChapter"
        >
          立即创建第 1 章
        </el-button>
      </div>
    </div>

    <template v-else>
      <!-- Top Editor Toolbar -->
      <EditorToolbar v-model:show-outline="showOutline" />

      <!-- Collapsible Chapter Outline Drawer -->
      <div
        v-if="showOutline"
        class="px-6 py-3 border-b border-solid border-[var(--na-border)] bg-[var(--na-bg-subtle)] shrink-0"
      >
        <div class="mx-auto" :style="{ maxWidth: `${theme.editorMaxWidth / 16}rem` }">
          <div class="text-xs font-medium muted-text mb-1.5">
            本章剧情细纲 / 场景节拍（Agent 续写本章时会自动读取）
          </div>
          <el-input
            :model-value="studio.draftOutline"
            type="textarea"
            :rows="3"
            :disabled="studio.loadingChapter"
            placeholder="例如：1. 主角夜探旧祠堂发现残碑；2. 遭遇守夜人试探；3. 结尾埋下玉佩裂纹伏笔..."
            @update:model-value="onOutlineInput"
          />
        </div>
      </div>

      <!-- Main Centered Pure Text Writing Surface -->
      <div
        class="flex-1 min-h-0 overflow-y-auto na-scroller px-6 md:px-10 py-6 flex flex-col items-center"
        style="scrollbar-gutter: stable; overscroll-behavior: contain"
      >
        <div
          class="w-full flex-1 flex flex-col"
          :style="{ maxWidth: `${theme.editorMaxWidth / 16}rem` }"
        >
          <!-- Chapter Title Input -->
          <input
            :value="studio.draftTitle"
            type="text"
            :disabled="studio.loadingChapter"
            placeholder="输入章节标题..."
            class="w-full bg-transparent border-0 border-b border-dashed border-[var(--na-border)] pb-3 mb-5 text-2xl font-bold text-[var(--na-text-primary)] outline-none focus:border-[var(--na-brand)] disabled:opacity-60"
            @input="onTitleInput(($event.target as HTMLInputElement).value)"
          />

          <!-- Pure Novel Content Textarea -->
          <textarea
            ref="textareaRef"
            :value="studio.draftContent"
            :disabled="studio.loadingChapter"
            placeholder="在此落笔正文，或在右侧向多角色 Agent 发送本章创作指令..."
            class="w-full flex-1 min-h-[60vh] resize-none bg-transparent border-0 outline-none text-[var(--na-text-primary)] placeholder:text-[var(--na-text-muted)] leading-relaxed disabled:opacity-60"
            :style="{
              fontSize: `${theme.editorFontSize / 16}rem`,
              lineHeight: String(theme.editorLineHeight),
              fontFamily: `'Source Han Serif SC', 'Noto Serif SC', 'Songti SC', 'PingFang SC', serif`,
              fieldSizing: 'content',
            }"
            @input="onContentInput"
            @select="syncSelection"
            @keyup="syncSelection"
            @mouseup="syncSelection"
            @click="syncSelection"
          />
        </div>
      </div>

      <!-- Bottom Status & Safety Undo Bar -->
      <EditorStatusBar :selected-length="selectedLength" @save="saveNow" />
    </template>
  </div>
</template>
