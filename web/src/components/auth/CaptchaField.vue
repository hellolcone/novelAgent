<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Key, Refresh } from '@element-plus/icons-vue'
import { authApi } from '@/api/auth'

const props = withDefaults(
  defineProps<{
    modelValue: string
    captchaId: string
    autoLoad?: boolean
  }>(),
  {
    autoLoad: true,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: string]
  'update:captchaId': [value: string]
}>()

const imageBase64 = ref('')
const loading = ref(false)

async function refresh(): Promise<void> {
  if (loading.value) return
  loading.value = true
  try {
    const resp = await authApi.captcha()
    imageBase64.value = resp.image_base64
    emit('update:captchaId', resp.captcha_id)
    emit('update:modelValue', '')
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  if (props.autoLoad) {
    void refresh()
  }
})

defineExpose({ refresh })
</script>

<template>
  <div class="w-full flex items-center gap-3">
    <el-input
      :model-value="modelValue"
      class="flex-1"
      inputmode="numeric"
      maxlength="8"
      autocomplete="off"
      placeholder="请输入右侧算术结果"
      :prefix-icon="Key"
      clearable
      @update:model-value="(val: string) => emit('update:modelValue', val)"
    />
    <button
      type="button"
      class="shrink-0 h-10 w-[144px] rounded-lg border border-solid border-[var(--na-border)] bg-[var(--na-bg-subtle)] overflow-hidden p-0 flex items-center justify-center cursor-pointer transition-opacity hover:opacity-85 disabled:opacity-60"
      :disabled="loading"
      title="点击刷新图形验证码"
      aria-label="刷新图形验证码"
      @click="refresh"
    >
      <img
        v-if="imageBase64"
        :src="imageBase64"
        alt="图形验证码"
        class="w-full h-full object-contain select-none"
      />
      <span v-else class="text-xs muted-text flex items-center gap-1">
        <el-icon :class="{ 'is-loading': loading }"><Refresh /></el-icon>
        {{ loading ? '加载中' : '点击获取' }}
      </span>
    </button>
  </div>
</template>
