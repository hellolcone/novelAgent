<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { usePipelineStore } from '@/stores/pipeline'

const props = defineProps<{
  modelValue: boolean
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'created', nodeKey: string): void
}>()

const pipelineStore = usePipelineStore()
const saving = ref(false)

const form = reactive({
  key: '',
  name: '',
  shortDesc: '',
  model: '',
  systemPrompt: '',
})

watch(
  () => props.modelValue,
  (visible) => {
    if (!visible) return
    form.key = ''
    form.name = ''
    form.shortDesc = ''
    form.model = ''
    form.systemPrompt = ''
  },
)

async function handleCreate(): Promise<void> {
  if (saving.value) return
  const key = form.key.trim()
  const name = form.name.trim()
  const prompt = form.systemPrompt.trim()

  if (!key || !/^[a-zA-Z0-9_-]+$/.test(key)) {
    ElMessage.warning('节点标识 Key 仅支持字母、数字、下划线或连字符')
    return
  }
  if (pipelineStore.isBuiltinNodeKey(key)) {
    ElMessage.warning(`节点标识「${key}」为内置保留名称，请换一个自定义 Key`)
    return
  }
  if (!name) {
    ElMessage.warning('请输入节点显示名称')
    return
  }
  if (!prompt) {
    ElMessage.warning('请填写该节点的 System Prompt')
    return
  }

  saving.value = true
  try {
    const created = await pipelineStore.upsertNode({
      key,
      name,
      en_name: key,
      short_desc: form.shortDesc.trim() || '自定义创作流水线节点',
      model: form.model.trim() || undefined,
      system_prompt: prompt,
    })
    emit('update:modelValue', false)
    emit('created', created.key)
    ElMessage.success(`已新增管道节点「${created.name}」`)
  } catch {
    // Error toast handled by HTTP interceptor
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-dialog
    :model-value="modelValue"
    title="新增自定义流水线节点"
    width="min(520px, 92vw)"
    destroy-on-close
    @update:model-value="emit('update:modelValue', $event)"
  >
    <el-form label-position="top">
      <div class="grid grid-cols-2 gap-3">
        <el-form-item label="节点标识 Key（英文）" required>
          <el-input v-model="form.key" placeholder="如：fight_director" maxlength="64" />
        </el-form-item>
        <el-form-item label="节点名称" required>
          <el-input v-model="form.name" placeholder="如：动作分镜" maxlength="100" />
        </el-form-item>
      </div>
      <div class="grid grid-cols-2 gap-3">
        <el-form-item label="节点职责简介">
          <el-input
            v-model="form.shortDesc"
            placeholder="简述该节点负责什么环节"
            maxlength="255"
          />
        </el-form-item>
        <el-form-item label="指定模型（可选）">
          <el-input v-model="form.model" placeholder="留空跟随系统默认模型" maxlength="100" />
        </el-form-item>
      </div>
      <el-form-item label="系统提示词 (System Prompt)" required>
        <el-input
          v-model="form.systemPrompt"
          type="textarea"
          :rows="5"
          placeholder="定义该自定义节点在流水线中的提示词..."
        />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="emit('update:modelValue', false)">取消</el-button>
      <el-button type="primary" :loading="saving" @click="handleCreate">创建节点</el-button>
    </template>
  </el-dialog>
</template>
