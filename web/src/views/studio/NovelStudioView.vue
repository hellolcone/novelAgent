<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate, useRoute, useRouter } from 'vue-router'
import { ElMessageBox } from 'element-plus'
import { DArrowLeft, DArrowRight } from '@element-plus/icons-vue'
import ChapterSidebar from '@/components/studio/ChapterSidebar.vue'
import WorldSettingForm from '@/components/studio/WorldSettingForm.vue'
import CharacterPanel from '@/components/studio/CharacterPanel.vue'
import NovelTextEditor from '@/components/studio/NovelTextEditor.vue'
import AgentCollabPane from '@/components/studio/AgentCollabPane.vue'
import MemorySearchPane from '@/components/studio/MemorySearchPane.vue'
import EntityBoardPane from '@/components/studio/EntityBoardPane.vue'
import EmbeddingMismatchAlert from '@/components/studio/EmbeddingMismatchAlert.vue'
import { settingsApi } from '@/api/settings'
import type { LlmConfigResp } from '@/api/settings'
import { useStudioStore } from '@/stores/studio'
import type { AdoptMode } from '@/stores/studio'
import { useSettingsStore } from '@/stores/settings'
import { useThemeStore } from '@/stores/theme'
import { useSplitPane } from '@/composables/useSplitPane'

const route = useRoute()
const router = useRouter()
const studioStore = useStudioStore()
const settingsStore = useSettingsStore()
const themeStore = useThemeStore()
const { leftWidth, rightWidth, leftCollapsed, rightCollapsed, startResize } = useSplitPane()

const LEFT_TABS = [
  { key: 'chapters', label: '目录' },
  { key: 'world', label: '设定' },
  { key: 'characters', label: '人物卡' },
] as const

const RIGHT_TABS = [
  { key: 'agent', label: 'AI 多角色协作' },
  { key: 'memory', label: '记忆与实体库' },
] as const

const leftTab = ref<'chapters' | 'world' | 'characters'>('chapters')
const rightTab = ref<'agent' | 'memory'>('agent')
const editorRef = ref<InstanceType<typeof NovelTextEditor> | null>(null)
const serverLlmConfig = ref<LlmConfigResp | null>(null)
let workspaceInitSeq = 0

const novelId = computed(() => Number(route.params.novelId) || 0)

const embeddingMismatch = computed(() => {
  const novel = studioStore.currentNovel
  const cfg = serverLlmConfig.value
  if (!novel || !cfg) return null
  const curModel = (cfg.embedding_model || '').trim()
  const curDim = cfg.embedding_dimension || 0
  const novelModel = (novel.embedding_model || '').trim()
  const novelDim = novel.embedding_dim || 0
  if (!curModel || curDim <= 0 || !novelModel || novelDim <= 0) return null
  if (curModel === novelModel && curDim === novelDim) return null
  return { novelModel, novelDim, currentModel: curModel, currentDim: curDim }
})

const showLeftPane = computed(() => !themeStore.focusMode && !leftCollapsed.value)
const showRightPane = computed(() => !themeStore.focusMode && !rightCollapsed.value)

async function initWorkspace(): Promise<void> {
  if (!novelId.value) {
    await router.replace('/workspace/novels')
    return
  }
  const reqSeq = ++workspaceInitSeq
  const preferredChapter = Number(route.query.chapterId) || undefined
  try {
    const [, cfg] = await Promise.all([
      studioStore.loadStudio(novelId.value, preferredChapter),
      settingsApi.getLlmConfig(true).catch(() => null),
    ])
    if (reqSeq !== workspaceInitSeq) return
    serverLlmConfig.value = cfg
  } catch {
    // Error toast already shown by client interceptor
  }
}

function expandLeftPane(): void {
  themeStore.focusMode = false
  leftCollapsed.value = false
}

function expandRightPane(): void {
  themeStore.focusMode = false
  rightCollapsed.value = false
}

function handleAdoptFromAgent(text: string, mode: AdoptMode): void {
  void editorRef.value?.adoptAiText(text, mode)
}

function handleJumpToChapter(chapterId: number): void {
  void studioStore.selectChapter(chapterId)
}

