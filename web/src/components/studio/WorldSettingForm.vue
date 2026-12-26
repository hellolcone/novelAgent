<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { agentApi } from '@/api/agent'
import AiAssistTextarea from '@/components/common/AiAssistTextarea.vue'
import { useStudioStore } from '@/stores/studio'

type NovelTextField = 'synopsis' | 'world_setting' | 'style_guide'

const SETTING_FIELDS: Array<{
  key: NovelTextField
  id: string
  label: string
  rows: number
  placeholder: string
}> = [
  {
    key: 'synopsis',
    id: 'ws-synopsis',
    label: '故事梗概',
    rows: 4,
    placeholder: '主线脉络与核心看点...',
  },
  {
    key: 'world_setting',
    id: 'ws-world',
    label: '世界观底层设定',
    rows: 6,
    placeholder: '势力分布、升级体系、历史纪元与禁忌规则...',
  },
  {
    key: 'style_guide',
    id: 'ws-style',
    label: '文风与叙事规范',
    rows: 4,
    placeholder: '叙事视角、节奏偏好、遣词造句要求...',
  },
]

const studio = useStudioStore()
const saving = ref(false)
const assistingField = ref<NovelTextField | null>(null)
let formSession = 0

const form = reactive({
  title: '',
  genre: '',
  synopsis: '',
  world_setting: '',
  style_guide: '',
})

const hydratedSnapshot = reactive({
  title: '',
  genre: '',
  synopsis: '',
  world_setting: '',
  style_guide: '',
})

const undoSnapshots = reactive<Partial<Record<NovelTextField, string>>>({})

const isDirty = computed(
  () =>
    form.title !== hydratedSnapshot.title ||
    form.genre !== hydratedSnapshot.genre ||
    form.synopsis !== hydratedSnapshot.synopsis ||
    form.world_setting !== hydratedSnapshot.world_setting ||
    form.style_guide !== hydratedSnapshot.style_guide,
)

function hydrateFromCurrentNovel(resetUndo: boolean): void {
  if (resetUndo) {
    delete undoSnapshots.synopsis
    delete undoSnapshots.world_setting
    delete undoSnapshots.style_guide
  }
  const novel = studio.currentNovel
  const next = {
    title: novel?.title ?? '',
    genre: novel?.genre ?? '',
    synopsis: novel?.synopsis ?? '',
    world_setting: novel?.world_setting ?? '',
    style_guide: novel?.style_guide ?? '',
  }
  Object.assign(form, next)
  Object.assign(hydratedSnapshot, next)
}

watch(
  [() => studio.currentNovel?.id, () => studio.currentNovel?.updated_at],
  ([nextId], prev) => {
    const novelChanged = nextId !== prev?.[0]
    if (novelChanged) {
      formSession++
      hydrateFromCurrentNovel(true)
    } else if (!isDirty.value) {
      hydrateFromCurrentNovel(false)
    }
  },
  { immediate: true },
)

async function handleAssist(field: NovelTextField): Promise<void> {
  if (assistingField.value !== null) return
  if (
    !form.title.trim() &&
    !form.genre.trim() &&
    !form.synopsis.trim() &&
    !form.world_setting.trim() &&
    !form.style_guide.trim()
  ) {
    ElMessage.warning('请先填写书名、题材或一点构思')
    return
  }
  const session = formSession
  assistingField.value = field
  const prevValue = form[field]
  try {
    const res = await agentApi.assistSetting({
      field,
      title: form.title.trim(),
      genre: form.genre.trim(),
      synopsis: form.synopsis.trim(),
      world_setting: form.world_setting.trim(),
      style_guide: form.style_guide.trim(),
    })
    if (session !== formSession) return
    if (res.content) {
      undoSnapshots[field] = prevValue
      form[field] = res.content
      ElMessage.success(
        prevValue.trim() ? '已润色扩写，记得点击底部保存' : '已生成初稿，记得点击底部保存',
      )
    }
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    if (assistingField.value === field) {
      assistingField.value = null
    }
  }
}

function handleUndo(field: NovelTextField): void {
  if (undoSnapshots[field] === undefined) return
  form[field] = undoSnapshots[field] ?? ''
  delete undoSnapshots[field]
}

async function handleSave(): Promise<void> {
  if (saving.value) return
  if (!form.title.trim()) {
    ElMessage.warning('书名不能为空')
    return
  }
  saving.value = true
  try {
    const saved = await studio.updateNovelSettings({
      title: form.title.trim(),
      genre: form.genre.trim(),
      synopsis: form.synopsis.trim(),
      world_setting: form.world_setting.trim(),
      style_guide: form.style_guide.trim(),
    })
    if (saved) {
      hydrateFromCurrentNovel(false)
    }
    ElMessage.success('世界观与文风设定已保存')
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div class="h-full overflow-y-auto na-scroller p-3 flex flex-col gap-3">
    <div class="flex flex-col gap-1">
      <label for="ws-title" class="text-xs font-medium muted-text">书名</label>
      <el-input id="ws-title" v-model="form.title" size="small" placeholder="作品标题" />
    </div>

    <div class="flex flex-col gap-1">
      <label for="ws-genre" class="text-xs font-medium muted-text">题材类型</label>
      <el-input
        id="ws-genre"
        v-model="form.genre"
        size="small"
        placeholder="如：仙侠 / 科幻 / 悬疑"
      />
    </div>

    <AiAssistTextarea
      v-for="field in SETTING_FIELDS"
      :key="field.key"
      v-model="form[field.key]"
      variant="compact"
      :input-id="field.id"
      :label="field.label"
      :rows="field.rows"
      :placeholder="field.placeholder"
      :assisting="assistingField === field.key"
      :disable-assist="assistingField !== null && assistingField !== field.key"
      :can-undo="undoSnapshots[field.key] !== undefined"
      :disable-undo="assistingField !== null"
      @assist="handleAssist(field.key)"
      @undo="handleUndo(field.key)"
    />

    <el-button
      type="primary"
      round
      class="w-full mt-1"
      :loading="saving"
      :disabled="assistingField !== null"
      @click="handleSave"
    >
      保存作品设定
    </el-button>
  </div>
</template>
