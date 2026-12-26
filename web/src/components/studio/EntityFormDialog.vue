<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Delete, Plus } from '@element-plus/icons-vue'
import { agentApi } from '@/api/agent'
import type { Entity, EntityType, ForeshadowStatus } from '@/types/agent'

export interface EntityTypeOption {
  label: string
  value: EntityType
}

const FORESHADOW_KNOWN_KEYS = new Set([
  'status',
  'planted_seq',
  'resolved_seq',
  'payoff_plan',
  'related',
])

const FORESHADOW_STATUS_OPTIONS: Array<{ label: string; value: ForeshadowStatus }> = [
  { label: '未回收 (open)', value: 'open' },
  { label: '已铺垫 (hinted)', value: 'hinted' },
  { label: '已回收 (resolved)', value: 'resolved' },
  { label: '已废弃 (abandoned)', value: 'abandoned' },
]

const VALID_FORESHADOW_STATUSES = new Set<string>(FORESHADOW_STATUS_OPTIONS.map((o) => o.value))

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    novelId: number
    entity?: Entity | null
    defaultType?: EntityType
    typeOptions: EntityTypeOption[]
  }>(),
  {
    entity: null,
    defaultType: 'foreshadow',
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'saved', entity: Entity, isEdit: boolean): void
}>()

const saving = ref(false)
const editorMode = ref<'form' | 'json'>('form')
const jsonError = ref('')
const targetNovelId = ref(props.novelId)

const formBase = reactive<{
  type: EntityType
  name: string
  rawJson: string
}>({
  type: 'foreshadow',
  name: '',
  rawJson: '{}',
})

const foreshadowForm = reactive<{
  status: ForeshadowStatus
  planted_seq: string
  resolved_seq: string
  payoff_plan: string
  related: string
}>({
  status: 'open',
  planted_seq: '',
  resolved_seq: '',
  payoff_plan: '',
  related: '',
})

const extraForeshadowFields = ref<Record<string, unknown>>({})

let nextKvId = 1
function createKvRow(key = '', value = ''): { id: number; key: string; value: string } {
  return { id: nextKvId++, key, value }
}

const kvRows = ref<Array<{ id: number; key: string; value: string }>>([createKvRow()])

const isEdit = computed(() => Boolean(props.entity))

function parseJsonObject(raw: string): Record<string, unknown> {
  if (!raw || !raw.trim()) return {}
  try {
    const parsed = JSON.parse(raw) as unknown
    if (typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed)) {
      return parsed as Record<string, unknown>
    }
    return { 内容: parsed }
  } catch {
    return { 备注: raw }
  }
}

function hydrateFormFromJson(type: EntityType, raw: string): void {
  const obj = parseJsonObject(raw)
  if (type === 'foreshadow') {
    const rawStatus = String(obj.status ?? 'open')
    foreshadowForm.status = (
      VALID_FORESHADOW_STATUSES.has(rawStatus) ? rawStatus : 'open'
    ) as ForeshadowStatus
    foreshadowForm.planted_seq = obj.planted_seq ? String(obj.planted_seq) : ''
    foreshadowForm.resolved_seq = obj.resolved_seq ? String(obj.resolved_seq) : ''
    foreshadowForm.payoff_plan = obj.payoff_plan ? String(obj.payoff_plan) : ''
    foreshadowForm.related = obj.related ? String(obj.related) : ''
    const extra: Record<string, unknown> = {}
    for (const [k, v] of Object.entries(obj)) {
      if (!FORESHADOW_KNOWN_KEYS.has(k)) {
        extra[k] = v
      }
    }
    extraForeshadowFields.value = extra
  } else {
    extraForeshadowFields.value = {}
    const entries = Object.entries(obj).map(([k, v]) =>
      createKvRow(k, typeof v === 'string' ? v : JSON.stringify(v)),
    )
    kvRows.value = entries.length > 0 ? entries : [createKvRow()]
  }
}

