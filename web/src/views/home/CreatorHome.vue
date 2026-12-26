<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'

defineOptions({ name: 'CreatorHome' })
import { Collection, Cpu, MagicStick, Notebook, Plus, Right, View } from '@element-plus/icons-vue'
import OpenBookIllustration from '@/components/common/OpenBookIllustration.vue'
import NovelFormDialog from '@/components/novel/NovelFormDialog.vue'
import { novelApi } from '@/api/novel'
import { settingsApi } from '@/api/settings'
import { useAuthStore } from '@/stores/auth'
import { useSettingsStore } from '@/stores/settings'
import { formatUnixTime } from '@/utils/format'
import type { Novel, NovelBody } from '@/types/novel'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const settingsStore = useSettingsStore()

const loading = ref(false)
const loadError = ref(false)
const recentNovels = ref<Novel[]>([])
const totalNovels = ref(0)
const serverChatModel = ref('')

const ideaInput = ref('')
const selectedGenre = ref('')

const quickLinks = [
  { label: '新建空白作品', icon: Plus, muted: false, action: () => openQuickCreate(false) },
  {
    label: '管理全部书架作品',
    icon: Collection,
    muted: false,
    action: () => void router.push('/workspace/novels'),
  },
  {
    label: '创作管道与节点配置',
    icon: MagicStick,
    muted: false,
    action: () => void router.push('/workspace/pipelines'),
  },
  {
    label: '大模型与写作偏好设置',
    icon: Cpu,
    muted: false,
    action: () => void router.push('/workspace/settings?tab=llm'),
  },
  { label: '返回官网演示页', icon: View, muted: true, action: () => void router.push('/') },
]

const genreTags = [
  {
    label: '东方仙侠',
    sample: '落魄守阁少年在雨夜唤醒残卷灵识，卷入仙门旧案与秘境暗流。',
  },
  {
    label: '悬疑权谋',
    sample: '一桩十年前的京城失踪案随着半枚残玉重现，三方势力在暗夜博弈。',
  },
  {
    label: '赛博科幻',
    sample: '在记忆可以典当的近未来巨城，一名记忆修复师发现了被抹去的真相。',
  },
  {
    label: '都市异能',
    sample: '普通图书管理员偶然获得“听见旧物回响”的能力，揭开都市隐秘协会。',
  },
  {
    label: '历史架空',
    sample: '乱世边关小吏凭一策粮道奇谋逆转战局，步步走入朝堂棋局。',
  },
  {
    label: '古言虐恋',
    sample: '双面谋士与和亲郡主各怀隐秘使命，在步步惊心的宫廷中彼此试探。',
  },
]

const greetingText = computed(() => {
  const hour = new Date().getHours()
  if (hour < 6) return '夜深了'
  if (hour < 12) return '早上好'
  if (hour < 14) return '中午好'
  if (hour < 18) return '下午好'
  return '晚上好'
})

const latestNovel = computed<Novel | null>(() => recentNovels.value[0] ?? null)
const otherNovels = computed<Novel[]>(() => recentNovels.value.slice(1, 4))

const createVisible = ref(false)
const createPrefill = ref<Partial<NovelBody> | null>(null)

function pickGenreTag(tag: (typeof genreTags)[number]): void {
  selectedGenre.value = tag.label
  ideaInput.value = tag.sample
}

function openQuickCreate(prefillFromHero = false): void {
  createPrefill.value = prefillFromHero
    ? { genre: selectedGenre.value, synopsis: ideaInput.value.trim() }
    : null
  createVisible.value = true
}

function handleNovelCreated(novel: Novel): void {
  void router.push(`/workspace/novels/${novel.id}/studio`)
}

let isFirstActivation = true

async function fetchRecentNovels(silent = false): Promise<void> {
  if (!silent || recentNovels.value.length === 0) {
    loading.value = true
  }
  loadError.value = false
  try {
    const resp = await novelApi.list({ page: 1, page_size: 4 }, true)
    recentNovels.value = resp.novels ?? []
    totalNovels.value = resp.total ?? recentNovels.value.length
  } catch {
    if (!silent || recentNovels.value.length === 0) {
      loadError.value = true
      recentNovels.value = []
      totalNovels.value = 0
    }
  } finally {
    loading.value = false
  }
}

