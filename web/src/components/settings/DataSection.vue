<script setup lang="ts">
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Download, RefreshLeft } from '@element-plus/icons-vue'
import SettingItem from '@/components/settings/SettingItem.vue'
import { useSettingsStore } from '@/stores/settings'

const store = useSettingsStore()

function handleExport(): void {
  const blob = new Blob([JSON.stringify(store.exportSnapshot(), null, 2)], {
    type: 'application/json',
  })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = 'novel-agent-settings.json'
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 0)
  ElMessage.success('已导出设置（不含 API Key）')
}

// 仅清理界面布局与主题偏好键，严禁通配删除 na-*
const UI_CACHE_KEYS = [
  'na-studio-left-width',
  'na-studio-right-width',
  'na-studio-left-collapsed',
  'na-studio-right-collapsed',
  'na-workspace-sidebar-collapsed',
  'na-editor-font-size',
  'na-editor-line-height',
  'na-editor-max-width',
  'na-reading-theme',
  'color-scheme',
] as const

async function handleReset(): Promise<void> {
  try {
    await ElMessageBox.confirm(
      '将把本地写作偏好、Agent 默认配置与界面缩放恢复为默认值；已加密保存在服务端的大模型配置与 API Key 保持不变。',
      '恢复默认本地设置',
      {
        type: 'warning',
        confirmButtonText: '恢复默认',
        cancelButtonText: '取消',
      },
    )
    store.resetAll()
    ElMessage.success('已恢复默认本地设置')
  } catch {
    // Cancelled
  }
}

async function handleClearCache(): Promise<void> {
  try {
    await ElMessageBox.confirm(
      '将清除本地的界面偏好（分栏宽度、编辑器排版、主题等）并刷新页面，不影响登录状态、云端管道配置及服务器上的作品。',
      '清除本地界面缓存',
      { type: 'warning', confirmButtonText: '清除并刷新', cancelButtonText: '取消' },
    )
    UI_CACHE_KEYS.forEach((k) => {
      try {
        localStorage.removeItem(k)
      } catch {
        // ignore storage errors
      }
    })
    location.reload()
  } catch {
    // Cancelled
  }
}
</script>

<template>
  <div>
    <SettingItem label="导出设置" desc="下载为 JSON 备份，不包含 API Key">
      <el-button :icon="Download" @click="handleExport">导出设置</el-button>
    </SettingItem>

    <SettingItem
      label="恢复默认设置"
      desc="重置本地写作、Agent 默认值与界面缩放（不影响云端 API Key）"
    >
      <el-button :icon="RefreshLeft" @click="handleReset">恢复默认</el-button>
    </SettingItem>

    <SettingItem
      label="清除本地界面缓存"
      desc="清除分栏宽度、排版、主题等本地偏好，登录状态与作品不受影响"
    >
      <el-button type="danger" plain :icon="Delete" @click="handleClearCache">清除并刷新</el-button>
    </SettingItem>
  </div>
</template>
