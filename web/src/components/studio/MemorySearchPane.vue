<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Right, Search } from '@element-plus/icons-vue'
import { agentApi } from '@/api/agent'
import { useSettingsStore } from '@/stores/settings'
import { useStudioStore } from '@/stores/studio'
import EmbeddingMismatchAlert from '@/components/studio/EmbeddingMismatchAlert.vue'
import type { MemoryItem } from '@/types/agent'

const props = defineProps<{
  novelId: number
}>()

const emit = defineEmits<{
  (e: 'jumpChapter', chapterId: number): void
}>()

const studioStore = useStudioStore()

const query = ref('')
const topK = ref(useSettingsStore().settings.agent.memoryTopK)
const searching = ref(false)
const searchedOnce = ref(false)
const results = ref<MemoryItem[]>([])
const mismatchInfo = ref<{
  novelModel: string
  novelDim: number
  currentModel: string
  currentDim: number
} | null>(null)
let searchSeq = 0

const chapterMap = computed(() => new Map(studioStore.chapters.map((c) => [c.id, c])))

function chapterDisplayLabel(chapterId: number): string {
  const ch = chapterMap.value.get(chapterId)
  if (!ch) return `章节 #${chapterId}`
  return `第 ${ch.seq} 章${ch.title ? ` · ${ch.title}` : ''}`
}

watch(
  () => props.novelId,
  () => {
    searchSeq++
    query.value = ''
    results.value = []
    searchedOnce.value = false
    mismatchInfo.value = null
    searching.value = false
  },
)

function kindLabel(kind: string): {
  text: string
  type: 'primary' | 'success' | 'warning' | 'info'
} {
  switch (kind) {
    case 'summary':
      return { text: '章节摘要', type: 'primary' }
    case 'chunk':
      return { text: '正文片段', type: 'info' }
    case 'event':
      return { text: '关键事件', type: 'warning' }
    case 'setting':
      return { text: '世界设定', type: 'success' }
    default:
      return { text: kind || '记忆片段', type: 'info' }
  }
}

const resultCards = computed(() =>
  results.value.map((item) => ({
    item,
    kindMeta: kindLabel(item.kind),
    scoreText: `${(item.score * 100).toFixed(1)}%`,
    chapterLabel: item.chapter_id > 0 ? chapterDisplayLabel(item.chapter_id) : '',
  })),
)

function handleSearchKeydown(e: Event | KeyboardEvent): void {
  if ('isComposing' in e && (e.isComposing || e.keyCode === 229)) return
  void handleSearch()
}

async function handleSearch(): Promise<void> {
  if (searching.value) return
  const q = query.value.trim()
  if (!q) {
    ElMessage.warning('请输入要召回的剧情、设定或伏笔关键词')
    return
  }
  const reqSeq = ++searchSeq
  const targetNovelId = props.novelId
  searching.value = true
  try {
    const resp = await agentApi.searchMemory(targetNovelId, {
      query: q,
      top_k: topK.value,
    })
    if (reqSeq !== searchSeq || props.novelId !== targetNovelId) return
    searchedOnce.value = true
    results.value = resp.items ?? []
    if (resp.embedding_mismatch) {
      mismatchInfo.value = {
        novelModel: resp.novel_embedding_model ?? '',
        novelDim: resp.novel_embedding_dim ?? 0,
        currentModel: resp.current_embedding_model ?? '',
        currentDim: resp.current_embedding_dim ?? 0,
      }
    } else {
      mismatchInfo.value = null
    }
  } catch {
    // Error toast already handled by client interceptor
  } finally {
    if (reqSeq === searchSeq) {
      searching.value = false
    }
  }
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <div class="flex flex-col gap-2">
      <div class="flex items-center gap-2">
        <el-input
          v-model="query"
          size="small"
          placeholder="语义检索前文伏笔、人物经历、设定..."
          :prefix-icon="Search"
          clearable
          class="flex-1 min-w-0"
          @keydown.enter="handleSearchKeydown"
        />
        <el-input-number
          v-model="topK"
          size="small"
          :min="1"
          :max="20"
          controls-position="right"
          class="!w-22 shrink-0"
          title="召回条数 Top-K"
        />
        <el-button
          type="primary"
          size="small"
          class="shrink-0"
          :loading="searching"
          @click="handleSearch"
        >
          召回
        </el-button>
      </div>
    </div>

    <EmbeddingMismatchAlert
      v-if="mismatchInfo"
      compact
      :novel-id="novelId"
      :novel-model="mismatchInfo.novelModel"
      :novel-dim="mismatchInfo.novelDim"
      :current-model="mismatchInfo.currentModel"
      :current-dim="mismatchInfo.currentDim"
      @rebuilt="mismatchInfo = null"
    />

    <div v-if="!searchedOnce" class="py-4 text-center text-xs muted-text">
      输入问题或线索词（基于 pgvector 向量余弦相似度检索长期记忆）
    </div>

    <div v-else-if="!searching && results.length === 0" class="py-4 text-center text-xs muted-text">
      未检索到匹配的长期语义记忆条目
    </div>

    <div v-else class="flex flex-col gap-2">
      <div
        v-for="card in resultCards"
        :key="card.item.id"
        class="p-2.5 rounded-lg bg-[var(--na-bg-subtle)] border border-solid border-[var(--na-border)] flex flex-col gap-1.5 text-xs"
      >
        <div class="flex items-center justify-between gap-2">
          <el-tag :type="card.kindMeta.type" size="small" effect="plain">
            {{ card.kindMeta.text }}
          </el-tag>
          <span class="text-[11px] muted-text"> 相关度 {{ card.scoreText }} </span>
        </div>

        <p class="m-0 leading-relaxed whitespace-pre-wrap text-[var(--na-text-primary)]">
          {{ card.item.content }}
        </p>

        <div v-if="card.chapterLabel" class="flex justify-end">
          <el-button
            type="primary"
            link
            size="small"
            @click="emit('jumpChapter', card.item.chapter_id)"
          >
            定位至 {{ card.chapterLabel }}
            <el-icon class="ml-0.5"><Right /></el-icon>
          </el-button>
        </div>
      </div>
    </div>
  </div>
</template>
