<script setup lang="ts">
import { computed, watch } from 'vue'
import { RouterView, useRoute, useRouter } from 'vue-router'
import { useStorage } from '@vueuse/core'
import WorkspaceSidebar from '@/components/layout/WorkspaceSidebar.vue'
import { useAuthStore } from '@/stores/auth'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const userCollapsed = useStorage<boolean>('na-workspace-sidebar-collapsed', false)
const isStudioRoute = computed(() => route.name === 'studio')

// In single-book 3-column Studio mode, auto-collapse the main sidebar to a sleek icon rail
const isCollapsed = computed(() => isStudioRoute.value || userCollapsed.value)

// Keep persistent top-level workspace pages alive for instant nav switching; exclude per-book Studio
const cachedViews = ['CreatorHome', 'BookshelfView', 'PipelineHubView', 'SettingsView']

function toggleSidebar(): void {
  if (isStudioRoute.value) {
    void router.push('/workspace/novels')
    return
  }
  userCollapsed.value = !userCollapsed.value
}

async function handleLogout(): Promise<void> {
  if (authStore.loggingOut) return
  await authStore.logout()
  await router.replace('/')
}

watch(
  () => authStore.isAuthenticated,
  (loggedIn) => {
    if (!loggedIn && !authStore.loggingOut && route.name !== 'login' && route.name !== 'register') {
      void router.replace({
        name: 'login',
        query: { redirect: route.fullPath },
      })
    }
  },
)
</script>

<template>
  <div
    class="w-full h-full grid overflow-hidden p-2.5 gap-2.5"
    :class="
      isCollapsed
        ? 'grid-cols-[4rem_minmax(0,1fr)]'
        : 'grid-cols-[14rem_minmax(0,1fr)] 2xl:grid-cols-[16rem_minmax(0,1fr)]'
    "
  >
    <!-- Independent Persistent Left Workspace Navigation Sidebar -->
    <WorkspaceSidebar
      :collapsed="isCollapsed"
      :is-studio-route="isStudioRoute"
      @toggle="toggleSidebar"
      @logout="handleLogout"
    />

    <!-- Right Workspace Content Area -->
    <main class="min-w-0 h-full overflow-hidden flex flex-col">
      <RouterView v-slot="{ Component }">
        <KeepAlive :include="cachedViews">
          <component :is="Component" />
        </KeepAlive>
      </RouterView>
    </main>
  </div>
</template>
