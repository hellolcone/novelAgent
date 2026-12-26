<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import OpenBookIllustration from '@/components/common/OpenBookIllustration.vue'
import CharacterDesignShowcase from '@/components/home/CharacterDesignShowcase.vue'
import MiniStudioPreview from '@/components/home/MiniStudioPreview.vue'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const authStore = useAuthStore()

// 1. 选题 (Outline & Topic)
const activeTopic = ref<'genre' | 'outline' | 'brainstorm'>('genre')
const TOPIC_CARDS = [
  {
    key: 'genre' as const,
    title: '小说题材选择',
    desc: '（科幻、奇幻、言情等）',
    prompt: '我想创作一部融合东方奇幻与悬疑权谋的长篇小说，请帮我规划核心世界观与主线开篇。',
    icon: 'spark',
  },
  {
    key: 'outline' as const,
    title: '大纲生成',
    desc: '开启生成小说大纲',
    prompt: '请围绕主角踏入尘封古籍阁发现失落星图的主线，生成三幕式分卷大纲与前五章细纲。',
    icon: 'book',
  },
  {
    key: 'brainstorm' as const,
    title: '灵感头脑风暴',
    desc: '激发绝佳的剧情脑洞灵感',
    prompt: '请为“记忆可以典当的古代暗市”这一设定进行头脑风暴，给出 3 个反套路核心冲突。',
    icon: 'bulb',
  },
]

// 3. 埋点 / 剧情转折 (Plot Points / Story Beats)
const activeBeat = ref<'foreshadow' | 'conflict' | 'climax'>('foreshadow')
const PLOT_BEATS = [
  {
    key: 'foreshadow' as const,
    title: '伏笔 (Foreshadowing)',
    desc: '提前埋设人物线索、关键道具与悬念伏笔，为后续反转做好长线铺垫',
    prompt: '请在前三章自然埋入“断裂玉佩与旧案真相”两条暗线伏笔，避免生硬剧透。',
    previewNode: 'beat-foreshadow',
  },
  {
    key: 'conflict' as const,
    title: '冲突 (Conflict)',
    desc: '构建主角立场与各方势力的递进冲突，增强章节张力与情绪对抗',
    prompt: '设计一场主角在宗门试炼中被迫暴露底牌的高能冲突戏，层层加码压迫感。',
    previewNode: 'outline-main',
  },
  {
    key: 'climax' as const,
    title: '关键高潮',
    desc: '精准把控长篇节奏与情绪爆发点，推演卷末反转与关键高潮名场面',
    prompt: '围绕前文全部伏笔回收，推演第一卷卷末的高潮决战与命运转折。',
    previewNode: 'vol-1',
  },
]

// 4. 模型配置 (Model Configuration)
const modelTab = ref<'novel' | 'chat'>('novel')
const selectedModelPreset = ref('novel-pro')
const MODEL_TABS = [
  { key: 'novel' as const, label: '小说专用模型', preset: 'novel-pro' },
  { key: 'chat' as const, label: '创意对话模型', preset: 'creative-chat' },
]
const MODEL_PRESETS = [
  { label: '小说专用模型（长程记忆增强）', value: 'novel-pro' },
  { label: '创意对话模型（脑洞与台词专精）', value: 'creative-chat' },
  { label: '文学精修模型（文风润色与审校）', value: 'editor-refine' },
]
const temperatureVal = ref(50.0)
const speedVal = ref(1.0)
const styleWeightVal = ref(1.2)

// Right Panel: Prompt & Mini Embedded Studio
const heroPrompt = ref('')
const miniActiveNode = ref('outline-main')

function selectModelTab(tab: (typeof MODEL_TABS)[number]): void {
  modelTab.value = tab.key
  selectedModelPreset.value = tab.preset
}

function selectTopic(card: (typeof TOPIC_CARDS)[number]): void {
  activeTopic.value = card.key
  heroPrompt.value = card.prompt
}

function selectBeat(beat: (typeof PLOT_BEATS)[number]): void {
  activeBeat.value = beat.key
  heroPrompt.value = beat.prompt
  miniActiveNode.value = beat.previewNode
}

function handleHeroKeydown(e: KeyboardEvent): void {
  if (e.isComposing || e.keyCode === 229) return
  startCreation()
}

function startCreation(): void {
  const idea = heroPrompt.value.trim()
  const target = idea ? `/workspace?idea=${encodeURIComponent(idea)}` : '/workspace'
  if (authStore.isAuthenticated) {
    void router.push(target)
  } else {
    ElMessage.info('请先登录或注册账号，即可进入你的专属 AI 小说工作台')
    void router.push({
      path: '/login',
      query: { redirect: target },
    })
  }
}
</script>