function buildJsonFromForm(): string {
  if (formBase.type === 'foreshadow') {
    const obj: Record<string, unknown> = {
      ...extraForeshadowFields.value,
      status: foreshadowForm.status,
    }
    if (foreshadowForm.planted_seq.trim()) obj.planted_seq = foreshadowForm.planted_seq.trim()
    else delete obj.planted_seq
    if (foreshadowForm.resolved_seq.trim()) obj.resolved_seq = foreshadowForm.resolved_seq.trim()
    else delete obj.resolved_seq
    if (foreshadowForm.payoff_plan.trim()) obj.payoff_plan = foreshadowForm.payoff_plan.trim()
    else delete obj.payoff_plan
    if (foreshadowForm.related.trim()) obj.related = foreshadowForm.related.trim()
    else delete obj.related
    return JSON.stringify(obj, null, 2)
  }

  const obj: Record<string, string> = {}
  for (const row of kvRows.value) {
    const k = row.key.trim()
    if (k) obj[k] = row.value.trim()
  }
  return JSON.stringify(obj, null, 2)
}

function switchEditorMode(nextMode: 'form' | 'json'): void {
  if (nextMode === editorMode.value) return
  if (nextMode === 'json') {
    formBase.rawJson = buildJsonFromForm()
    jsonError.value = ''
  } else {
    const trimmed = formBase.rawJson.trim() || '{}'
    try {
      const parsed = JSON.parse(trimmed) as unknown
      if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) {
        jsonError.value = '切换到表单模式前，JSON 根节点必须是对象（如 {"key": "value"}）'
        return
      }
      jsonError.value = ''
      hydrateFormFromJson(formBase.type, trimmed)
    } catch (e) {
      jsonError.value =
        e instanceof Error ? `JSON 校验失败，无法切回表单：${e.message}` : '请输入合法 JSON'
      return
    }
  }
  editorMode.value = nextMode
}

function addKvRow(): void {
  kvRows.value.push(createKvRow())
}

function removeKvRow(idx: number): void {
  kvRows.value.splice(idx, 1)
  if (kvRows.value.length === 0) {
    kvRows.value.push(createKvRow())
  }
}

watch(
  () => props.modelValue,
  (visible) => {
    if (!visible) return
    targetNovelId.value = props.novelId
    editorMode.value = 'form'
    jsonError.value = ''
    if (props.entity) {
      const validType = props.typeOptions.find((t) => t.value === props.entity?.type)?.value
      formBase.type = validType ?? 'foreshadow'
      formBase.name = props.entity.name
      formBase.rawJson = JSON.stringify(parseJsonObject(props.entity.data_json), null, 2)
      hydrateFormFromJson(formBase.type, props.entity.data_json)
    } else {
      formBase.type = props.defaultType
      formBase.name = ''
      formBase.rawJson = '{}'
      foreshadowForm.status = 'open'
      foreshadowForm.planted_seq = ''
      foreshadowForm.resolved_seq = ''
      foreshadowForm.payoff_plan = ''
      foreshadowForm.related = ''
      extraForeshadowFields.value = {}
      kvRows.value = [createKvRow('描述', '')]
    }
  },
)

watch(
  () => props.novelId,
  (nextId, prevId) => {
    if (props.modelValue && prevId !== undefined && nextId !== prevId) {
      emit('update:modelValue', false)
    }
  },
)

