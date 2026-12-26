<script setup lang="ts">
import { computed } from 'vue'
import SettingItem from '@/components/settings/SettingItem.vue'
import { useSettingsStore } from '@/stores/settings'
import { useThemeStore } from '@/stores/theme'
import type { ThemeMode } from '@/stores/theme'

const store = useSettingsStore()
const theme = useThemeStore()

const themeCards = computed<Array<{ value: ThemeMode; label: string; desc: string }>>(() => [
  { value: 'light', label: '暖金书卷', desc: '默认，纸质暖色界面' },
  { value: 'sepia', label: '羊皮纸护眼', desc: '更柔和，适合长时间码字' },
  { value: 'dark', label: '深棕暗夜', desc: '夜间低眩光' },
  { value: 'system', label: '跟随系统', desc: theme.systemStatusLabel },
])

const scaleMarks = { 0.85: '紧凑', 1: '标准', 1.15: '宽松', 1.3: '超大' }
</script>

<template>
  <div>
    <SettingItem label="界面主题" desc="立即生效并记住选择">
      <div class="grid grid-cols-2 xl:grid-cols-4 gap-3">
        <button
          v-for="c in themeCards"
          :key="c.value"
          type="button"
          class="text-left p-3 rounded-xl border border-solid cursor-pointer transition-colors"
          :class="
            theme.mode === c.value
              ? 'border-[var(--na-brand)] bg-[var(--na-brand-soft)]'
              : 'border-[var(--na-border)] bg-[var(--na-bg-subtle)] hover:border-[var(--na-brand)]'
          "
          @click="theme.setMode(c.value)"
        >
          <div class="text-sm" :class="theme.mode === c.value ? 'font-semibold' : ''">
            {{ c.label }}
          </div>
          <div class="text-xs muted-text mt-1">{{ c.desc }}</div>
        </button>
      </div>
    </SettingItem>

    <SettingItem label="界面缩放" desc="在自适应字号基础上整体放大或缩小，适合不同屏幕尺寸">
      <div class="flex items-center gap-4 pb-6">
        <el-slider
          v-model="store.settings.ui.scale"
          :min="0.85"
          :max="1.3"
          :step="0.05"
          :marks="scaleMarks"
          class="flex-1"
        />
        <span class="w-14 text-right font-mono text-sm"
          >{{ Math.round(store.settings.ui.scale * 100) }}%</span
        >
      </div>
    </SettingItem>
  </div>
</template>