<template>
  <div class="w-full h-full overflow-y-auto na-scroller px-5 md:px-8 pt-8 md:pt-10 pb-12 relative">
    <!-- Subtle Ambient Golden Sparkles -->
    <div class="pointer-events-none fixed inset-0 overflow-hidden z-0 opacity-60">
      <span
        class="absolute right-[10%] top-[14%] w-2 h-2 rounded-full bg-[var(--na-gold-1)] blur-[1px]"
      />
      <span class="absolute right-[24%] top-[22%] w-1.5 h-1.5 rounded-full bg-[var(--na-gold-2)]" />
      <span
        class="absolute right-[6%] top-[48%] w-2 h-2 rounded-full bg-[var(--na-gold-1)] blur-[1px]"
      />
      <span class="absolute left-[48%] top-[12%] w-1.5 h-1.5 rounded-full bg-[var(--na-gold-2)]" />
    </div>

    <!-- Main 2-Column Prototype Container -->
    <div
      class="relative z-10 na-container grid grid-cols-1 xl:grid-cols-12 gap-7 2xl:gap-10 items-stretch"
    >
      <!-- ==================== LEFT MAIN CARD ==================== -->
      <section
        class="xl:col-span-6 surface-card p-6 md:p-7 !bg-[var(--na-bg-elevated)]/95 flex flex-col gap-5 relative overflow-visible"
      >
        <div class="hidden sm:block absolute -top-7 right-6 pointer-events-none select-none z-10">
          <OpenBookIllustration :width="188" :height="108" />
        </div>

        <h1
          class="text-xl 2xl:text-2xl font-semibold tracking-tight m-0 text-[var(--na-text-primary)] sm:pr-36"
        >
          AI 小说智能体创作构想
        </h1>

        <!-- Section 1: 选题 -->
        <div class="flex flex-col gap-2.5">
          <div class="flex items-center gap-2 text-sm font-semibold text-[var(--na-text-primary)]">
            <span
              class="w-5 h-5 rounded-md bg-[var(--na-brand-soft)] text-[var(--na-brand)] flex items-center justify-center text-xs"
            >
              ✦
            </span>
            <span>选题 (Outline &amp; Topic)</span>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <button
              v-for="card in TOPIC_CARDS"
              :key="card.key"
              type="button"
              class="text-left p-3.5 rounded-2xl border border-solid cursor-pointer transition-colors flex items-center justify-between gap-2"
              :class="
                activeTopic === card.key
                  ? 'bg-[var(--na-brand-soft)] border-[var(--na-brand)] shadow-sm'
                  : 'bg-[var(--na-bg-subtle)]/75 border-[var(--na-border)] hover:border-[var(--na-brand)]/70'
              "
              @click="selectTopic(card)"
            >
              <div class="min-w-0">
                <div class="text-sm font-semibold text-[var(--na-text-primary)] truncate">
                  {{ card.title }}
                </div>
                <div class="text-[11px] muted-text mt-1 truncate">{{ card.desc }}</div>
              </div>
              <span
                class="w-7 h-7 rounded-full bg-[var(--na-brand-soft)] text-[var(--na-gold-link)] flex items-center justify-center shrink-0 text-sm"
              >
                {{ card.icon === 'spark' ? '✧' : card.icon === 'book' ? '📖' : '💡' }}
              </span>
            </button>
          </div>
        </div>

        <!-- Section 2: 人物角色 -->
        <div class="flex flex-col gap-2.5">
          <div class="flex items-center gap-2 text-sm font-semibold text-[var(--na-text-primary)]">
            <span
              class="w-5 h-5 rounded-md bg-[var(--na-brand-soft)] text-[var(--na-brand)] flex items-center justify-center text-xs"
            >
              ☺
            </span>
            <span>人物角色 (Character Design)</span>
          </div>

          <CharacterDesignShowcase />
        </div>

        <!-- Section 3: 埋点 -->
        <div class="flex flex-col gap-2.5">
          <div class="flex items-center gap-2 text-sm font-semibold text-[var(--na-text-primary)]">
            <span
              class="w-5 h-5 rounded-md bg-[var(--na-brand-soft)] text-[var(--na-brand)] flex items-center justify-center text-xs"
            >
              ⚡
            </span>
            <span>埋点 / 剧情转折 (Plot Points / Story Beats)</span>
          </div>

          <div class="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <button
              v-for="(beat, index) in PLOT_BEATS"
              :key="beat.key"
              type="button"
              class="text-left p-3.5 rounded-2xl border border-solid cursor-pointer transition-colors relative flex flex-col gap-1.5"
              :class="
                activeBeat === beat.key
                  ? 'bg-[var(--na-brand-soft)] border-[var(--na-brand)] shadow-sm'
                  : 'bg-[var(--na-bg-subtle)]/65 border-[var(--na-border)] hover:border-[var(--na-brand)]/70'
              "
              @click="selectBeat(beat)"
            >
              <div
                class="flex items-center gap-1.5 text-xs font-bold text-[var(--na-text-primary)]"
              >
                <span class="text-[var(--na-brand)]">{{
                  index === 0 ? '📜' : index === 1 ? '⚔️' : '🔥'
                }}</span>
                <span class="truncate">{{ beat.title }}</span>
              </div>
              <p class="m-0 text-[11px] leading-relaxed muted-text line-clamp-2">
                {{ beat.desc }}
              </p>
            </button>
          </div>
        </div>

        <!-- Section 4: 模型配置 -->
        <div class="flex flex-col gap-2.5 mt-auto">
          <div class="flex items-center gap-2 text-sm font-semibold text-[var(--na-text-primary)]">
            <span
              class="w-5 h-5 rounded-md bg-[var(--na-brand-soft)] text-[var(--na-brand)] flex items-center justify-center text-xs"
            >
              ⚙
            </span>
            <span>模型配置 (Model Configuration)</span>
          </div>

          <div
            class="p-4 rounded-2xl bg-[var(--na-bg-subtle)]/55 border border-solid border-[var(--na-border)] grid grid-cols-1 sm:grid-cols-12 gap-4 items-center"
          >
            <div class="sm:col-span-6 flex flex-col gap-2.5">
              <div class="text-xs font-semibold text-[var(--na-text-primary)]">AI 大模型选择</div>
              <div class="grid grid-cols-2 gap-2">
                <button
                  v-for="tab in MODEL_TABS"
                  :key="tab.key"
                  type="button"
                  class="py-2 px-2.5 rounded-xl text-xs font-medium border border-solid cursor-pointer transition-colors"
                  :class="
                    modelTab === tab.key
                      ? 'bg-[var(--na-gold-1)] border-[var(--na-gold-border)] text-[var(--na-gold-text)] font-semibold'
                      : 'bg-[var(--na-bg-elevated)] border-[var(--na-border)] text-[var(--na-text-secondary)]'
                  "
                  @click="selectModelTab(tab)"
                >
                  {{ tab.label }}
                </button>
              </div>
              <el-select v-model="selectedModelPreset" size="default" class="w-full">
                <el-option
                  v-for="m in MODEL_PRESETS"
                  :key="m.value"
                  :label="m.label"
                  :value="m.value"
                />
              </el-select>
            </div>

            <div class="sm:col-span-6 flex flex-col gap-1.5 text-xs">
              <div>
                <div class="flex justify-between text-[var(--na-text-secondary)]">
                  <span>温度值 / 创造力</span>
                  <span class="font-mono font-medium">{{ temperatureVal.toFixed(1) }}</span>
                </div>
                <el-slider v-model="temperatureVal" :min="0" :max="100" :step="1" size="small" />
              </div>
              <div>
                <div class="flex justify-between text-[var(--na-text-secondary)]">
                  <span>长文本生成速度</span>
                  <span class="font-mono font-medium">{{ speedVal.toFixed(1) }}</span>
                </div>
                <el-slider v-model="speedVal" :min="0.5" :max="2.0" :step="0.1" size="small" />
              </div>
              <div>
                <div class="flex justify-between text-[var(--na-text-secondary)]">
                  <span>风格调性权重</span>
                  <span class="font-mono font-medium">{{ styleWeightVal.toFixed(2) }}</span>
                </div>
                <el-slider
                  v-model="styleWeightVal"
                  :min="0.5"
                  :max="2.0"
                  :step="0.05"
                  size="small"
                />
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- ==================== RIGHT MAIN CARD ==================== -->
      <section
        class="xl:col-span-6 surface-card p-6 md:p-7 !bg-[var(--na-bg-elevated)]/92 flex flex-col gap-5 relative overflow-hidden"
      >
        <div class="flex items-center gap-2.5">
          <span
            class="w-8 h-8 rounded-full bg-[var(--na-brand-soft)] flex items-center justify-center text-base shadow-sm"
          >
            💡
          </span>
          <h2
            class="text-xl 2xl:text-2xl font-semibold tracking-tight m-0 text-[var(--na-text-primary)]"
          >
            AI 小说智能体助手正在就绪...
          </h2>
        </div>

        <div class="flex items-center gap-3">
          <input
            v-model="heroPrompt"
            type="text"
            aria-label="输入小说构想"
            placeholder="AI 小说智能体助手正在就绪，输入你的小说构想..."
            class="flex-1 h-11 px-4 rounded-full bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)] text-sm text-[var(--na-text-primary)] placeholder:text-[var(--na-text-muted)] outline-none focus:border-[var(--na-brand)] shadow-inner"
            @keydown.enter="handleHeroKeydown"
          />
          <button
            type="button"
            class="h-11 px-7 rounded-full text-sm cursor-pointer shrink-0 na-gold-btn"
            @click="startCreation"
          >
            开始创作
          </button>
        </div>

        <MiniStudioPreview
          v-model:active-node="miniActiveNode"
          :is-authenticated="authStore.isAuthenticated"
          @start-creation="startCreation"
          @prompt-change="heroPrompt = $event"
        />

        <!-- Bottom Open Book + Glowing Geometric AI Neural Tree SVG -->
        <div class="flex items-center justify-center pt-1 mt-auto select-none pointer-events-none">
          <svg
            width="260"
            height="122"
            viewBox="0 0 260 122"
            fill="none"
            xmlns="http://www.w3.org/2000/svg"
            aria-hidden="true"
          >
            <circle cx="130" cy="48" r="44" fill="url(#treeHalo)" />
            <g stroke="var(--na-brand)" stroke-width="1.2" opacity="0.88">
              <polygon
                points="130,10 152,22 158,44 142,58 118,58 102,44 108,22"
                fill="var(--na-brand)"
                fill-opacity="0.18"
              />
              <line x1="130" y1="10" x2="130" y2="58" />
              <line x1="108" y1="22" x2="152" y2="22" />
              <line x1="102" y1="44" x2="158" y2="44" />
              <line x1="108" y1="22" x2="142" y2="58" />
              <line x1="152" y1="22" x2="118" y2="58" />
              <line x1="130" y1="58" x2="130" y2="86" stroke-width="1.8" />
              <line x1="118" y1="58" x2="130" y2="78" />
              <line x1="142" y1="58" x2="130" y2="78" />
            </g>
            <circle cx="130" cy="10" r="2.5" fill="var(--na-brand)" />
            <circle cx="152" cy="22" r="2.2" fill="var(--na-brand)" />
            <circle cx="108" cy="22" r="2.2" fill="var(--na-brand)" />
            <circle cx="158" cy="44" r="2.2" fill="var(--na-brand)" />
            <circle cx="102" cy="44" r="2.2" fill="var(--na-brand)" />
            <circle cx="130" cy="34" r="3" fill="var(--na-gold-2)" />
            <circle cx="84" cy="28" r="2" fill="var(--na-gold-2)" opacity="0.7" />
            <circle cx="176" cy="30" r="2.2" fill="var(--na-gold-2)" opacity="0.75" />
            <circle cx="190" cy="54" r="1.6" fill="var(--na-brand)" opacity="0.65" />
            <circle cx="72" cy="56" r="1.6" fill="var(--na-brand)" opacity="0.65" />
            <path
              d="M130 108C105 94 64 91 28 102L46 68C78 60 108 66 130 82C152 66 182 60 214 68L232 102C196 91 155 94 130 108Z"
              fill="var(--na-bg-elevated)"
              stroke="var(--na-brand)"
              stroke-opacity="0.75"
              stroke-width="1.4"
            />
            <path
              d="M130 108C106 99 68 98 34 108L28 102C64 91 105 94 130 108ZM130 108C154 99 192 98 226 108L232 102C196 91 155 94 130 108Z"
              fill="var(--na-brand-soft)"
            />
            <path
              d="M130 82V108"
              stroke="var(--na-brand)"
              stroke-opacity="0.75"
              stroke-width="1.5"
            />
            <path
              d="M130 84C112 75 84 72 54 78M130 93C112 84 84 82 48 89M130 84C148 75 176 72 206 78M130 93C148 84 176 82 212 89"
              stroke="var(--na-border)"
              stroke-width="1"
              stroke-linecap="round"
            />
            <ellipse cx="130" cy="115" rx="92" ry="5" fill="var(--na-brand)" opacity="0.16" />
            <defs>
              <radialGradient id="treeHalo" cx="0.5" cy="0.5" r="0.5">
                <stop offset="0%" stop-color="var(--na-gold-1)" stop-opacity="0.45" />
                <stop offset="100%" stop-color="var(--na-gold-1)" stop-opacity="0" />
              </radialGradient>
            </defs>
          </svg>
        </div>
      </section>
    </div>
  </div>
</template>