async function ensureDraftFlushedBeforeLeave(): Promise<boolean> {
  if (!studioStore.activeChapterId) return true
  if (
    studioStore.saveState !== 'dirty' &&
    studioStore.saveState !== 'saving' &&
    studioStore.saveState !== 'error'
  ) {
    return true
  }
  if (!settingsStore.settings.writing.warnUnsaved) return true
  try {
    await ElMessageBox.confirm('当前章节仍有未保存的修改，确定直接离开吗？', '未保存的修改', {
      type: 'warning',
      confirmButtonText: '仍要离开',
      cancelButtonText: '留下继续编辑',
    })
    return true
  } catch {
    return false
  }
}

onBeforeRouteLeave(async () => ensureDraftFlushedBeforeLeave())

onBeforeRouteUpdate(async (to, from) => {
  if (to.params.novelId !== from.params.novelId) {
    return ensureDraftFlushedBeforeLeave()
  }
  return true
})

watch(
  () => route.params.novelId,
  () => {
    void initWorkspace()
  },
)

onMounted(() => {
  void initWorkspace()
})
</script>

<template>
  <div v-loading="studioStore.loadingStudio" class="w-full h-full flex overflow-hidden relative">
    <!-- Left Sidebar: Chapters / World / Characters -->
    <aside
      v-show="showLeftPane"
      class="h-full max-w-[40%] flex flex-col bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)]/80 rounded-2xl overflow-hidden shrink-0"
      style="box-shadow: var(--na-panel-shadow)"
      :style="{ width: `${leftWidth / 16}rem` }"
    >
      <div class="panel-header">
        <div class="flex items-center gap-0.5 bg-[var(--na-bg-subtle)] p-1 rounded-xl min-w-0">
          <button
            v-for="tab in LEFT_TABS"
            :key="tab.key"
            type="button"
            class="na-tab h-7 px-2.5 rounded-lg border-0 cursor-pointer whitespace-nowrap transition-all flex items-center justify-center"
            :class="
              leftTab === tab.key
                ? 'bg-[var(--na-bg-elevated)] text-[var(--na-brand)] font-semibold shadow-xs'
                : 'bg-transparent text-[var(--na-text-secondary)] hover:text-[var(--na-text-primary)]'
            "
            @click="leftTab = tab.key"
          >
            {{ tab.label }}
          </button>
        </div>

        <el-tooltip content="收起左栏" placement="bottom">
          <button
            type="button"
            class="w-8 h-8 rounded-xl border-0 bg-transparent cursor-pointer flex items-center justify-center text-[var(--na-text-muted)] hover:bg-[var(--na-bg-subtle)] hover:text-[var(--na-text-primary)] transition-colors shrink-0"
            aria-label="收起左栏"
            @click="leftCollapsed = true"
          >
            <el-icon :size="14"><DArrowLeft /></el-icon>
          </button>
        </el-tooltip>
      </div>

      <div class="flex-1 min-h-0 overflow-hidden">
        <ChapterSidebar v-show="leftTab === 'chapters'" />
        <WorldSettingForm v-show="leftTab === 'world'" />
        <CharacterPanel v-show="leftTab === 'characters'" />
      </div>
    </aside>

    <!-- Left Drag Splitter -->
    <div
      v-show="showLeftPane"
      class="group w-2.5 h-full cursor-col-resize flex items-center justify-center shrink-0 z-10 select-none"
      @mousedown="startResize('left', $event)"
    >
      <div
        class="w-1 h-12 rounded-full bg-[var(--na-brand)]/0 group-hover:bg-[var(--na-brand)]/75 transition-colors"
      />
    </div>

    <!-- Center Main Pure Novel Editor -->
    <section
      class="flex-1 min-w-0 h-full relative flex flex-col overflow-hidden rounded-2xl border border-solid border-[var(--na-border)]/80 bg-[var(--na-bg-editor)]"
      style="box-shadow: var(--na-panel-shadow)"
    >
      <EmbeddingMismatchAlert
        v-if="embeddingMismatch"
        :novel-id="novelId"
        :novel-model="embeddingMismatch.novelModel"
        :novel-dim="embeddingMismatch.novelDim"
        :current-model="embeddingMismatch.currentModel"
        :current-dim="embeddingMismatch.currentDim"
      />

      <div class="flex-1 min-h-0 relative flex flex-col overflow-hidden">
        <!-- Floating Expand Buttons When Sidebars Are Collapsed -->
        <button
          v-if="!showLeftPane"
          type="button"
          class="absolute left-3 bottom-12 z-10 px-3 py-1.5 rounded-full surface-card shadow-md text-xs cursor-pointer text-[var(--na-text-secondary)] hover:text-[var(--na-brand)] hover:border-[var(--na-brand)] flex items-center gap-1 transition-colors"
          title="展开左侧目录与设定栏"
          aria-label="展开左侧目录与设定栏"
          @click="expandLeftPane"
        >
          <el-icon><DArrowRight /></el-icon>
          <span>目录</span>
        </button>

        <button
          v-if="!showRightPane"
          type="button"
          class="absolute right-3 bottom-12 z-10 px-3 py-1.5 rounded-full surface-card shadow-md text-xs cursor-pointer text-[var(--na-text-secondary)] hover:text-[var(--na-brand)] hover:border-[var(--na-brand)] flex items-center gap-1 transition-colors"
          title="展开右侧 AI 协作与记忆栏"
          aria-label="展开右侧 AI 协作与记忆栏"
          @click="expandRightPane"
        >
          <span>AI 副驾</span>
          <el-icon><DArrowLeft /></el-icon>
        </button>

        <NovelTextEditor ref="editorRef" />
      </div>
    </section>

    <!-- Right Drag Splitter -->
    <div
      v-show="showRightPane"
      class="group w-2.5 h-full cursor-col-resize flex items-center justify-center shrink-0 z-10 select-none"
      @mousedown="startResize('right', $event)"
    >
      <div
        class="w-1 h-12 rounded-full bg-[var(--na-brand)]/0 group-hover:bg-[var(--na-brand)]/75 transition-colors"
      />
    </div>

    <!-- Right Sidebar: Multi-Role Agent Stream & 3-Tier Memory -->
    <aside
      v-show="showRightPane"
      class="h-full max-w-[44%] flex flex-col bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)]/80 rounded-2xl overflow-hidden shrink-0"
      style="box-shadow: var(--na-panel-shadow)"
      :style="{ width: `${rightWidth / 16}rem` }"
    >
      <div class="panel-header">
        <el-tooltip content="收起右栏" placement="bottom">
          <button
            type="button"
            class="w-8 h-8 rounded-xl border-0 bg-transparent cursor-pointer flex items-center justify-center text-[var(--na-text-muted)] hover:bg-[var(--na-bg-subtle)] hover:text-[var(--na-text-primary)] transition-colors shrink-0"
            aria-label="收起右栏"
            @click="rightCollapsed = true"
          >
            <el-icon :size="14"><DArrowRight /></el-icon>
          </button>
        </el-tooltip>

        <div class="flex items-center gap-0.5 bg-[var(--na-bg-subtle)] p-1 rounded-xl min-w-0">
          <button
            v-for="tab in RIGHT_TABS"
            :key="tab.key"
            type="button"
            class="na-tab h-7 px-2.5 rounded-lg border-0 cursor-pointer whitespace-nowrap transition-all flex items-center justify-center"
            :class="
              rightTab === tab.key
                ? 'bg-[var(--na-bg-elevated)] text-[var(--na-brand)] font-semibold shadow-xs'
                : 'bg-transparent text-[var(--na-text-secondary)] hover:text-[var(--na-text-primary)]'
            "
            @click="rightTab = tab.key"
          >
            {{ tab.label }}
          </button>
        </div>
      </div>

      <div class="flex-1 min-h-0 overflow-hidden">
        <AgentCollabPane
          v-show="rightTab === 'agent'"
          :novel-id="novelId"
          :has-selection="editorRef?.hasSelection"
          @adopt="handleAdoptFromAgent"
        />

        <div
          v-if="rightTab === 'memory'"
          class="h-full overflow-y-auto na-scroller p-3 flex flex-col gap-5"
        >
          <section class="flex flex-col gap-2">
            <div class="text-xs font-semibold text-[var(--na-text-primary)]">
              长期语义记忆检索 (pgvector)
            </div>
            <MemorySearchPane :novel-id="novelId" @jump-chapter="handleJumpToChapter" />
          </section>

          <el-divider class="!my-0" />

          <section class="flex flex-col gap-2">
            <div class="text-xs font-semibold text-[var(--na-text-primary)]">
              结构化实体看板 (支持人工修正)
            </div>
            <EntityBoardPane :novel-id="novelId" />
          </section>
        </div>
      </div>
    </aside>
  </div>
</template>
