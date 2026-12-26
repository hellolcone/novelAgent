<script setup lang="ts">
import { ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  Collection,
  Expand,
  Fold,
  HomeFilled,
  MagicStick,
  Promotion,
  Setting,
  SwitchButton,
  UserFilled,
} from '@element-plus/icons-vue'
import BrandLogo from '@/components/common/BrandLogo.vue'
import ThemeSwitcher from '@/components/common/ThemeSwitcher.vue'
import { useAuthStore } from '@/stores/auth'

defineProps<{
  collapsed: boolean
  isStudioRoute: boolean
}>()

const emit = defineEmits<{
  toggle: []
  logout: []
}>()

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const navItems = [
  { name: 'workspace-home', path: '/workspace', label: '工作台首页', icon: HomeFilled },
  { name: 'bookshelf', path: '/workspace/novels', label: '我的作品', icon: Collection },
  { name: 'pipelines', path: '/workspace/pipelines', label: '创作管道', icon: MagicStick },
  { name: 'settings', path: '/workspace/settings', label: '系统设置', icon: Setting },
] as const

type NavName = (typeof navItems)[number]['name']

const routePrefetchers: Record<NavName, () => Promise<unknown>> = {
  'workspace-home': () => import('@/views/home/CreatorHome.vue'),
  bookshelf: () => import('@/views/bookshelf/BookshelfView.vue'),
  pipelines: () => import('@/views/pipeline/PipelineHubView.vue'),
  settings: () => import('@/views/settings/SettingsView.vue'),
}

const prefetched = new Set<NavName>()
const pendingNavName = ref<NavName | null>(null)

function prefetchRoute(name: NavName): void {
  // 开发态不做悬停预加载，避免鼠标滑过侧栏时并发触发多路由 Vite 编译
  if (import.meta.env.DEV) return
  if (prefetched.has(name)) return
  prefetched.add(name)
  void routePrefetchers[name]().catch(() => {
    prefetched.delete(name)
  })
}

function isActive(itemName: NavName): boolean {
  if (pendingNavName.value) {
    return pendingNavName.value === itemName
  }
  if (itemName === 'bookshelf') {
    return route.name === 'bookshelf' || route.name === 'studio'
  }
  return route.name === itemName
}

function navigateTo(item: (typeof navItems)[number]): void {
  if (route.path === item.path) return
  pendingNavName.value = item.name
  void router.push(item.path).finally(() => {
    if (pendingNavName.value === item.name) {
      pendingNavName.value = null
    }
  })
}

watch(
  () => route.name,
  () => {
    pendingNavName.value = null
  },
)
</script>

