<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import type { FormInstance, FormRules } from 'element-plus'
import { ElMessage } from 'element-plus'
import { MagicStick } from '@element-plus/icons-vue'
import { agentApi } from '@/api/agent'
import { novelApi } from '@/api/novel'
import AiAssistTextarea from '@/components/common/AiAssistTextarea.vue'
import type { Novel, NovelBody } from '@/types/novel'

type NovelTextField = 'synopsis' | 'world_setting' | 'style_guide'

interface NovelFieldConfig {
  key: NovelTextField
  label: string
  autosize: { minRows: number; maxRows: number }
  placeholder: string
  advanced?: boolean
}

const NOVEL_FIELD_CONFIGS: NovelFieldConfig[] = [
  {
    key: 'synopsis',
    label: '核心故事梗概',
    autosize: { minRows: 5, maxRows: 10 },
    placeholder:
      '写一两句大概想法，点右上角「AI 润色扩写」即可自动丰富主角动机、主线矛盾与终局方向...',
  },
  {
    key: 'world_setting',
    label: '世界观与力量/社会法则',
    autosize: { minRows: 5, maxRows: 10 },
    placeholder:
      '地理势力、修炼/科技体系、时代背景、不可违背的底层规则（写个大概即可让 AI 扩写）...',
    advanced: true,
  },
  {
    key: 'style_guide',
    label: '文风与叙事指南',
    autosize: { minRows: 4, maxRows: 8 },
    placeholder: '例如：第三人称有限视角，冷峻克制、重细节动作描写，对话简练留白...',
    advanced: true,
  },
]

const NOVEL_GENRE_PRESETS = [
  '玄幻仙侠',
  '奇幻史诗',
  '科幻未来',
  '悬疑推理',
  '都市异能',
  '历史架空',
  '轻小说',
  '古言权谋',
  '同人衍生',
  '无限流',
  '末世废土',
  '游戏竞技',
]

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    novel?: Novel | null
    prefill?: Partial<NovelBody> | null
    showAdvanced?: boolean
  }>(),
  {
    novel: null,
    prefill: null,
    showAdvanced: true,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
  (e: 'saved', novel: Novel, isEdit: boolean): void
}>()

const formRef = ref<FormInstance>()
const saving = ref(false)
const assistingField = ref<NovelTextField | null>(null)
const fillingAll = ref(false)
let dialogSession = 0

const form = reactive<NovelBody>({
  title: '',
  genre: '',
  synopsis: '',
  world_setting: '',
  style_guide: '',
})

const undoSnapshots = reactive<Partial<Record<NovelTextField, string>>>({})

const isAnyAssisting = computed(() => assistingField.value !== null || fillingAll.value)

const visibleFields = computed(() =>
  NOVEL_FIELD_CONFIGS.filter((f) => !f.advanced || props.showAdvanced),
)

const emptySettingFields = computed<NovelTextField[]>(() =>
  visibleFields.value.map((f) => f.key).filter((f) => !(form[f] ?? '').trim()),
)

const rules: FormRules<NovelBody> = {
  title: [
    { required: true, message: '请输入小说书名', trigger: 'blur' },
    { max: 100, message: '书名不超过 100 个字符', trigger: 'blur' },
  ],
}

watch(
  () => props.modelValue,
  (visible) => {
    dialogSession++
    if (!visible) return
    delete undoSnapshots.synopsis
    delete undoSnapshots.world_setting
    delete undoSnapshots.style_guide
    if (props.novel) {
      form.title = props.novel.title
      form.genre = props.novel.genre ?? ''
      form.synopsis = props.novel.synopsis ?? ''
      form.world_setting = props.novel.world_setting ?? ''
      form.style_guide = props.novel.style_guide ?? ''
    } else {
      form.title = props.prefill?.title ?? ''
      form.genre = props.prefill?.genre ?? ''
      form.synopsis = props.prefill?.synopsis ?? ''
      form.world_setting = props.prefill?.world_setting ?? ''
      form.style_guide = props.prefill?.style_guide ?? ''
    }
  },
)

function hasAnyContext(): boolean {
  return Boolean(
    form.title.trim() ||
    (form.genre ?? '').trim() ||
    (form.synopsis ?? '').trim() ||
    (form.world_setting ?? '').trim() ||
    (form.style_guide ?? '').trim(),
  )
}

