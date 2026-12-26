<script setup lang="ts">
import SettingItem from '@/components/settings/SettingItem.vue'
import { useSettingsStore } from '@/stores/settings'
import { useThemeStore } from '@/stores/theme'

const store = useSettingsStore()
const theme = useThemeStore()
</script>

<template>
  <div>
    <SettingItem label="正文字号" desc="编辑器正文字体大小">
      <div class="flex items-center gap-4">
        <el-slider v-model="theme.editorFontSize" :min="14" :max="22" :step="1" class="flex-1" />
        <span class="w-14 text-right font-mono text-sm">{{ theme.editorFontSize }}px</span>
      </div>
    </SettingItem>

    <SettingItem label="段落行距">
      <div class="flex items-center gap-4">
        <el-slider
          v-model="theme.editorLineHeight"
          :min="1.5"
          :max="2.3"
          :step="0.1"
          class="flex-1"
        />
        <span class="w-14 text-right font-mono text-sm">{{ theme.editorLineHeight }}</span>
      </div>
    </SettingItem>

    <SettingItem label="版心宽度" desc="大屏建议 900 以上，阅读更舒展">
      <div class="flex items-center gap-4">
        <el-slider
          v-model="theme.editorMaxWidth"
          :min="640"
          :max="1400"
          :step="20"
          class="flex-1"
        />
        <span class="w-16 text-right font-mono text-sm">{{ theme.editorMaxWidth }}px</span>
      </div>
    </SettingItem>

    <SettingItem label="离开页面提醒" desc="有未保存内容时关闭、刷新或离开工作台前提示">
      <el-switch v-model="store.settings.writing.warnUnsaved" />
    </SettingItem>
  </div>
</template>
