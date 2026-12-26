<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  Bell,
  Document,
  Folder,
  MagicStick,
  Promotion,
  Setting,
  UserFilled,
} from '@element-plus/icons-vue'

const props = defineProps<{
  isAuthenticated: boolean
}>()

const activeNode = defineModel<string>('activeNode', { default: 'outline-main' })

const emit = defineEmits<{
  (e: 'startCreation'): void
  (e: 'promptChange', text: string): void
}>()

type MiniLeftTab = 'outline' | 'setting'

interface MiniNavNode {
  key: string
  label: string
  indent?: boolean
}

const MINI_LEFT_TABS: Array<{ key: MiniLeftTab; label: string; defaultNode: string }> = [
  { key: 'outline', label: '大纲目录', defaultNode: 'outline-main' },
  { key: 'setting', label: '结构设定', defaultNode: 'setting-world' },
]

const MINI_NAV_NODES: Record<MiniLeftTab, MiniNavNode[]> = {
  outline: [
    { key: 'outline-main', label: '▾ 核心大纲主线' },
    { key: 'beat-foreshadow', label: '• 开篇伏笔清单', indent: true },
    { key: 'vol-1', label: '• 第一卷 · 烬海微光', indent: true },
  ],
  setting: [
    { key: 'setting-world', label: '▾ 世界观底层法则' },
    { key: 'setting-chars', label: '• 核心人物设定卡', indent: true },
  ],
}

const OUTLINE_PREVIEW_MAP: Record<
  string,
  { title: string; intro: string; points: string[]; footer: string }
> = {
  'outline-main': {
    title: '大纲草稿',
    intro: 'AI 小说智能体助手已就绪，基于当前选定题材与三层记忆架构，为你生成第一卷核心大纲主线：',
    points: [
      '1. 设定引爆：雨夜古籍阁异象频发，落魄守阁少年意外唤醒沉睡千年的残卷灵识，卷入朝堂与秘境的双重暗流。',
      '2. 冲突升级：同门试探与暗市追杀接踵而至，主角在真假难辨的盟友间周旋，逐步拼凑出十年前灭门旧案的隐秘真相。',
      '3. 卷末高潮：星图重现于大典之夜，前文所有伏笔悉数回收，主角以一己之力改写旧规，开启第二卷远行篇。',
    ],
    footer: '可在右侧继续输入修改指令，或点击下方按钮一键进入完整三栏工作台展开正文创作。',
  },
  'beat-foreshadow': {
    title: '开篇伏笔清单',
    intro: '已为主线梳理 3 条可跨越前 50 章的长程伏笔（写入实体记忆库自动追踪）：',
    points: [
      '1. 器物伏笔：主角贴身旧玉佩上的半道裂纹，实为开启北境秘阁的唯一信物。',
      '2. 人物伏笔：看似散漫的茶楼掌柜，每次出场皆在暗中记录主角灵力波动。',
      '3. 规则伏笔：典当记忆后留下的短暂空白期，将成为卷末识破伪装的关键破绽。',
    ],
    footer: '进入写作工作台后，Critic 审校角色会自动检查每章是否遗漏伏笔回收。',
  },
  'vol-1': {
    title: '第一卷 · 烬海微光',
    intro: '本卷定位为“世界观展开 + 核心团队成型”，共规划 24 章约 7 万字：',
    points: [
      '1. 第 1~6 章：守阁初遇、残卷觉醒与第一次暗市交锋。',
      '2. 第 7~15 章：踏入书院试炼，结识关键伙伴并触发势力暗战。',
      '3. 第 16~24 章：旧案线索汇聚，星图大典迎来第一卷终极反转。',
    ],
    footer: '点击「开始创作」即可直接创建本书并自动生成首章细纲。',
  },
  'setting-world': {
    title: '世界观底层法则',
    intro: '所有 AI 角色在续写与审校时都会自动挂载此世界观规则，防止设定吃书：',
    points: [
      '1. 力量体系：星纹九阶，每升一阶需承接一段对应代价的旧日记忆。',
      '2. 核心势力：大胤钦天监、北境剑阁与游走暗市的典当行三足鼎立。',
      '3. 叙事禁律：严禁无代价战力暴涨，所有关键道具需在前文有回收线索。',
    ],
    footer: '进入工作台左侧「设定」面板可随时补充与修改全书世界观。',
  },
  'setting-chars': {
    title: '核心人物设定卡',
    intro: '人物卡将同步注入 Character 顾问与 Critic 审校官，保持口吻与状态一致：',
    points: [
      '1. 沈惊蛰（主角）：冷峻克制、善观察微末细节，台词简短留白。',
      '2. 陆青辞（核心配角）：茶楼掌柜，言辞散漫爱算账，实为旧案见证者。',
      '3. 谢无涯（核心反派）：钦天监少监，谋定后动，以秩序为名行私欲。',
    ],
    footer: '进入工作台左侧「人物卡」面板可管理人物动态状态与关系网。',
  },
}

