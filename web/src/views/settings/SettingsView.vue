<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Component } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Brush, Cpu, EditPen, Files, MagicStick, User } from '@element-plus/icons-vue'
import ProfileSection from '@/components/settings/ProfileSection.vue'
import LlmSection from '@/components/settings/LlmSection.vue'
import WritingSection from '@/components/settings/WritingSection.vue'
import AgentSection from '@/components/settings/AgentSection.vue'
import AppearanceSection from '@/components/settings/AppearanceSection.vue'
import DataSection from '@/components/settings/DataSection.vue'

defineOptions({ name: 'SettingsView' })

const route = useRoute()
const router = useRouter()

const sections = [
  { key: 'profile', label: '个人设置', desc: '账号与登录会话', icon: User },
  { key: 'llm', label: '大模型配置', desc: '服务商、模型与采样参数', icon: Cpu },
  { key: 'writing', label: '写作与编辑器', desc: '排版与保存提醒', icon: EditPen },
  { key: 'agent', label: 'Agent 默认策略', desc: '编排模式与记忆召回', icon: MagicStick },
  { key: 'appearance', label: '外观与显示', desc: '主题与界面缩放', icon: Brush },
  { key: 'data', label: '数据与缓存', desc: '导出、重置与清理', icon: Files },
] as const

type SectionKey = (typeof sections)[number]['key']

function resolveTab(tab: unknown): SectionKey {
  return sections.find((s) => s.key === tab)?.key ?? 'profile'
}

const active = ref<SectionKey>(resolveTab(route.query.tab))

watch(
  () => route.query.tab,
  (nextTab) => {
    const matched = sections.find((s) => s.key === nextTab)?.key
    if (matched && matched !== active.value) {
      active.value = matched
    }
  },
)

const sectionComponents: Record<SectionKey, Component> = {
  profile: ProfileSection,
  llm: LlmSection,
  writing: WritingSection,
  agent: AgentSection,
  appearance: AppearanceSection,
  data: DataSection,
}

const current = computed(() => sections.find((s) => s.key === active.value) ?? sections[0])
const activeSectionComponent = computed(() => sectionComponents[active.value])

function select(key: SectionKey): void {
  active.value = key
  void router.replace({ query: { ...route.query, tab: key } })
}
</script>

<template>
  <div class="w-full h-full overflow-y-auto na-scroller px-5 md:px-8 pt-7 md:pt-9 pb-12">
    <div class="na-container grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
      <!-- Left nav -->
      <nav class="lg:col-span-3 surface-card p-3 flex flex-row lg:flex-col gap-1 overflow-x-auto">
        <button
          v-for="s in sections"
          :key="s.key"
          type="button"
          class="text-left px-3.5 py-3 rounded-xl border border-solid cursor-pointer transition-colors flex items-center gap-3 shrink-0"
          :class="
            active === s.key
              ? 'border-[var(--na-brand)] bg-[var(--na-brand-soft)] text-[var(--na-brand)]'
              : 'border-transparent bg-transparent text-[var(--na-text-primary)] hover:bg-[var(--na-bg-subtle)]'
          "
          @click="select(s.key)"
        >
          <el-icon :size="18"><component :is="s.icon" /></el-icon>
          <span class="min-w-0">
            <span class="block text-sm" :class="active === s.key ? 'font-semibold' : ''">{{
              s.label
            }}</span>
            <span class="hidden lg:block text-xs muted-text mt-0.5 truncate">{{ s.desc }}</span>
          </span>
        </button>
      </nav>

      <!-- Content -->
      <section class="lg:col-span-9 surface-card p-6 md:p-8">
        <div class="mb-6">
          <h1 class="text-xl 2xl:text-2xl font-semibold m-0">{{ current.label }}</h1>
          <p class="text-sm muted-text m-0 mt-1.5">{{ current.desc }}</p>
        </div>

        <KeepAlive>
          <component :is="activeSectionComponent" />
        </KeepAlive>
      </section>
    </div>
  </div>
</template>
