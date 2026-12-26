<script setup lang="ts">
import { ref } from 'vue'
import { ElMessage } from 'element-plus'
import { ArrowDown, ArrowRight, FullScreen, MagicStick, Operation } from '@element-plus/icons-vue'
import { chapterApi } from '@/api/chapter'
import { useStudioStore } from '@/stores/studio'
import { useThemeStore } from '@/stores/theme'

const showOutline = defineModel<boolean>('showOutline', { required: true })

const studio = useStudioStore()
const theme = useThemeStore()

const extractingMemory = ref(false)

async function handleExtractMemory(): Promise<void> {
  const targetChapterId = studio.activeChapterId
  if (!targetChapterId || extractingMemory.value) return
  extractingMemory.value = true
  try {
    if (studio.saveState === 'dirty' || studio.saveState === 'error') {
      await studio.saveActiveChapter()
    }
    if (studio.activeChapterId !== targetChapterId) return
    const res = await chapterApi.extractMemory(targetChapterId)
    if (studio.activeChapterId === targetChapterId && res.summary) {
      studio.activeSummary = res.summary
    }
    ElMessage.success('已触发本章记忆沉淀（摘要 / 人物状态 / 伏笔更新）')
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    extractingMemory.value = false
  }
}
</script>

<template>
  <div
    class="h-13 px-4 flex items-center justify-between gap-2 border-0 border-b border-solid border-[var(--na-border)]/70 bg-[var(--na-bg-elevated)] shrink-0"
  >
    <div class="flex items-center gap-2 min-w-0">
      <button
        type="button"
        class="h-8 px-3 rounded-xl text-xs font-medium cursor-pointer border border-solid flex items-center gap-1.5 whitespace-nowrap transition-colors shrink-0"
        :class="
          showOutline
            ? 'border-[var(--na-brand)]/60 bg-[var(--na-brand-soft)] text-[var(--na-brand)]'
            : 'border-[var(--na-border)]/80 bg-[var(--na-bg-subtle)]/50 text-[var(--na-text-secondary)] hover:bg-[var(--na-bg-subtle)] hover:text-[var(--na-text-primary)]'
        "
        @click="showOutline = !showOutline"
      >
        <el-icon :size="12"><component :is="showOutline ? ArrowDown : ArrowRight" /></el-icon>
        <span>本章细纲</span>
        <span
          v-if="studio.draftOutline.trim()"
          class="w-1.5 h-1.5 rounded-full bg-[var(--na-brand)]"
        />
      </button>

      <el-popover v-if="studio.activeSummary" placement="bottom-start" :width="360" trigger="click">
        <template #reference>
          <button
            type="button"
            class="h-8 px-2.5 rounded-xl border-0 bg-transparent text-xs text-[var(--na-text-secondary)] hover:bg-[var(--na-bg-subtle)] hover:text-[var(--na-text-primary)] cursor-pointer whitespace-nowrap transition-colors shrink-0"
          >
            查看记忆摘要
          </button>
        </template>
        <div class="text-xs leading-relaxed">
          <div class="font-semibold mb-1 text-[var(--na-brand)]">本章自动沉淀摘要</div>
          <p class="m-0 whitespace-pre-wrap text-[var(--na-text-secondary)]">
            {{ studio.activeSummary }}
          </p>
        </div>
      </el-popover>
    </div>

    <div class="flex items-center gap-1.5 shrink-0">
      <el-tooltip
        content="由 AI 自动提取本章摘要、人物状态变动与新埋/回收的伏笔"
        placement="bottom"
      >
        <el-button
          size="small"
          type="primary"
          plain
          round
          :icon="MagicStick"
          :loading="extractingMemory"
          class="!h-8 !px-3"
          @click="handleExtractMemory"
        >
          沉淀记忆
        </el-button>
      </el-tooltip>

      <button
        type="button"
        class="h-8 px-2.5 rounded-xl border-0 bg-transparent text-xs text-[var(--na-text-secondary)] hover:bg-[var(--na-bg-subtle)] hover:text-[var(--na-text-primary)] cursor-pointer whitespace-nowrap transition-colors"
        @click="studio.formatParagraphIndent"
      >
        段首缩进
      </button>

      <!-- Typography Settings Popover -->
      <el-popover placement="bottom-end" :width="260" trigger="click">
        <template #reference>
          <button
            type="button"
            class="h-8 px-2.5 rounded-xl border-0 bg-transparent text-xs text-[var(--na-text-secondary)] hover:bg-[var(--na-bg-subtle)] hover:text-[var(--na-text-primary)] cursor-pointer flex items-center gap-1 whitespace-nowrap transition-colors"
          >
            <el-icon :size="13"><Operation /></el-icon>
            <span>排版</span>
          </button>
        </template>
        <div class="flex flex-col gap-3 p-1 text-xs">
          <div>
            <div class="flex justify-between mb-1">
              <span class="muted-text">正文字号</span>
              <span>{{ theme.editorFontSize }}px</span>
            </div>
            <el-slider v-model="theme.editorFontSize" :min="14" :max="22" :step="1" size="small" />
          </div>

          <div>
            <div class="flex justify-between mb-1">
              <span class="muted-text">段落行距</span>
              <span>{{ theme.editorLineHeight }}</span>
            </div>
            <el-slider
              v-model="theme.editorLineHeight"
              :min="1.5"
              :max="2.3"
              :step="0.1"
              size="small"
            />
          </div>

          <div>
            <div class="flex justify-between mb-1">
              <span class="muted-text">版心宽度</span>
              <span>{{ theme.editorMaxWidth }}px</span>
            </div>
            <el-slider
              v-model="theme.editorMaxWidth"
              :min="640"
              :max="1400"
              :step="20"
              size="small"
            />
          </div>
        </div>
      </el-popover>

      <el-tooltip
        :content="theme.focusMode ? '退出专注模式' : '专注模式（收起两侧栏）'"
        placement="bottom"
      >
        <button
          type="button"
          class="h-8 px-2.5 rounded-xl border-0 text-xs cursor-pointer flex items-center gap-1 whitespace-nowrap transition-colors"
          :class="
            theme.focusMode
              ? 'bg-[var(--na-brand-soft)] text-[var(--na-brand)] font-medium'
              : 'bg-transparent text-[var(--na-text-secondary)] hover:bg-[var(--na-bg-subtle)] hover:text-[var(--na-text-primary)]'
          "
          @click="theme.focusMode = !theme.focusMode"
        >
          <el-icon :size="13"><FullScreen /></el-icon>
          <span>专注</span>
        </button>
      </el-tooltip>
    </div>
  </div>
</template>
