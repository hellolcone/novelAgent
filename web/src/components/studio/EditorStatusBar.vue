<script setup lang="ts">
import { computed } from 'vue'
import { ElMessage } from 'element-plus'
import { Check, Loading, RefreshLeft, Warning } from '@element-plus/icons-vue'
import { useStudioStore } from '@/stores/studio'
import { useSettingsStore } from '@/stores/settings'

defineProps<{
  selectedLength: number
}>()

const emit = defineEmits<{
  save: []
}>()

const studio = useStudioStore()
const settingsStore = useSettingsStore()

const saveTimeText = computed(() => {
  if (!studio.lastSavedAt) return ''
  return new Date(studio.lastSavedAt).toLocaleTimeString('zh-CN', {
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
  })
})

function handleUndoAdopt(): void {
  if (studio.undoLastAdoption()) {
    ElMessage.info('已撤回最近一次 AI 采纳内容')
  }
}
</script>

<template>
  <div
    class="min-h-10 px-4 py-2 flex flex-wrap items-center justify-between gap-x-4 gap-y-1.5 border-0 border-t border-solid border-[var(--na-border)]/70 bg-[var(--na-bg-elevated)] text-xs shrink-0 select-none"
  >
    <div class="flex items-center gap-3 muted-text shrink-0">
      <span>
        本章字数：<strong class="text-[var(--na-text-primary)]">{{ studio.liveWordCount }}</strong>
      </span>
      <span v-if="selectedLength > 0" class="text-[var(--na-brand)]">
        已框选 {{ selectedLength }} 字（右侧可定向替换选区）
      </span>
    </div>

    <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <el-button
        v-if="studio.canUndoAdoption"
        size="small"
        type="warning"
        link
        :icon="RefreshLeft"
        @click="handleUndoAdopt"
      >
        撤回本次 AI 采纳
      </el-button>

      <!-- Save State Indicator -->
      <span v-if="studio.saveState === 'saving'" class="flex items-center gap-1 muted-text">
        <el-icon class="is-loading"><Loading /></el-icon> 保存中...
      </span>
      <span v-else-if="studio.saveState === 'dirty'" class="muted-text"> ● 有未保存改动 </span>
      <span
        v-else-if="studio.saveState === 'error'"
        class="flex items-center gap-1 text-red-500 cursor-pointer"
        @click="emit('save')"
      >
        <el-icon><Warning /></el-icon> 保存失败，点击重试
      </span>
      <span v-else class="flex items-center gap-1 muted-text">
        <el-icon class="text-emerald-500"><Check /></el-icon>
        已保存 {{ saveTimeText }}
      </span>

      <el-tooltip
        content="手动保存时调用对话模型提炼本章剧情摘要并同步记忆（会消耗少量对话 Token）"
        placement="top"
      >
        <el-checkbox
          v-model="settingsStore.settings.writing.saveSummaryOnSave"
          size="small"
          class="!mr-0"
        >
          <span class="text-xs">同步摘要</span>
        </el-checkbox>
      </el-tooltip>

      <el-tooltip
        content="手动保存时将整章正文按段落切块并同步至记忆库（已配向量模型时自动批量向量化）"
        placement="top"
      >
        <el-checkbox
          v-model="settingsStore.settings.writing.saveChunksOnSave"
          size="small"
          class="!mr-0"
        >
          <span class="text-xs">正文切块</span>
        </el-checkbox>
      </el-tooltip>

      <el-button
        size="small"
        type="primary"
        plain
        round
        :loading="studio.saveState === 'saving'"
        @click="emit('save')"
      >
        保存 (⌘/Ctrl+S)
      </el-button>
    </div>
  </div>
</template>
