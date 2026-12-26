<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { LLM_PRESETS, useSettingsStore } from '@/stores/settings'
import { settingsApi, type LlmConfigResp } from '@/api/settings'
import SettingItem from '@/components/settings/SettingItem.vue'

const settingsStore = useSettingsStore()

const loading = ref(false)
const saving = ref(false)
const testing = ref(false)
const hasApiKey = ref(false)
const apiKeyMasked = ref('')
const testResult = ref<{ ok: boolean; message: string } | null>(null)

const form = ref({
  preset: 'custom',
  baseUrl: '',
  apiKey: '',
  chatModel: '',
  embeddingModel: '',
  embeddingDimension: 1536,
  temperature: 0.8,
  topP: 0.95,
  maxTokens: 4096,
})

function syncFromServer(cfg: LlmConfigResp): void {
  const f = form.value
  f.preset = cfg.preset || 'custom'
  f.baseUrl = cfg.base_url || ''
  f.apiKey = ''
  f.chatModel = cfg.chat_model || ''
  f.embeddingModel = cfg.embedding_model || ''
  f.embeddingDimension = cfg.embedding_dimension || 1536
  f.temperature = cfg.temperature ?? 0.8
  f.topP = cfg.top_p ?? 0.95
  f.maxTokens = cfg.max_tokens || 4096
  hasApiKey.value = Boolean(cfg.has_api_key)
  apiKeyMasked.value = cfg.api_key_masked || ''

  // 同步非敏感展示字段到前端 store（供首页展示当前模型名等），绝不在本地保存明文 Key
  settingsStore.settings.llm.preset = f.preset
  settingsStore.settings.llm.baseUrl = f.baseUrl
  settingsStore.settings.llm.chatModel = f.chatModel
  settingsStore.settings.llm.embeddingModel = f.embeddingModel
  settingsStore.settings.llm.embeddingDimension = f.embeddingDimension
  settingsStore.settings.llm.temperature = f.temperature
  settingsStore.settings.llm.topP = f.topP
  settingsStore.settings.llm.maxTokens = f.maxTokens
}

async function fetchConfig(): Promise<void> {
  loading.value = true
  try {
    const cfg = await settingsApi.getLlmConfig()
    syncFromServer(cfg)
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    loading.value = false
  }
}

function handlePresetChange(key: string): void {
  const f = form.value
  f.preset = key
  const preset = LLM_PRESETS.find((p) => p.key === key)
  if (!preset || key === 'custom') return
  f.baseUrl = preset.baseUrl
  if (preset.chatModel) f.chatModel = preset.chatModel
  f.embeddingModel = preset.embeddingModel
  f.embeddingDimension = preset.embeddingDimension
}

async function handleSave(): Promise<void> {
  if (saving.value) return
  const f = form.value
  if (!f.baseUrl.trim()) {
    ElMessage.warning('请填写接口地址 (Base URL)')
    return
  }
  if (!f.chatModel.trim()) {
    ElMessage.warning('请填写对话模型名称')
    return
  }
  if (!hasApiKey.value && !f.apiKey.trim()) {
    ElMessage.warning('请填写 API Key')
    return
  }

  saving.value = true
  testResult.value = null
  try {
    const saved = await settingsApi.upsertLlmConfig({
      preset: f.preset,
      base_url: f.baseUrl.trim(),
      api_key: f.apiKey.trim(),
      chat_model: f.chatModel.trim(),
      embedding_model: f.embeddingModel.trim(),
      embedding_dimension: f.embeddingDimension,
      temperature: f.temperature,
      top_p: f.topP,
      max_tokens: f.maxTokens,
    })
    syncFromServer(saved)
    ElMessage.success('模型配置已加密保存到云端数据库')
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    saving.value = false
  }
}

async function handleClearKey(): Promise<void> {
  if (!hasApiKey.value || saving.value) return
  try {
    await ElMessageBox.confirm(
      '确定清除已保存到云端的 API Key 吗？清除后在重新配置前将无法发起 AI 写作。',
      '清除 API Key',
      {
        type: 'warning',
        confirmButtonText: '确认清除',
        cancelButtonText: '取消',
        confirmButtonClass: 'el-button--danger',
      },
    )
  } catch {
    return
  }

  const f = form.value
  saving.value = true
  testResult.value = null
  try {
    const saved = await settingsApi.upsertLlmConfig({
      preset: f.preset,
      base_url: f.baseUrl.trim(),
      clear_api_key: true,
      chat_model: f.chatModel.trim(),
      embedding_model: f.embeddingModel.trim(),
      embedding_dimension: f.embeddingDimension,
      temperature: f.temperature,
      top_p: f.topP,
      max_tokens: f.maxTokens,
    })
    syncFromServer(saved)
    ElMessage.success('已清除已保存的 API Key')
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    saving.value = false
  }
}

