<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { ArrowDown, ArrowUp } from '@element-plus/icons-vue'
import { usePipelineStore } from '@/stores/pipeline'
import type { AgentRunMode } from '@/types/agent'
import type { PipelinePreset } from '@/types/pipeline'

const MAX_NODES_PER_PRESET = 5

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    preset?: PipelinePreset | null
  }>(),
  {
    preset: null,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'saved', presetId: number): void
}>()

const pipelineStore = usePipelineStore()
const saving = ref(false)

const form = reactive<{
  name: string
  description: string
  mode: AgentRunMode
  nodeKeys: string[]
}>({
  name: '',
  description: '',
  mode: 'pipeline',
  nodeKeys: ['planner', 'writer'],
})

watch(
  () => props.modelValue,
  (visible) => {
    if (!visible) return
    if (props.preset) {
      form.name = props.preset.name
      form.description = props.preset.description
      form.mode = props.preset.mode
      form.nodeKeys = [...props.preset.node_keys]
    } else {
      form.name = ''
      form.description = ''
      form.mode = 'pipeline'
      form.nodeKeys = ['planner', 'writer']
    }
  },
)

function moveNode(index: number, delta: -1 | 1): void {
  const target = index + delta
  if (target < 0 || target >= form.nodeKeys.length) return
  const next = [...form.nodeKeys]
  const current = next[index]
  const swap = next[target]
  if (!current || !swap) return
  next[index] = swap
  next[target] = current
  form.nodeKeys = next
}

async function handleSave(): Promise<void> {
  if (saving.value) return
  if (!form.name.trim()) {
    ElMessage.warning('请输入管道方案名称')
    return
  }
  if (form.nodeKeys.length === 0) {
    ElMessage.warning('请至少选择一个管道节点')
    return
  }
  if (form.nodeKeys.length > MAX_NODES_PER_PRESET) {
    ElMessage.warning(`单条管道最多串联 ${MAX_NODES_PER_PRESET} 个执行节点`)
    return
  }

  saving.value = true
  try {
    const payload = {
      name: form.name.trim(),
      description: form.description.trim(),
      mode: form.mode,
      node_keys: [...form.nodeKeys],
    }
    const saved = props.preset
      ? await pipelineStore.updatePreset(props.preset.id, payload)
      : await pipelineStore.createPreset(payload)
    emit('update:modelValue', false)
    emit('saved', saved.id)
    ElMessage.success(`管道方案「${saved.name}」已保存`)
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
    :title="preset ? '编辑写作管道方案' : '新建自定义写作管道'"
    width="min(560px, 92vw)"
    destroy-on-close
    @update:model-value="emit('update:modelValue', $event)"
  >
    <el-form label-position="top">
      <el-form-item label="管道方案名称" required>
        <el-input v-model="form.name" placeholder="例如：悬疑推理精修流" maxlength="64" />
      </el-form-item>

      <el-form-item label="适用场景说明">
        <el-input
          v-model="form.description"
          placeholder="例如：先做线索审校再润色氛围"
          maxlength="255"
        />
      </el-form-item>

      <el-form-item label="编排模式">
        <el-radio-group v-model="form.mode">
          <el-radio-button value="pipeline">顺序流水线 Pipeline</el-radio-button>
          <el-radio-button value="supervisor">动态路由 Supervisor</el-radio-button>
        </el-radio-group>
      </el-form-item>

      <el-form-item label="选择参与节点（最多 5 个，下方可调整执行顺序）" required>
        <el-select
          v-model="form.nodeKeys"
          multiple
          :multiple-limit="MAX_NODES_PER_PRESET"
          placeholder="勾选要串联的执行节点"
          class="w-full"
        >
          <el-option
            v-for="n in pipelineStore.nodes"
            :key="n.key"
            :label="`${n.name} (${n.key})`"
            :value="n.key"
          />
        </el-select>

        <div v-if="form.nodeKeys.length > 0" class="w-full mt-3 flex flex-col gap-1.5">
          <div
            v-for="(nk, idx) in form.nodeKeys"
            :key="`${nk}-${idx}`"
            class="px-3 py-1.5 rounded-lg bg-[var(--na-bg-subtle)] border border-solid border-[var(--na-border)] flex items-center justify-between text-xs"
          >
            <span>
              <strong class="mr-1.5 text-[var(--na-brand)]">Step {{ idx + 1 }}</strong>
              {{ pipelineStore.getNodeName(nk) }} ({{ nk }})
            </span>
            <div class="flex items-center gap-0.5">
              <el-button
                text
                size="small"
                :icon="ArrowUp"
                :disabled="idx === 0"
                aria-label="上移节点"
                @click="moveNode(idx, -1)"
              />
              <el-button
                text
                size="small"
                :icon="ArrowDown"
                :disabled="idx === form.nodeKeys.length - 1"
                aria-label="下移节点"
                @click="moveNode(idx, 1)"
              />
            </div>
          </div>
        </div>
      </el-form-item>
    </el-form>

    <template #footer>
      <el-button :disabled="saving" @click="emit('update:modelValue', false)">取消</el-button>
      <el-button type="primary" :loading="saving" @click="handleSave">保存管道方案</el-button>
    </template>
  </el-dialog>
</template>
