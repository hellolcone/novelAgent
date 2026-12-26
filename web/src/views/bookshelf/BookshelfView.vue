<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'

defineOptions({ name: 'BookshelfView' })
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Edit, Notebook, Plus, Right, Search } from '@element-plus/icons-vue'
import NovelFormDialog from '@/components/novel/NovelFormDialog.vue'
import { novelApi } from '@/api/novel'
import { formatUnixTime } from '@/utils/format'
import type { Novel } from '@/types/novel'

const router = useRouter()

const loading = ref(false)
const novels = ref<Novel[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(12)
const keyword = ref('')

const dialogVisible = ref(false)
const editingNovel = ref<Novel | null>(null)
let fetchSeq = 0

const filteredNovels = computed<Novel[]>(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return novels.value
  return novels.value.filter(
    (item) =>
      item.title.toLowerCase().includes(q) ||
      item.genre?.toLowerCase().includes(q) ||
      item.synopsis?.toLowerCase().includes(q),
  )
})

let isFirstActivation = true

async function fetchNovels(silent = false): Promise<void> {
  const reqSeq = ++fetchSeq
  if (!silent || novels.value.length === 0) {
    loading.value = true
  }
  try {
    const resp = await novelApi.list({ page: page.value, page_size: pageSize.value })
    if (reqSeq !== fetchSeq) return
    novels.value = resp.novels ?? []
    total.value = resp.total ?? novels.value.length
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    if (reqSeq === fetchSeq) {
      loading.value = false
    }
  }
}

function openCreateDialog(): void {
  editingNovel.value = null
  dialogVisible.value = true
}

function openEditDialog(novel: Novel): void {
  editingNovel.value = novel
  dialogVisible.value = true
}

async function handleSaved(saved: Novel, isEdit: boolean): Promise<void> {
  if (isEdit) {
    await fetchNovels()
  } else {
    await router.push(`/workspace/novels/${saved.id}/studio`)
  }
}

async function handleDeleteNovel(novel: Novel): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `确定删除《${novel.title}》吗？删除后该作品下的章节、人物卡与记忆将无法恢复。`,
      '删除确认',
      {
        type: 'warning',
        confirmButtonText: '确认删除',
        cancelButtonText: '取消',
        confirmButtonClass: 'el-button--danger',
      },
    )
    await novelApi.remove(novel.id)
    ElMessage.success('已删除作品')
    if (novels.value.length === 1 && page.value > 1) {
      page.value -= 1
    }
    await fetchNovels()
  } catch {
    // Cancelled or handled
  }
}

function enterStudio(novelId: number): void {
  void router.push(`/workspace/novels/${novelId}/studio`)
}

onMounted(() => {
  void fetchNovels(false)
})

onActivated(() => {
  if (isFirstActivation) {
    isFirstActivation = false
    return
  }
  void fetchNovels(true)
})
</script>

