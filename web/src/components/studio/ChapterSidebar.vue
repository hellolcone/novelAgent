<script setup lang="ts">
import { ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, DocumentAdd } from '@element-plus/icons-vue'
import { useStudioStore } from '@/stores/studio'
import type { Chapter } from '@/types/novel'

const studio = useStudioStore()

const creating = ref(false)
const newTitle = ref('')
const showQuickInput = ref(false)

function handleCreateKeydown(e: Event | KeyboardEvent): void {
  if ('isComposing' in e && (e.isComposing || e.keyCode === 229)) return
  void handleCreateChapter()
}

async function handleCreateChapter(): Promise<void> {
  if (creating.value) return
  creating.value = true
  try {
    const ch = await studio.createNextChapter(newTitle.value)
    if (ch) {
      ElMessage.success(`已创建《${ch.title}》`)
      newTitle.value = ''
      showQuickInput.value = false
    }
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    creating.value = false
  }
}

async function handleDeleteChapter(chapter: Chapter): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `确定删除「第 ${chapter.seq} 章 · ${chapter.title}」吗？`,
      '删除章节',
      {
        type: 'warning',
        confirmButtonText: '删除',
        cancelButtonText: '取消',
        confirmButtonClass: 'el-button--danger',
      },
    )
    await studio.removeChapter(chapter.id)
    ElMessage.success('章节已删除')
  } catch {
    // Cancelled
  }
}
</script>

<template>
  <div class="h-full flex flex-col overflow-hidden">
    <!-- Sub-toolbar -->
    <div
      class="px-3.5 py-2.5 flex items-center justify-between border-0 border-b border-solid border-[var(--na-border)]/60 shrink-0"
    >
      <span class="text-xs muted-text">共 {{ studio.sortedChapters.length }} 章</span>
      <el-button
        type="primary"
        link
        size="small"
        :icon="DocumentAdd"
        @click="showQuickInput = !showQuickInput"
      >
        新建章节
      </el-button>
    </div>

    <!-- Quick New Chapter Bar -->
    <div
      v-if="showQuickInput"
      class="p-2.5 bg-[var(--na-bg-subtle)] border-b border-solid border-[var(--na-border)] flex flex-col gap-2 shrink-0"
    >
      <el-input
        v-model="newTitle"
        size="small"
        placeholder="输入章标题（留空默认 第 N 章）"
        clearable
        @keydown.enter="handleCreateKeydown"
      />
      <div class="flex justify-end gap-1.5">
        <el-button size="small" @click="showQuickInput = false">取消</el-button>
        <el-button type="primary" size="small" :loading="creating" @click="handleCreateChapter">
          创建
        </el-button>
      </div>
    </div>

    <!-- Chapter List -->
    <div
      class="flex-1 min-h-0 overflow-y-auto na-scroller p-2.5 flex flex-col gap-1.5"
      style="overscroll-behavior: contain"
    >
      <div
        v-if="studio.sortedChapters.length === 0"
        class="py-12 px-4 text-center text-xs muted-text flex flex-col items-center gap-3"
      >
        <span>暂无章节目录</span>
        <el-button type="primary" size="small" :loading="creating" @click="handleCreateChapter">
          新建第 1 章
        </el-button>
      </div>

      <div
        v-for="ch in studio.sortedChapters"
        :key="ch.id"
        role="button"
        tabindex="0"
        class="group px-3 py-2.5 rounded-xl cursor-pointer flex items-center justify-between gap-2 transition-colors border border-solid focus-visible:outline-2 focus-visible:outline-[var(--na-brand)]"
        :class="
          studio.activeChapterId === ch.id
            ? 'bg-[var(--na-brand-soft)] border-[var(--na-brand)] text-[var(--na-brand)]'
            : 'bg-transparent border-transparent hover:bg-[var(--na-bg-subtle)] text-[var(--na-text-primary)]'
        "
        @click="studio.selectChapter(ch.id)"
        @keydown.enter.self="studio.selectChapter(ch.id)"
        @keydown.space.prevent.self="studio.selectChapter(ch.id)"
      >
        <div class="min-w-0 flex-1">
          <div class="text-xs font-medium truncate">
            <span class="opacity-70 mr-1">#{{ ch.seq }}</span>
            <span>{{ ch.title }}</span>
          </div>
          <div class="text-[11px] opacity-65 mt-0.5">
            {{ studio.activeChapterId === ch.id ? studio.liveWordCount : ch.word_count }} 字
          </div>
        </div>

        <button
          type="button"
          class="opacity-0 group-hover:opacity-100 focus-visible:opacity-100 bg-transparent border-0 p-1 rounded cursor-pointer text-[var(--na-text-muted)] hover:text-red-500 transition-opacity"
          title="删除章节"
          aria-label="删除章节"
          @click.stop="handleDeleteChapter(ch)"
        >
          <el-icon :size="14"><Delete /></el-icon>
        </button>
      </div>
    </div>
  </div>
</template>