async function handleTest(): Promise<void> {
  if (testing.value) return
  const f = form.value
  testing.value = true
  testResult.value = null
  try {
    const res = await settingsApi.testLlmConfig({
      base_url: f.baseUrl.trim(),
      api_key: f.apiKey.trim(),
      chat_model: f.chatModel.trim(),
    })
    testResult.value = { ok: res.ok, message: res.message }
    if (res.ok) {
      ElMessage.success(res.message)
    } else {
      ElMessage.error(res.message)
    }
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    testing.value = false
  }
}

onMounted(() => {
  void fetchConfig()
})
</script>

<template>
  <div v-loading="loading">
    <el-alert
      type="info"
      show-icon
      :closable="false"
      class="mb-2"
      title="配置将加密保存到后端数据库（config_llm）；未配置 API Key 时无法发起 AI 写作。"
    />

    <SettingItem label="服务商预设" desc="选择后自动填入地址与推荐模型，也可手动修改">
      <el-select :model-value="form.preset" class="w-full" @update:model-value="handlePresetChange">
        <el-option v-for="p in LLM_PRESETS" :key="p.key" :label="p.label" :value="p.key" />
      </el-select>
    </SettingItem>

    <SettingItem
      label="接口地址 (Base URL)"
      desc="OpenAI 兼容协议，包含版本路径（如 /v1 或 /api/v3）"
    >
      <el-input v-model="form.baseUrl" placeholder="https://api.example.com/v1" clearable />
    </SettingItem>

    <SettingItem
      label="API Key"
      :desc="
        hasApiKey
          ? `当前已保存密钥：${apiKeyMasked}（留空保存将保留原密钥）`
          : '必填，后端使用 AES-256-GCM 加密存储'
      "
    >
      <div class="flex items-center gap-2">
        <el-input
          v-model="form.apiKey"
          type="password"
          show-password
          autocomplete="off"
          :placeholder="
            hasApiKey
              ? `已保存 ${apiKeyMasked}，如需更换请输入新密钥`
              : '请输入 API Key（如 sk-... / ark-...）'
          "
        />
        <el-button
          v-if="hasApiKey"
          type="danger"
          plain
          size="default"
          :loading="saving"
          @click="handleClearKey"
        >
          清除
        </el-button>
      </div>
    </SettingItem>

    <SettingItem label="对话模型" desc="用于策划、执笔、审校、润色等角色（必填）">
      <el-input
        v-model="form.chatModel"
        placeholder="如 gpt-4o / deepseek-chat / 火山方舟推理接入点"
        clearable
      />
    </SettingItem>

    <SettingItem
      label="向量模型（可选）"
      desc="用于长期记忆语义检索（pgvector），留空则自动降级为关键词检索"
    >
      <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
        <el-input
          v-model="form.embeddingModel"
          class="sm:col-span-2"
          placeholder="可选，如 text-embedding-3-small"
          clearable
        />
        <el-input-number
          v-model="form.embeddingDimension"
          :min="64"
          :max="8192"
          :step="128"
          controls-position="right"
          class="!w-full"
        />
      </div>
    </SettingItem>

    <SettingItem label="温度 / 创造力" desc="越高越有想象力，越低越稳定">
      <div class="flex items-center gap-4">
        <el-slider v-model="form.temperature" :min="0" :max="2" :step="0.05" class="flex-1" />
        <span class="w-12 text-right font-mono text-sm">{{ form.temperature.toFixed(2) }}</span>
      </div>
    </SettingItem>

    <SettingItem label="Top P" desc="核采样阈值，通常与温度二选一调整">
      <div class="flex items-center gap-4">
        <el-slider v-model="form.topP" :min="0.1" :max="1" :step="0.05" class="flex-1" />
        <span class="w-12 text-right font-mono text-sm">{{ form.topP.toFixed(2) }}</span>
      </div>
    </SettingItem>

    <SettingItem label="单次最大输出 (tokens)" desc="控制单个角色一次生成的最大长度">
      <el-input-number
        v-model="form.maxTokens"
        :min="256"
        :max="131072"
        :step="256"
        controls-position="right"
      />
    </SettingItem>

    <div
      class="mt-6 pt-4 border-0 border-t border-solid border-[var(--na-border)]/60 flex flex-wrap items-center gap-3"
    >
      <el-button type="primary" :loading="saving" @click="handleSave"> 保存配置 </el-button>
      <el-button :loading="testing" @click="handleTest"> 测试连接 </el-button>
      <span
        v-if="testResult"
        class="text-sm"
        :class="testResult.ok ? 'text-[var(--el-color-success)]' : 'text-[var(--el-color-danger)]'"
      >
        {{ testResult.message }}
      </span>
    </div>
  </div>
</template>