<template>
  <div class="w-full h-full overflow-y-auto na-scroller px-5 md:px-8 pt-7 md:pt-9 pb-12">
    <div class="na-container flex flex-col gap-6">
      <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h1 class="text-xl 2xl:text-2xl font-semibold m-0 mb-1">我的创作书架</h1>
          <p class="text-sm muted-text m-0">
            管理长篇作品设定、世界观法则与文风指南，点击卡片即可进入三栏 AI 写作工作台
          </p>
        </div>

        <div class="flex items-center gap-3 w-full sm:w-auto">
          <el-input
            v-model="keyword"
            placeholder="筛选当前页书名 / 题材..."
            :prefix-icon="Search"
            clearable
            class="flex-1 sm:flex-none sm:!w-64"
          />
          <el-button type="primary" :icon="Plus" class="shrink-0" @click="openCreateDialog">
            新建作品
          </el-button>
        </div>
      </div>

      <div
        v-if="loading"
        class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4 gap-5 2xl:gap-6"
      >
        <div v-for="n in 6" :key="n" class="surface-card p-5">
          <el-skeleton :rows="4" animated />
        </div>
      </div>

      <div
        v-else-if="filteredNovels.length === 0"
        class="surface-card py-16 px-6 flex flex-col items-center justify-center text-center"
      >
        <el-icon :size="48" class="muted-text mb-3"><Notebook /></el-icon>
        <h3 class="text-base font-semibold m-0 mb-1.5">
          {{ keyword ? '没有匹配该关键词的作品' : '书架还没有作品' }}
        </h3>
        <p class="text-sm muted-text m-0 mb-5 max-w-md">
          {{
            keyword
              ? '请尝试清空筛选词或创建一部新小说'
              : '创建你的第一部长篇小说，配置世界观设定与文风指南，让多角色 Agent 陪你推演大纲与执笔正文。'
          }}
        </p>
        <el-button v-if="!keyword" type="primary" :icon="Plus" @click="openCreateDialog">
          创建第一部小说
        </el-button>
      </div>

      <div
        v-else
        class="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4 gap-5 2xl:gap-6"
      >
        <article
          v-for="item in filteredNovels"
          :key="item.id"
          role="button"
          tabindex="0"
          class="surface-card p-5 flex flex-col justify-between hover:border-[var(--na-brand)] hover:shadow-md cursor-pointer group focus-visible:outline-2 focus-visible:outline-[var(--na-brand)]"
          @click="enterStudio(item.id)"
          @keydown.enter.self="enterStudio(item.id)"
          @keydown.space.prevent.self="enterStudio(item.id)"
        >
          <div>
            <div class="flex items-start justify-between gap-2 mb-2.5">
              <h2
                class="text-lg font-semibold m-0 leading-snug line-clamp-1 group-hover:text-[var(--na-brand)]"
              >
                {{ item.title }}
              </h2>
              <el-tag v-if="item.genre" size="small" effect="plain" round class="shrink-0">
                {{ item.genre }}
              </el-tag>
            </div>

            <p
              class="text-sm text-[var(--na-text-secondary)] leading-relaxed line-clamp-3 m-0 min-h-16"
            >
              {{ item.synopsis || '暂无作品简介，点击进入工作台或编辑完善故事梗概...' }}
            </p>
          </div>

          <div
            class="mt-5 pt-3.5 border-0 border-t border-solid border-[var(--na-border)]/70 flex items-center justify-between text-xs muted-text"
          >
            <span>更新于 {{ formatUnixTime(item.updated_at || item.created_at) }}</span>

            <div class="flex items-center gap-1" @click.stop>
              <el-tooltip content="编辑作品设定" placement="top">
                <el-button
                  text
                  size="small"
                  :icon="Edit"
                  aria-label="编辑作品设定"
                  @click="openEditDialog(item)"
                />
              </el-tooltip>
              <el-tooltip content="删除作品" placement="top">
                <el-button
                  text
                  size="small"
                  type="danger"
                  :icon="Delete"
                  aria-label="删除作品"
                  @click="handleDeleteNovel(item)"
                />
              </el-tooltip>
              <el-button type="primary" link size="small" @click="enterStudio(item.id)">
                写作 <el-icon class="ml-0.5"><Right /></el-icon>
              </el-button>
            </div>
          </div>
        </article>
      </div>

      <div v-if="keyword.trim() && total > pageSize" class="text-center text-xs muted-text pt-1">
        当前仅在本地筛选本页结果（{{ filteredNovels.length }} /
        {{ novels.length }} 部），清空关键词可翻页查看全部 {{ total }} 部作品
      </div>

      <div v-else-if="total > pageSize" class="flex justify-center pt-2">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          layout="total, prev, pager, next"
          background
          @current-change="fetchNovels(false)"
        />
      </div>
    </div>

    <NovelFormDialog v-model="dialogVisible" :novel="editingNovel" @saved="handleSaved" />
  </div>
</template>
