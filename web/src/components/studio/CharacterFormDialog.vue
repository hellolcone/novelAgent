<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { MagicStick } from '@element-plus/icons-vue'
import { agentApi } from '@/api/agent'
import AiAssistTextarea from '@/components/common/AiAssistTextarea.vue'
import { useStudioStore } from '@/stores/studio'
import type { Character, CharacterTier } from '@/types/novel'

type CharacterAssistField = 'character_profile' | 'character_speaking_style'

export interface CharacterTierOption {
  value: CharacterTier
  label: string
  tagType: 'warning' | 'primary' | 'danger' | 'info'
}

const props = withDefaults(
  defineProps<{
    modelValue: boolean
    character?: Character | null
    defaultTier?: CharacterTier
    tierOptions: CharacterTierOption[]
  }>(),
  {
    character: null,
    defaultTier: 'core',
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: boolean): void
}>()

const studio = useStudioStore()

const saving = ref(false)
const assistingField = ref<CharacterAssistField | null>(null)
const fillingAll = ref(false)
let dialogSession = 0

const form = reactive<{
  name: string
  tier: CharacterTier
  profile: string
  speaking_style: string
}>({
  name: '',
  tier: 'core',
  profile: '',
  speaking_style: '',
})

const undoSnapshots = reactive<Partial<Record<CharacterAssistField, string>>>({})

const CHARACTER_FIELDS: Array<{
  key: CharacterAssistField
  formKey: 'profile' | 'speaking_style'
  label: string
  autosize: { minRows: number; maxRows: number }
  placeholder: string
}> = [
  {
    key: 'character_profile',
    formKey: 'profile',
    label: '身份背景与性格特征',
    autosize: { minRows: 4, maxRows: 10 },
    placeholder: '写几句出身来历、核心执念或性格反差，点右上角「AI 润色扩写」自动丰富人设...',
  },
  {
    key: 'character_speaking_style',
    formKey: 'speaking_style',
    label: '说话风格与口癖台词示例',
    autosize: { minRows: 3, maxRows: 8 },
    placeholder: '例如：语气慵懒散漫，习惯反问，面对危机时言辞极简锋利...',
  },
]

const isEdit = computed(() => Boolean(props.character))
const viewingStateJson = computed(() => props.character?.state_json ?? '')
const isAnyAssisting = computed(() => assistingField.value !== null || fillingAll.value)

const emptyAssistFields = computed<CharacterAssistField[]>(() =>
  CHARACTER_FIELDS.filter((f) => !form[f.formKey].trim()).map((f) => f.key),
)

function getTierLabel(tier: CharacterTier): string {
  return props.tierOptions.find((t) => t.value === tier)?.label ?? '核心配角'
}

watch(
  () => props.modelValue,
  (visible) => {
    dialogSession++
    if (!visible) return
    delete undoSnapshots.character_profile
    delete undoSnapshots.character_speaking_style
    if (props.character) {
      form.name = props.character.name
      form.tier = (props.tierOptions.find((t) => t.value === props.character?.tier)?.value ??
        'core') as CharacterTier
      form.profile = props.character.profile ?? ''
      form.speaking_style = props.character.speaking_style ?? ''
    } else {
      form.name = ''
      form.tier = props.defaultTier
      form.profile = ''
      form.speaking_style = ''
    }
  },
)

function getFieldValue(field: CharacterAssistField): string {
  return field === 'character_profile' ? form.profile : form.speaking_style
}

function setFieldValue(field: CharacterAssistField, value: string): void {
  if (field === 'character_profile') {
    form.profile = value
  } else {
    form.speaking_style = value
  }
}

async function handleAssistField(field: CharacterAssistField): Promise<boolean> {
  if (assistingField.value !== null) return false
  const novel = studio.currentNovel
  if (
    !form.name.trim() &&
    !form.profile.trim() &&
    !form.speaking_style.trim() &&
    !novel?.title?.trim()
  ) {
    ElMessage.warning('请先填写角色姓名或一点简介想法，再让 AI 帮你扩写')
    return false
  }

  const session = dialogSession
  assistingField.value = field
  const prevValue = getFieldValue(field)
  try {
    const res = await agentApi.assistSetting({
      field,
      title: novel?.title?.trim() || '',
      genre: novel?.genre?.trim() || '',
      synopsis: novel?.synopsis?.trim() || '',
      world_setting: novel?.world_setting?.trim() || '',
      style_guide: novel?.style_guide?.trim() || '',
      character_name: form.name.trim(),
      character_tier: getTierLabel(form.tier),
      character_profile: form.profile.trim(),
      character_speaking_style: form.speaking_style.trim(),
    })
    if (session !== dialogSession) return false
    if (res.content) {
      undoSnapshots[field] = prevValue
      setFieldValue(field, res.content)
      if (!fillingAll.value) {
        ElMessage.success(prevValue.trim() ? '已润色并扩写完成' : '已为你构思初稿')
      }
      return true
    }
    return false
  } catch {
    return false
  } finally {
    if (assistingField.value === field) {
      assistingField.value = null
    }
  }
}