async function fetchLlmSummary(): Promise<void> {
  try {
    const cfg = await settingsApi.getLlmConfig(true)
    serverChatModel.value = cfg.chat_model?.trim() || ''
  } catch {
    // Non-blocking overview summary
  }
}

function handleIdeaKeydown(e: KeyboardEvent): void {
  if (e.isComposing || e.keyCode === 229) return
  openQuickCreate(true)
}

function enterStudio(novelId: number): void {
  void router.push(`/workspace/novels/${novelId}/studio`)
}

onMounted(() => {
  if (typeof route.query.idea === 'string' && route.query.idea.trim()) {
    ideaInput.value = route.query.idea.trim()
  }
  void fetchRecentNovels(false)
  void fetchLlmSummary()
})

onActivated(() => {
  if (isFirstActivation) {
    isFirstActivation = false
    return
  }
  if (typeof route.query.idea === 'string' && route.query.idea.trim()) {
    ideaInput.value = route.query.idea.trim()
  }
  void fetchRecentNovels(true)
  void fetchLlmSummary()
})
</script>

<template>
  <div class="w-full h-full overflow-y-auto na-scroller px-5 md:px-8 pt-7 md:pt-9 pb-12">
    <div class="na-container flex flex-col gap-7">
      <!-- ==================== TOP HERO QUICK-START CARD ==================== -->
      <section class="surface-card p-6 md:p-8 relative overflow-visible flex flex-col gap-5">
        <div
          class="hidden md:block absolute -top-6 right-8 pointer-events-none select-none opacity-90"
        >
          <OpenBookIllustration :width="164" :height="92" :show-page-lines="false" />
        </div>

        <div class="flex items-center gap-3 md:pr-36">
          <span
            class="w-9 h-9 rounded-full bg-[var(--na-brand-soft)] flex items-center justify-center text-base shrink-0 shadow-xs"
          >
            💡
          </span>
          <div>
            <h1 class="text-xl 2xl:text-2xl font-semibold m-0 text-[var(--na-text-primary)]">
              {{ greetingText }}，{{ authStore.displayName }} · AI 小说智能体助手已就绪
            </h1>
            <p class="text-xs muted-text m-0 mt-1">
              输入一句故事构想快速开书，或在下方一键续写你最近的作品
            </p>
          </div>
        </div>

        <div class="flex flex-col sm:flex-row items-stretch sm:items-center gap-3">
          <input
            v-model="ideaInput"
            type="text"
            placeholder="输入一句故事灵感，直接为你创建新书并展开大纲..."
            class="flex-1 h-12 px-5 rounded-full bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)] text-sm text-[var(--na-text-primary)] placeholder:text-[var(--na-text-muted)] outline-none focus:border-[var(--na-brand)]"
            @keydown.enter="handleIdeaKeydown"
          />
          <button
            type="button"
            class="h-12 px-7 rounded-full text-sm cursor-pointer shrink-0 na-gold-btn"
            @click="openQuickCreate(true)"
          >
            一键开书
          </button>
        </div>

        <div class="flex flex-wrap items-center gap-2 text-xs">
          <span class="muted-text mr-1">快捷灵感：</span>
          <button
            v-for="tag in genreTags"
            :key="tag.label"
            type="button"
            class="px-3 py-1.5 rounded-full border border-solid cursor-pointer transition-colors"
            :class="
              selectedGenre === tag.label
                ? 'border-[var(--na-brand)] bg-[var(--na-brand-soft)] text-[var(--na-brand)] font-medium'
                : 'border-[var(--na-border)] bg-[var(--na-bg-subtle)]/70 text-[var(--na-text-secondary)] hover:border-[var(--na-brand)]'
            "
            @click="pickGenreTag(tag)"
          >
            {{ tag.label }}
          </button>
        </div>
      </section>

      <!-- ==================== MAIN 8:4 SPLIT CONTENT ==================== -->
      <div class="grid grid-cols-1 lg:grid-cols-12 gap-7 items-start">
        <section class="lg:col-span-8 flex flex-col gap-4">
          <div class="flex items-center justify-between">
            <h2 class="text-lg font-semibold m-0 text-[var(--na-text-primary)]">继续写作</h2>
            <el-button type="primary" link @click="router.push('/workspace/novels')">
              查看全部作品 <el-icon class="ml-0.5"><Right /></el-icon>
            </el-button>
          </div>

          <div v-if="loading" class="surface-card p-6">
            <el-skeleton :rows="4" animated />
          </div>

          <div
            v-else-if="loadError"
            class="surface-card py-12 px-6 flex flex-col items-center justify-center text-center gap-3"
          >
            <h3 class="text-base font-semibold m-0">最近作品加载失败</h3>
            <p class="text-sm muted-text m-0 max-w-md">
              网络波动或服务暂不可用，请重试以同步你的书架列表。
            </p>
            <el-button type="primary" plain @click="fetchRecentNovels(false)">重新加载</el-button>
          </div>

          <div
            v-else-if="!latestNovel"
            class="surface-card py-14 px-6 flex flex-col items-center justify-center text-center"
          >
            <el-icon :size="44" class="muted-text mb-3"><Notebook /></el-icon>
            <h3 class="text-base font-semibold m-0 mb-1.5">还没有正在创作的作品</h3>
            <p class="text-sm muted-text m-0 mb-5 max-w-md">
              在上方输入一句灵感，或点击下方按钮创建你的第一部长篇小说，开启多角色 AI 协作写作。
            </p>
            <el-button type="primary" :icon="Plus" @click="openQuickCreate(false)">
              创建我的第一部小说
            </el-button>
          </div>

          <template v-else>
            <article
              role="button"
              tabindex="0"
              class="surface-card p-6 hover:border-[var(--na-brand)] transition-colors cursor-pointer flex flex-col gap-4 focus-visible:outline-2 focus-visible:outline-[var(--na-brand)]"
              @click="enterStudio(latestNovel.id)"
              @keydown.enter.self="enterStudio(latestNovel.id)"
              @keydown.space.prevent.self="enterStudio(latestNovel.id)"
            >
              <div class="flex flex-wrap items-start justify-between gap-3">
                <div class="flex items-center gap-2.5 min-w-0">
                  <span
                    class="px-2.5 py-0.5 rounded-full text-xs bg-[var(--na-brand-soft)] text-[var(--na-brand)] font-medium shrink-0"
                  >
                    最近编辑
                  </span>
                  <h3 class="text-xl font-semibold m-0 truncate text-[var(--na-text-primary)]">
                    {{ latestNovel.title }}
                  </h3>
                  <el-tag v-if="latestNovel.genre" size="small" effect="plain" round>
                    {{ latestNovel.genre }}
                  </el-tag>
                </div>
                <span class="text-xs muted-text shrink-0">
                  更新于 {{ formatUnixTime(latestNovel.updated_at || latestNovel.created_at) }}
                </span>
              </div>

              <p class="m-0 text-sm leading-relaxed text-[var(--na-text-secondary)] line-clamp-2">
                {{
                  latestNovel.synopsis ||
                  '暂无作品简介，点击进入三栏创作工作台补充世界观与章节大纲...'
                }}
              </p>

              <div class="flex items-center justify-end pt-1">
                <button
                  type="button"
                  class="px-6 py-2 rounded-full text-sm cursor-pointer na-gold-btn flex items-center gap-1.5"
                  @click.stop="enterStudio(latestNovel.id)"
                >
                  <span>继续写作</span>
                  <el-icon><Right /></el-icon>
                </button>
              </div>
            </article>

            <div v-if="otherNovels.length > 0" class="grid grid-cols-1 md:grid-cols-3 gap-4">
              <article
                v-for="item in otherNovels"
                :key="item.id"
                role="button"
                tabindex="0"
                class="surface-card p-4 hover:border-[var(--na-brand)] cursor-pointer flex flex-col justify-between gap-3 focus-visible:outline-2 focus-visible:outline-[var(--na-brand)]"
                @click="enterStudio(item.id)"
                @keydown.enter.self="enterStudio(item.id)"
                @keydown.space.prevent.self="enterStudio(item.id)"
              >
                <div>
                  <div class="flex items-center justify-between gap-2 mb-1.5">
                    <h4 class="text-sm font-semibold m-0 truncate">{{ item.title }}</h4>
                    <el-tag v-if="item.genre" size="small" effect="plain" round class="shrink-0">
                      {{ item.genre }}
                    </el-tag>
                  </div>
                  <p class="m-0 text-xs muted-text line-clamp-2 leading-relaxed">
                    {{ item.synopsis || '暂无简介' }}
                  </p>
                </div>
                <div class="text-[11px] muted-text flex items-center justify-between">
                  <span>{{ formatUnixTime(item.updated_at || item.created_at) }}</span>
                  <span class="text-[var(--na-brand)]">进入 →</span>
                </div>
              </article>
            </div>
          </template>
        </section>

        <aside class="lg:col-span-4 flex flex-col gap-5">
          <div class="surface-card p-5 flex flex-col gap-4">
            <div class="text-sm font-semibold text-[var(--na-text-primary)]">创作概览</div>
            <div class="grid grid-cols-2 gap-3">
              <div class="p-3.5 rounded-xl bg-[var(--na-bg-subtle)]/75">
                <div class="text-xs muted-text">我的作品</div>
                <div class="text-2xl font-semibold mt-1 text-[var(--na-text-primary)]">
                  {{ totalNovels }}
                  <span class="text-xs font-normal muted-text">部</span>
                </div>
              </div>
              <div class="p-3.5 rounded-xl bg-[var(--na-bg-subtle)]/75">
                <div class="text-xs muted-text">默认编排</div>
                <div class="text-sm font-semibold mt-2 text-[var(--na-text-primary)] truncate">
                  {{
                    settingsStore.settings.agent.defaultMode === 'pipeline'
                      ? '流水线 Pipeline'
                      : '动态路由'
                  }}
                </div>
              </div>
            </div>
            <div
              class="px-3.5 py-2.5 rounded-xl bg-[var(--na-bg-subtle)]/55 flex items-center justify-between text-xs"
            >
              <span class="muted-text">当前模型配置</span>
              <span class="font-mono font-medium text-[var(--na-text-primary)] truncate max-w-44">
                {{ serverChatModel || settingsStore.settings.llm.chatModel || '未配置模型' }}
              </span>
            </div>
          </div>

          <div class="surface-card p-5 flex flex-col gap-2">
            <div class="text-sm font-semibold text-[var(--na-text-primary)] mb-1">快捷入口</div>

            <button
              v-for="item in quickLinks"
              :key="item.label"
              type="button"
              class="w-full text-left px-3.5 py-2.5 rounded-xl border border-solid border-transparent hover:border-[var(--na-border)] bg-transparent hover:bg-[var(--na-bg-subtle)]/75 cursor-pointer flex items-center justify-between text-sm transition-colors"
              :class="
                item.muted ? 'text-[var(--na-text-secondary)]' : 'text-[var(--na-text-primary)]'
              "
              @click="item.action()"
            >
              <span class="flex items-center gap-2.5">
                <el-icon :class="item.muted ? 'muted-text' : 'text-[var(--na-brand)]'">
                  <component :is="item.icon" />
                </el-icon>
                <span>{{ item.label }}</span>
              </span>
              <span class="text-xs muted-text">→</span>
            </button>
          </div>
        </aside>
      </div>
    </div>

    <NovelFormDialog
      v-model="createVisible"
      :prefill="createPrefill"
      :show-advanced="false"
      @saved="handleNovelCreated"
    />
  </div>
</template>
