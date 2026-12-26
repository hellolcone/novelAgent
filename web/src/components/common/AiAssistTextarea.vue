<script setup lang="ts">
import { computed } from 'vue'
import { MagicStick, RefreshLeft } from '@element-plus/icons-vue'

const props = withDefaults(
  defineProps<{
    modelValue: string
    label: string
    inputId?: string
    placeholder?: string
    rows?: number
    autosize?: { minRows: number; maxRows: number }
    variant?: 'dialog' | 'compact'
    assisting?: boolean
    disableAssist?: boolean
    canUndo?: boolean
    disableUndo?: boolean
    polishLabel?: string
    draftLabel?: string
  }>(),
  {
    inputId: undefined,
    placeholder: '',
    rows: 4,
    autosize: undefined,
    variant: 'dialog',
    assisting: false,
    disableAssist: false,
    canUndo: false,
    disableUndo: false,
    polishLabel: undefined,
    draftLabel: undefined,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'assist'): void
  (e: 'undo'): void
}>()

const hasContent = computed(() => Boolean(props.modelValue.trim()))

const assistButtonText = computed(() => {
  if (hasContent.value) {
    return props.polishLabel ?? (props.variant === 'compact' ? 'AI 扩写' : 'AI 润色扩写')
  }
  return props.draftLabel ?? (props.variant === 'compact' ? 'AI 构思' : 'AI 帮我构思')
})
</script>

<template>
  <el-form-item v-if="variant === 'dialog'" class="na-assist-form-item">
    <template #label>
      <div class="w-full flex items-center justify-between gap-2">
        <span>{{ label }}</span>
        <div class="flex items-center gap-1.5">
          <el-button
            v-if="canUndo"
            size="small"
            text
            :icon="RefreshLeft"
            :disabled="disableUndo"
            @click="emit('undo')"
          >
            撤回
          </el-button>
          <el-button
            size="small"
            type="primary"
            plain
            round
            :icon="MagicStick"
            :loading="assisting"
            :disabled="disableAssist"
            @click="emit('assist')"
          >
            {{ assistButtonText }}
          </el-button>
        </div>
      </div>
    </template>
    <el-input
      :id="inputId"
      :model-value="modelValue"
      type="textarea"
      :rows="autosize ? undefined : rows"
      :autosize="autosize"
      :disabled="assisting"
      :placeholder="placeholder"
      @update:model-value="emit('update:modelValue', $event)"
    />
  </el-form-item>

  <div v-else class="flex flex-col gap-1">
    <div class="flex items-center justify-between gap-1">
      <label :for="inputId" class="text-xs font-medium muted-text">{{ label }}</label>
      <div class="flex items-center gap-1">
        <el-button
          v-if="canUndo"
          size="small"
          link
          :icon="RefreshLeft"
          :disabled="disableUndo"
          @click="emit('undo')"
        >
          撤回
        </el-button>
        <el-button
          size="small"
          type="primary"
          link
          :icon="MagicStick"
          :loading="assisting"
          :disabled="disableAssist"
          @click="emit('assist')"
        >
          {{ assistButtonText }}
        </el-button>
      </div>
    </div>
    <el-input
      :id="inputId"
      :model-value="modelValue"
      type="textarea"
      :rows="rows"
      :disabled="assisting"
      :placeholder="placeholder"
      @update:model-value="emit('update:modelValue', $event)"
    />
  </div>
</template>

<style scoped>
.na-assist-form-item :deep(.el-form-item__label) {
  width: 100%;
  padding-right: 0;
}
</style>