async function handleFillEmptyFields(): Promise<void> {
  if (isAnyAssisting.value) return
  if (!form.name.trim() && !studio.currentNovel?.title?.trim()) {
    ElMessage.warning('请先填写角色姓名，再使用 AI 一键补全')
    return
  }
  const targets = [...emptyAssistFields.value]
  if (targets.length === 0) return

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
      ElMessage.success(`已为你补全 ${completed} 项角色设定`)
    }
  } finally {
    fillingAll.value = false
  }
}

function handleUndoField(field: CharacterAssistField): void {
  if (undoSnapshots[field] === undefined) return
  setFieldValue(field, undoSnapshots[field] ?? '')
  delete undoSnapshots[field]
}

async function handleSave(): Promise<void> {
  if (saving.value) return
  if (!form.name.trim()) {
    ElMessage.warning('请输入角色姓名')
    return
  }
  saving.value = true
  try {
    const payload = {
      name: form.name.trim(),
      tier: form.tier,
      profile: form.profile.trim(),
      speaking_style: form.speaking_style.trim(),
    }
    if (props.character) {
      await studio.editCharacter(props.character.id, payload)
      ElMessage.success('人物卡已更新')
    } else {
      await studio.addCharacter(payload)
      ElMessage.success('人物卡已添加')
    }
    emit('update:modelValue', false)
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
    :title="isEdit ? '编辑人物卡' : '新建人物卡'"
    width="min(640px, 92vw)"
    destroy-on-close
    @update:model-value="emit('update:modelValue', $event)"
  >
    <el-form label-position="top">
      <div class="grid grid-cols-1 sm:grid-cols-3 gap-4 items-start">
        <el-form-item label="角色姓名 / 称谓" class="sm:col-span-2" required>
          <el-input v-model="form.name" placeholder="例如：沈惊蛰" maxlength="64" />
        </el-form-item>

        <el-form-item label="角色定位分级">
          <el-select v-model="form.tier" class="w-full">
            <el-option v-for="t in tierOptions" :key="t.value" :label="t.label" :value="t.value" />
          </el-select>
        </el-form-item>
      </div>

      <AiAssistTextarea
        v-for="field in CHARACTER_FIELDS"
        :key="field.key"
        v-model="form[field.formKey]"
        :label="field.label"
        :autosize="field.autosize"
        :placeholder="field.placeholder"
        :assisting="assistingField === field.key"
        :disable-assist="isAnyAssisting && assistingField !== field.key"
        :can-undo="undoSnapshots[field.key] !== undefined"
        :disable-undo="isAnyAssisting"
        @assist="handleAssistField(field.key)"
        @undo="handleUndoField(field.key)"
      />

      <el-form-item
        v-if="isEdit && viewingStateJson"
        label="记忆层动态状态（只读预览，可在右侧实体看板修正）"
      >
        <pre
          class="w-full m-0 px-3 py-2 rounded-xl bg-[var(--na-bg-subtle)] text-xs font-mono text-[var(--na-text-secondary)] whitespace-pre-wrap break-all leading-relaxed"
          >{{ viewingStateJson }}</pre>
      </el-form-item>
    </el-form>

    <template #footer>
      <div class="w-full flex items-center justify-between gap-2">
        <el-button
          v-if="emptyAssistFields.length > 0"
          type="primary"
          plain
          round
          :icon="MagicStick"
          :loading="fillingAll"
          :disabled="isAnyAssisting && !fillingAll"
          @click="handleFillEmptyFields"
        >
          AI 一键补全空白
        </el-button>
        <span v-else />

        <div class="flex items-center gap-2">
          <el-button round @click="emit('update:modelValue', false)">取消</el-button>
          <el-button
            type="primary"
            round
            :loading="saving"
            :disabled="isAnyAssisting"
            @click="handleSave"
          >
            保存角色
          </el-button>
        </div>
      </div>
    </template>
  </el-dialog>
</template>