const miniLeftTab = ref<MiniLeftTab>('outline')
const miniChatInput = ref('')

const currentNavNodes = computed(() => MINI_NAV_NODES[miniLeftTab.value])
const currentPreview = computed(
  () => OUTLINE_PREVIEW_MAP[activeNode.value] ?? OUTLINE_PREVIEW_MAP['outline-main']!,
)

const miniMessages = ref<Array<{ role: 'user' | 'ai'; text: string }>>([
  { role: 'user', text: 'AI 小说智能体助手正在就绪...' },
  {
    role: 'ai',
    text: '你好！我已加载策划（Planner）、执笔（Writer）、人物（Character）与审校（Critic）协作链。选好左侧题材、角色或剧情埋点，即可开始推演大纲与正文。',
  },
  {
    role: 'ai',
    text: '提示：登录后进入「我的作品」即可使用完整三栏沉浸式编辑器、实时 SSE 多角色流式吐字与 pgvector 三层记忆检索。',
  },
])

function switchLeftTab(tab: MiniLeftTab, defaultNode: string): void {
  miniLeftTab.value = tab
  activeNode.value = defaultNode
}

function handleMiniSend(): void {
  const text = miniChatInput.value.trim()
  if (!text) return
  miniMessages.value.push({ role: 'user', text })
  miniChatInput.value = ''
  emit('promptChange', text)
  miniMessages.value.push({
    role: 'ai',
    text: `已记录你的构思「${text.slice(0, 28)}${text.length > 28 ? '...' : ''}」。点击「开始创作」进入作品工作台即可启动后端多角色流式生成。`,
  })
}

function handleInputKeydown(e: KeyboardEvent): void {
  if (e.isComposing || e.keyCode === 229) return
  handleMiniSend()
}
</script>

