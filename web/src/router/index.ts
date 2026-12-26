import { defineAsyncComponent } from 'vue'
import type { Component } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import ViewSkeleton from '@/components/common/ViewSkeleton.vue'
import { useAuthStore } from '@/stores/auth'

// 页面组件包装为异步组件：路由立即切换，中间区先显示骨架屏，模块加载完再替换（避免点击后卡在旧页面）
function lazyView(name: string, loader: () => Promise<Component>): Component {
  const comp = defineAsyncComponent({
    loader,
    loadingComponent: ViewSkeleton,
    delay: 0,
  })
  // 让 KeepAlive 的 include 能匹配到
  ;(comp as { name?: string }).name = name
  return comp
}

const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes: [
    {
      path: '/',
      name: 'landing',
      meta: { landingHeader: true, title: 'Novel Agent · AI 小说智能体创作平台' },
      component: () => import('@/views/home/LandingShowcase.vue'),
    },
    {
      path: '/login',
      name: 'login',
      meta: { guestOnly: true, title: '登录 · Novel Agent' },
      component: () => import('@/views/auth/LoginView.vue'),
    },
    {
      path: '/register',
      name: 'register',
      meta: { guestOnly: true, title: '注册 · Novel Agent' },
      component: () => import('@/views/auth/RegisterView.vue'),
    },
    {
      path: '/workspace',
      meta: { requiresAuth: true },
      component: () => import('@/components/layout/WorkspaceLayout.vue'),
      children: [
        {
          path: '',
          name: 'workspace-home',
          meta: { title: '工作台首页 · Novel Agent' },
          component: lazyView('CreatorHome', () => import('@/views/home/CreatorHome.vue')),
        },
        {
          path: 'novels',
          name: 'bookshelf',
          meta: { title: '我的作品 · Novel Agent' },
          component: lazyView('BookshelfView', () => import('@/views/bookshelf/BookshelfView.vue')),
        },
        {
          path: 'novels/:novelId/studio',
          name: 'studio',
          meta: { title: '创作工作台 · Novel Agent' },
          component: lazyView(
            'NovelStudioView',
            () => import('@/views/studio/NovelStudioView.vue'),
          ),
        },
        {
          path: 'pipelines',
          name: 'pipelines',
          meta: { title: '创作管道 · Novel Agent' },
          component: lazyView(
            'PipelineHubView',
            () => import('@/views/pipeline/PipelineHubView.vue'),
          ),
        },
        {
          path: 'settings',
          name: 'settings',
          meta: { title: '系统设置 · Novel Agent' },
          component: lazyView('SettingsView', () => import('@/views/settings/SettingsView.vue')),
        },
      ],
    },
    // Legacy path redirects
    { path: '/welcome', redirect: '/' },
    { path: '/novels', redirect: '/workspace/novels' },
    { path: '/pipelines', redirect: '/workspace/pipelines' },
    { path: '/roles', redirect: '/workspace/pipelines' },
    { path: '/settings', redirect: '/workspace/settings' },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

router.beforeEach(async (to) => {
  const authStore = useAuthStore()
  if (!authStore.initialized) {
    await authStore.initAuth()
  }

  if (typeof to.meta.title === 'string') {
    document.title = to.meta.title
  }

  if (to.meta.requiresAuth && !authStore.isAuthenticated) {
    return {
      name: 'login',
      query: { redirect: to.fullPath },
    }
  }

  if (to.meta.guestOnly && authStore.isAuthenticated) {
    return { name: 'workspace-home' }
  }

  return true
})

export default router
