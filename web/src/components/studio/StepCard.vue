<script setup lang="ts">
import { computed } from 'vue'
import { ArrowDown, ArrowRight, CopyDocument } from '@element-plus/icons-vue'
import { getRoleMeta } from '@/stores/agentRun'
import type { AgentStepItem } from '@/stores/agentRun'
import type { AdoptMode } from '@/stores/studio'

const props = defineProps<{
  step: AgentStepItem
  hasSelection?: boolean
}>()

const emit = defineEmits<{
  toggle: [stepId: string]
  copy: [text: string]
  adopt: [text: string, mode: AdoptMode]
}>()

const roleMeta = computed(() => getRoleMeta(props.step.role))
const isStreaming = computed(() => props.step.status === 'streaming')
const hasContent = computed(() => props.step.content.trim().length > 0)
</script>

<template>
  <div
    class="rounded-xl border border-solid border-[var(--na-border)] bg-[var(--na-bg-elevated)] overflow-hidden shrink-0"
  >
    <!-- Step Header -->
    <div
      class="px-3 py-2 bg-[var(--na-bg-subtle)] flex items-center justify-between gap-2 cursor-pointer select-none"
      @click="emit('toggle', step.id)"
    >
      <div class="flex items-center gap-2 min-w-0">
        <el-icon class="muted-text">
          <component :is="step.collapsed ? ArrowRight : ArrowDown" />
        </el-icon>
        <el-tag :type="roleMeta.badgeType" size="small" effect="light">
          Step {{ step.step }} · {{ roleMeta.label }}
        </el-tag>
      </div>

      <div class="flex items-center gap-2 text-[11px] muted-text shrink-0">
        <span v-if="isStreaming" class="text-[var(--na-brand)] font-medium"> 生成中 ● </span>
        <span v-else-if="step.status === 'error'" class="text-red-500">中断</span>
        <span v-else>{{ step.content.length }} 字</span>
      </div>
    </div>

    <!-- Step Body -->
    <div v-show="!step.collapsed" class="p-3 flex flex-col gap-2.5">
      <pre
        class="m-0 text-xs leading-relaxed whitespace-pre-wrap break-words text-[var(--na-text-primary)] font-sans min-h-5">{{ step.content || (isStreaming ? '正在思考组织语言...' : '无文本输出') }}<span
          v-if="isStreaming"
          class="inline-block w-1.5 h-3.5 ml-0.5 align-middle bg-[var(--na-brand)] animate-pulse"
        /></pre>

      <!-- Per-Step Action Bar (rendered after streaming finishes to keep streaming lightweight) -->
      <div
        v-if="!isStreaming && hasContent"
        class="pt-2 border-t border-dashed border-[var(--na-border)] flex flex-wrap items-center justify-between gap-1.5"
      >
        <el-button size="small" text :icon="CopyDocument" @click="emit('copy', step.content)">
          复制
        </el-button>

        <div class="flex items-center gap-1">
          <el-button
            size="small"
            type="primary"
            plain
            @click="emit('adopt', step.content, 'cursor')"
          >
            插入光标处
          </el-button>
          <el-button
            size="small"
            type="success"
            plain
            @click="emit('adopt', step.content, 'append')"
          >
            追加章末
          </el-button>
          <el-button
            v-if="hasSelection"
            size="small"
            type="warning"
            plain
            @click="emit('adopt', step.content, 'replace')"
          >
            替换选区
          </el-button>
        </div>
      </div>
    </div>
  </div>
</template>