<template>
  <div
    class="rounded-2xl bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)] shadow-lg overflow-hidden flex flex-col"
  >
    <div
      class="h-9 px-3.5 bg-[var(--na-bg-subtle)] border-0 border-b border-solid border-[var(--na-border)] flex items-center justify-between text-xs"
    >
      <div class="flex items-center gap-1.5 font-bold text-[var(--na-text-primary)]">
        <span>📖</span>
        <span>Novel Agent</span>
      </div>
      <div class="flex items-center gap-2.5 text-[var(--na-text-secondary)]">
        <span
          class="px-2.5 py-0.5 rounded-full bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)] text-[10px]"
        >
          {{ props.isAuthenticated ? '工作台就绪' : '登录 / 预览' }}
        </span>
        <el-icon :size="13"><Bell /></el-icon>
        <el-avatar :size="20" :icon="UserFilled" class="!bg-[var(--na-brand)]" />
      </div>
    </div>

    <div class="grid grid-cols-1 md:grid-cols-12 min-h-[20rem] 2xl:min-h-[24rem]">
      <div
        class="md:col-span-3 border-0 border-b md:border-b-0 md:border-r border-solid border-[var(--na-border)] bg-[var(--na-bg-subtle)]/65 flex"
      >
        <div
          class="w-8 py-3 border-0 border-r border-solid border-[var(--na-border)] flex flex-col items-center gap-3 text-[var(--na-text-muted)] shrink-0"
        >
          <el-icon :size="14" class="text-[var(--na-brand)]"><Folder /></el-icon>
          <el-icon :size="14"><Document /></el-icon>
          <el-icon :size="14"><MagicStick /></el-icon>
          <el-icon :size="14" class="mt-auto"><Setting /></el-icon>
        </div>

        <div class="flex-1 p-2 flex flex-col gap-2 text-[11px] min-w-0">
          <div
            class="grid grid-cols-2 gap-1 bg-[var(--na-bg-elevated)] p-0.5 rounded-md border border-solid border-[var(--na-border)]"
          >
            <button
              v-for="tab in MINI_LEFT_TABS"
              :key="tab.key"
              type="button"
              class="py-0.5 rounded text-[10px] border-0 cursor-pointer"
              :class="
                miniLeftTab === tab.key
                  ? 'bg-[var(--na-brand-soft)] text-[var(--na-brand)] font-semibold'
                  : 'bg-transparent muted-text'
              "
              @click="switchLeftTab(tab.key, tab.defaultNode)"
            >
              {{ tab.label }}
            </button>
          </div>

          <div class="flex flex-col gap-1">
            <button
              v-for="node in currentNavNodes"
              :key="node.key"
              type="button"
              class="text-left rounded-md border-0 cursor-pointer truncate transition-colors"
              :class="[
                node.indent ? 'pl-4 pr-2 py-1' : 'px-2 py-1.5',
                activeNode === node.key
                  ? 'bg-[var(--na-brand-soft)] text-[var(--na-brand)] font-semibold'
                  : 'bg-transparent text-[var(--na-text-secondary)] hover:bg-[var(--na-bg-subtle)]',
              ]"
              @click="activeNode = node.key"
            >
              {{ node.label }}
            </button>
          </div>
        </div>
      </div>

      <div
        class="md:col-span-5 p-3.5 border-0 border-b md:border-b-0 md:border-r border-solid border-[var(--na-border)] bg-[var(--na-bg-editor)] flex flex-col justify-between gap-3"
      >
        <div class="flex flex-col gap-2">
          <div class="text-sm font-bold text-[var(--na-text-primary)]">
            {{ currentPreview.title }}
          </div>
          <p class="m-0 text-[11px] leading-relaxed text-[var(--na-text-secondary)]">
            {{ currentPreview.intro }}
          </p>
          <div
            class="flex flex-col gap-1.5 text-[11px] leading-relaxed text-[var(--na-text-primary)]"
          >
            <p v-for="pt in currentPreview.points" :key="pt" class="m-0">{{ pt }}</p>
          </div>
          <p class="m-0 text-[10px] leading-relaxed muted-text pt-1">
            {{ currentPreview.footer }}
          </p>
        </div>

        <div class="flex justify-center pt-1">
          <button
            type="button"
            class="px-5 py-1.5 rounded-full text-xs cursor-pointer na-gold-btn"
            @click="emit('startCreation')"
          >
            一键生成大纲
          </button>
        </div>
      </div>

      <div
        class="md:col-span-4 p-3 bg-[var(--na-bg-elevated)] flex flex-col justify-between gap-2.5"
      >
        <div
          class="flex items-center justify-between text-xs font-bold text-[var(--na-text-primary)]"
        >
          <span>AI 助手</span>
          <span class="muted-text tracking-widest">···</span>
        </div>

        <div
          class="flex-1 overflow-y-auto na-scroller max-h-48 2xl:max-h-64 flex flex-col gap-2 pr-0.5"
        >
          <div v-for="(msg, idx) in miniMessages" :key="idx" class="flex flex-col gap-0.5">
            <span class="text-[10px] muted-text">
              {{ msg.role === 'user' ? '作者' : 'Novel Agent' }}
            </span>
            <div
              class="p-2 rounded-xl text-[11px] leading-relaxed border border-solid border-[var(--na-border)]"
              :class="
                msg.role === 'user'
                  ? 'bg-[var(--na-brand-soft)] text-[var(--na-text-primary)]'
                  : 'bg-[var(--na-bg-subtle)] text-[var(--na-text-secondary)]'
              "
            >
              {{ msg.text }}
            </div>
          </div>
        </div>

        <div class="flex flex-col gap-2 pt-1">
          <div
            class="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)] focus-within:border-[var(--na-brand)]"
          >
            <input
              v-model="miniChatInput"
              type="text"
              aria-label="输入预览构思指令"
              placeholder="输入构思指令..."
              class="flex-1 min-w-0 bg-transparent border-0 outline-none text-[11px] text-[var(--na-text-primary)]"
              @keydown.enter="handleInputKeydown"
            />
            <button
              type="button"
              class="bg-transparent border-0 p-0.5 cursor-pointer text-[var(--na-brand)]"
              title="发送预览指令"
              aria-label="发送预览指令"
              @click="handleMiniSend"
            >
              <el-icon :size="13"><Promotion /></el-icon>
            </button>
          </div>

          <button
            type="button"
            class="w-full py-1.5 rounded-xl text-xs cursor-pointer na-gold-btn"
            @click="emit('startCreation')"
          >
            开始创作
          </button>
        </div>
      </div>
    </div>
  </div>
</template>
