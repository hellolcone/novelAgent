<script setup lang="ts">
import { computed } from 'vue'
import { Moon, Reading, Sunny } from '@element-plus/icons-vue'
import { useThemeStore } from '@/stores/theme'
import type { ThemeMode } from '@/stores/theme'

withDefaults(
  defineProps<{
    mode?: 'icon' | 'row'
    collapsed?: boolean
    placement?: 'bottom-end' | 'right-end' | 'top-start'
  }>(),
  {
    mode: 'icon',
    collapsed: false,
    placement: 'bottom-end',
  },
)

const themeStore = useThemeStore()

const currentIcon = computed(() =>
  themeStore.resolvedIsDark ? Moon : themeStore.mode === 'sepia' ? Reading : Sunny,
)

const currentLabel = computed(() => {
  switch (themeStore.mode) {
    case 'sepia':
      return '羊皮纸护眼'
    case 'dark':
      return '深棕暗夜'
    case 'system':
      return '跟随系统'
    default:
      return '暖金书卷'
  }
})

const themeOptions = computed<Array<{ value: ThemeMode; label: string; desc: string }>>(() => [
  { value: 'light', label: '暖金书卷（默认）', desc: '暖金色纸质创作界面' },
  { value: 'sepia', label: '羊皮纸护眼', desc: '更柔和的护眼阅读质感' },
  { value: 'dark', label: '深棕暗夜', desc: '夜间低眩光沉浸写作' },
  { value: 'system', label: themeStore.systemStatusLabel, desc: '自动匹配操作系统外观' },
])
</script>

<template>
  <el-popover :placement="placement" :width="248" trigger="click">
    <template #reference>
      <button
        v-if="mode === 'icon'"
        type="button"
        class="w-10 h-10 2xl:w-11 2xl:h-11 rounded-full flex items-center justify-center bg-transparent border border-solid border-[var(--na-border)] cursor-pointer text-[var(--na-text-secondary)] hover:text-[var(--na-brand)] hover:border-[var(--na-brand)] transition-colors"
        title="切换外观主题"
      >
        <el-icon :size="16"><component :is="currentIcon" /></el-icon>
      </button>

      <button
        v-else
        type="button"
        class="w-full px-3 py-2 rounded-xl border border-solid border-transparent bg-transparent hover:bg-[var(--na-bg-subtle)] cursor-pointer flex items-center gap-2.5 text-sm text-[var(--na-text-secondary)] hover:text-[var(--na-text-primary)] transition-colors"
        :class="collapsed ? 'justify-center px-0' : ''"
        :title="collapsed ? `外观主题：${currentLabel}` : undefined"
      >
        <el-icon :size="17" class="shrink-0"><component :is="currentIcon" /></el-icon>
        <span v-if="!collapsed" class="truncate">外观 · {{ currentLabel }}</span>
      </button>
    </template>

    <div class="flex flex-col gap-1.5">
      <div class="text-xs font-semibold muted-text px-1 pb-1">阅读与界面主题</div>
      <button
        v-for="opt in themeOptions"
        :key="opt.value"
        type="button"
        class="w-full text-left px-2.5 py-2 rounded-lg border border-solid transition-colors cursor-pointer flex flex-col gap-0.5"
        :class="
          themeStore.mode === opt.value
            ? 'border-[var(--na-brand)] bg-[var(--na-brand-soft)] text-[var(--na-brand)]'
            : 'border-transparent bg-transparent text-[var(--na-text-primary)] hover:bg-[var(--na-bg-subtle)]'
        "
        @click="themeStore.setMode(opt.value)"
      >
        <span class="text-xs font-medium">{{ opt.label }}</span>
        <span class="text-[11px] opacity-75">{{ opt.desc }}</span>
      </button>
    </div>
  </el-popover>
</template>