async function handleAssistField(field: NovelTextField): Promise<boolean> {
  if (assistingField.value !== null) return false
  if (!hasAnyContext()) {
    ElMessage.warning('请先填写书名、题材或一点构思，再让 AI 帮你扩写')
    return false
  }

  const session = dialogSession
  assistingField.value = field
  const prevValue = form[field] ?? ''
  try {
    const res = await agentApi.assistSetting({
      field,
      title: form.title.trim(),
      genre: (form.genre ?? '').trim(),
      synopsis: (form.synopsis ?? '').trim(),
      world_setting: (form.world_setting ?? '').trim(),
      style_guide: (form.style_guide ?? '').trim(),
    })
    if (session !== dialogSession) return false
    if (res.content) {
      undoSnapshots[field] = prevValue
      form[field] = res.content
      if (!fillingAll.value) {
        ElMessage.success(prevValue.trim() ? '已润色并扩写完成' : '已为你构思初稿')
      }
      return true
    }
    return false
  } catch {
    // Error toast already shown by client interceptor
    return false
  } finally {
    if (assistingField.value === field) {
      assistingField.value = null
    }
  }
}

async function handleFillEmptyFields(): Promise<void> {
  if (isAnyAssisting.value) return
  if (!hasAnyContext()) {
    ElMessage.warning('请先填写书名或选择题材，再使用 AI 一键补全')
    return
  }
  const targets = [...emptySettingFields.value]
  if (targets.length === 0) {
    ElMessage.info('所有设定栏位都已有内容，可点击各栏右侧「AI 润色扩写」单独优化')
    return
  }

  const session = dialogSession
  fillingAll.value = true
  let completed = 0
  try {
    for (const field of targets) {
      if (session !== dialogSession) break
      const ok = await handleAssistField(field)
      if (!ok) break
      completed += 1
    }
    if (session === dialogSession && completed > 0) {
      ElMessage.success(`已为你补全 ${completed} 项设定`)
    }
  } finally {
    fillingAll.value = false
  }
}

function handleUndoField(field: NovelTextField): void {
  if (undoSnapshots[field] === undefined) return
  form[field] = undoSnapshots[field] ?? ''
  delete undoSnapshots[field]
}

function close(): void {
  emit('update:modelValue', false)
}

async function handleSubmit(): Promise<void> {
  if (!formRef.value || saving.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return

  saving.value = true
  try {
    const payload: NovelBody = {
      title: form.title.trim(),
      genre: form.genre?.trim() || '',
      synopsis: form.synopsis?.trim() || '',
      world_setting: form.world_setting?.trim() || '',
      style_guide: form.style_guide?.trim() || '',
    }

    if (props.novel) {
      const updated = await novelApi.update(props.novel.id, payload)
      ElMessage.success('作品设定已更新')
      close()
      emit('saved', updated, true)
    } else {
      const created = await novelApi.create(payload)
      ElMessage.success('新作品创建成功')
      close()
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
    :title="novel ? '编辑作品与设定' : '新建长篇小说'"
    width="min(700px, 92vw)"
    destroy-on-close
    @update:model-value="emit('update:modelValue', $event)"
  >
    <el-form ref="formRef" :model="form" :rules="rules" label-position="top">
      <div class="grid grid-cols-1 sm:grid-cols-3 gap-4 items-start">
        <el-form-item label="作品书名" prop="title" class="sm:col-span-2">
          <el-input
            v-model="form.title"
            placeholder="例如：烬海长明"
            maxlength="100"
            show-word-limit
          />
        </el-form-item>

        <el-form-item label="作品题材" prop="genre">
          <el-select
            v-model="form.genre"
            filterable
            allow-create
            default-first-option
            placeholder="选择或输入题材"
            class="w-full"
          >
            <el-option v-for="g in NOVEL_GENRE_PRESETS" :key="g" :label="g" :value="g" />
          </el-select>
        </el-form-item>
      </div>

      <AiAssistTextarea
        v-for="field in visibleFields"
        :key="field.key"
        :model-value="form[field.key] ?? ''"
        :label="field.label"
        :autosize="field.autosize"
        :placeholder="field.placeholder"
        :assisting="assistingField === field.key"
        :disable-assist="isAnyAssisting && assistingField !== field.key"
        :can-undo="undoSnapshots[field.key] !== undefined"
        :disable-undo="isAnyAssisting"
        @update:model-value="form[field.key] = $event"
        @assist="handleAssistField(field.key)"
        @undo="handleUndoField(field.key)"
      />
    </el-form>

    <template #footer>
      <div class="w-full flex items-center justify-between gap-2">
        <el-button
          v-if="emptySettingFields.length > 0"
          type="primary"
          plain
          round
          :icon="MagicStick"
          :loading="fillingAll"
          :disabled="isAnyAssisting && !fillingAll"
          @click="handleFillEmptyFields"
        >
          AI 一键补全空白设定
        </el-button>
        <span v-else />

        <div class="flex items-center gap-2">
          <el-button round @click="close">取消</el-button>
          <el-button
            type="primary"
            round
            :loading="saving"
            :disabled="isAnyAssisting"
            @click="handleSubmit"
          >
            {{ novel ? '保存修改' : '创建并进入工作台' }}
          </el-button>
        </div>
      </div>
    </template>
  </el-dialog>
</template>