<template>
  <aside
    class="w-full min-w-0 h-full flex flex-col justify-between bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)]/80 rounded-2xl select-none z-20 overflow-hidden"
    style="box-shadow: var(--na-panel-shadow)"
  >
    <!-- Top: Brand & Nav Links -->
    <div class="flex flex-col gap-2 px-3 pb-3">
      <!-- Brand Row -->
      <div
        class="h-13 flex items-center border-0 border-b border-solid border-[var(--na-border)]/50"
        :class="collapsed ? 'justify-center' : 'justify-between px-1.5'"
      >
        <button
          type="button"
          class="bg-transparent border-0 cursor-pointer p-0 hover:opacity-90 flex items-center"
          :title="collapsed ? 'Novel Agent 工作台' : undefined"
          @click="router.push('/workspace')"
        >
          <BrandLogo compact :show-text="!collapsed" />
        </button>

        <button
          v-if="!collapsed"
          type="button"
          class="w-7 h-7 rounded-lg flex items-center justify-center bg-transparent border-0 cursor-pointer muted-text hover:bg-[var(--na-bg-subtle)] hover:text-[var(--na-text-primary)]"
          title="收起导航栏"
          @click="emit('toggle')"
        >
          <el-icon :size="15"><Fold /></el-icon>
        </button>
      </div>

      <!-- Expand button when manually collapsed (outside Studio) -->
      <button
        v-if="collapsed && !isStudioRoute"
        type="button"
        class="w-full h-8 rounded-lg flex items-center justify-center bg-transparent border-0 cursor-pointer muted-text hover:bg-[var(--na-bg-subtle)] hover:text-[var(--na-text-primary)]"
        title="展开导航栏"
        @click="emit('toggle')"
      >
        <el-icon :size="15"><Expand /></el-icon>
      </button>

      <!-- Primary Navigation Items -->
      <nav class="flex flex-col gap-1 mt-2">
        <button
          v-for="item in navItems"
          :key="item.name"
          type="button"
          class="w-full py-2.5 rounded-xl border border-solid cursor-pointer transition-[background-color,border-color,color,transform] duration-150 active:scale-[0.98] flex items-center gap-3 text-sm"
          :class="[
            collapsed ? 'justify-center px-0' : 'px-3.5',
            isActive(item.name)
              ? 'border-[var(--na-brand)]/40 bg-[var(--na-brand-soft)] text-[var(--na-brand)] font-semibold'
              : 'border-transparent bg-transparent text-[var(--na-text-secondary)] hover:bg-[var(--na-bg-subtle)] hover:text-[var(--na-text-primary)]',
          ]"
          :title="collapsed ? item.label : undefined"
          @mouseenter="prefetchRoute(item.name)"
          @focus="prefetchRoute(item.name)"
          @click="navigateTo(item)"
        >
          <el-icon :size="18" class="shrink-0"><component :is="item.icon" /></el-icon>
          <span v-if="!collapsed" class="truncate">{{ item.label }}</span>
        </button>
      </nav>
    </div>

    <!-- Bottom: Back to Landing, Theme Switcher, User Profile -->
    <div
      class="p-3 border-0 border-t border-solid border-[var(--na-border)]/70 flex flex-col gap-1.5"
    >
      <button
        type="button"
        class="w-full py-2 rounded-xl border border-solid border-transparent bg-transparent hover:bg-[var(--na-bg-subtle)] cursor-pointer flex items-center gap-2.5 text-sm text-[var(--na-text-secondary)] hover:text-[var(--na-text-primary)] transition-colors"
        :class="collapsed ? 'justify-center px-0' : 'px-3'"
        :title="collapsed ? '返回官网展示页' : undefined"
        @click="router.push('/')"
      >
        <el-icon :size="17" class="shrink-0"><Promotion /></el-icon>
        <span v-if="!collapsed" class="truncate">返回官网首页</span>
      </button>

      <ThemeSwitcher mode="row" :collapsed="collapsed" placement="right-end" />

      <!-- User Row -->
      <div
        class="mt-1 pt-2 border-0 border-t border-solid border-[var(--na-border)]/50 flex items-center"
        :class="collapsed ? 'flex-col gap-1.5 justify-center' : 'justify-between gap-2 px-1'"
      >
        <button
          type="button"
          class="flex items-center gap-2.5 min-w-0 bg-transparent border-0 p-0 cursor-pointer text-left text-[var(--na-text-primary)] hover:opacity-85"
          :title="collapsed ? `${authStore.displayName}（个人设置）` : undefined"
          aria-label="个人设置"
          @mouseenter="prefetchRoute('settings')"
          @click="router.push('/workspace/settings?tab=profile')"
        >
          <el-avatar :size="30" :icon="UserFilled" class="!bg-[var(--na-brand)] shrink-0" />
          <div v-if="!collapsed" class="min-w-0">
            <div class="text-xs font-semibold truncate">{{ authStore.displayName }}</div>
            <div class="text-[10px] muted-text truncate">{{ authStore.user?.email }}</div>
          </div>
        </button>

        <el-tooltip content="退出登录" :placement="collapsed ? 'right' : 'top'">
          <button
            type="button"
            class="w-7 h-7 rounded-lg flex items-center justify-center bg-transparent border-0 cursor-pointer muted-text hover:text-[var(--el-color-danger)] hover:bg-[var(--na-bg-subtle)] shrink-0"
            aria-label="退出登录"
            @click="emit('logout')"
          >
            <el-icon :size="15"><SwitchButton /></el-icon>
          </button>
        </el-tooltip>
      </div>
    </div>
  </aside>
</template>