async function handleSaveEntity(): Promise<void> {
  if (saving.value) return
  if (!formBase.name.trim()) {
    ElMessage.warning('请输入实体或伏笔名称')
    return
  }

  let normalizedJson = ''
  if (editorMode.value === 'form') {
    normalizedJson = JSON.stringify(JSON.parse(buildJsonFromForm()))
  } else {
    try {
      normalizedJson = JSON.stringify(JSON.parse(formBase.rawJson.trim() || '{}'))
      jsonError.value = ''
    } catch (e) {
      jsonError.value = e instanceof Error ? `JSON 校验失败：${e.message}` : '请输入合法 JSON'
      return
    }
  }

  saving.value = true
  try {
    if (props.entity) {
      const updated = await agentApi.updateEntity(targetNovelId.value, props.entity.id, {
        name: formBase.name.trim(),
        data_json: normalizedJson,
      })
      ElMessage.success('记忆实体已更新')
      emit('update:modelValue', false)
      emit('saved', updated, true)
    } else {
      const created = await agentApi.createEntity(targetNovelId.value, {
        type: formBase.type,
        name: formBase.name.trim(),
        data_json: normalizedJson,
      })
      ElMessage.success('已新增记忆实体')
      emit('update:modelValue', false)
      emit('saved', created, false)
    }
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-dialog
    :model-value="modelValue"
    :title="isEdit ? '编辑记忆实体' : '新增伏笔 / 结构化记忆实体'"
    width="min(560px, 92vw)"
    destroy-on-close
    @update:model-value="emit('update:modelValue', $event)"
  >
    <el-form label-position="top">
      <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
        <el-form-item label="实体类别" required>
          <el-select v-model="formBase.type" :disabled="isEdit" class="w-full">
            <el-option
              v-for="tab in typeOptions"
              :key="tab.value"
              :label="tab.label"
              :value="tab.value"
            />
          </el-select>
        </el-form-item>

        <el-form-item label="实体 / 伏笔标题" class="sm:col-span-2" required>
          <el-input v-model="formBase.name" placeholder="例如：断裂玉佩的真正来历 / 北境剑冢" />
        </el-form-item>
      </div>

      <!-- Mode Toggle -->
      <div class="flex items-center justify-between mb-3">
        <span class="text-xs muted-text">结构化详情</span>
        <el-radio-group
          :model-value="editorMode"
          size="small"
          @update:model-value="(val) => switchEditorMode(val === 'json' ? 'json' : 'form')"
        >
          <el-radio-button value="form">表单编辑</el-radio-button>
          <el-radio-button value="json">高级 JSON</el-radio-button>
        </el-radio-group>
      </div>

      <!-- Form Mode: Foreshadowing Specialized Form -->
      <template v-if="editorMode === 'form' && formBase.type === 'foreshadow'">
        <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
          <el-form-item label="伏笔状态">
            <el-select v-model="foreshadowForm.status" class="w-full">
              <el-option
                v-for="opt in FORESHADOW_STATUS_OPTIONS"
                :key="opt.value"
                :label="opt.label"
                :value="opt.value"
              />
            </el-select>
          </el-form-item>

          <el-form-item label="埋下章节">
            <el-input v-model="foreshadowForm.planted_seq" placeholder="如：3" />
          </el-form-item>

          <el-form-item label="回收章节">
            <el-input v-model="foreshadowForm.resolved_seq" placeholder="未回收可留空" />
          </el-form-item>
        </div>

        <el-form-item label="关联人物 / 道具">
          <el-input v-model="foreshadowForm.related" placeholder="例如：沈惊蛰、半块青玉佩" />
        </el-form-item>

        <el-form-item label="埋点说明与预期反转回收计划">
          <el-input
            v-model="foreshadowForm.payoff_plan"
            type="textarea"
            :rows="4"
            placeholder="说明当初为何埋下此伏笔，计划在什么剧情节点引爆反转..."
          />
        </el-form-item>
      </template>

      <!-- Form Mode: Generic Key-Value Editor for Other Types -->
      <template v-else-if="editorMode === 'form'">
        <div class="flex flex-col gap-2 mb-3">
          <div v-for="(row, idx) in kvRows" :key="row.id" class="flex items-center gap-2">
            <el-input v-model="row.key" placeholder="属性名（如：境界/关系/地点）" class="!w-40" />
            <el-input v-model="row.value" placeholder="属性值" class="flex-1" />
            <el-button
              text
              type="danger"
              :icon="Delete"
              aria-label="删除属性行"
              @click="removeKvRow(idx)"
            />
          </div>
          <div>
            <el-button size="small" plain :icon="Plus" @click="addKvRow">添加属性字段</el-button>
          </div>
        </div>
      </template>

      <!-- Advanced JSON Mode -->
      <template v-else>
        <el-input
          v-model="formBase.rawJson"
          type="textarea"
          :rows="8"
          class="font-mono"
          placeholder='{"status": "open", "planted_seq": "3"}'
        />
        <div v-if="jsonError" class="text-xs text-[var(--el-color-danger)] mt-1">
          {{ jsonError }}
        </div>
      </template>
    </el-form>

    <template #footer>
      <el-button @click="emit('update:modelValue', false)">取消</el-button>
      <el-button type="primary" :loading="saving" @click="handleSaveEntity">
        {{ isEdit ? '保存修改' : '确认新增' }}
      </el-button>
    </template>
  </el-dialog>
</template>
