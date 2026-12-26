import 'virtual:uno.css'
import 'virtual:element-plus-css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import './styles/tokens.css'

import { createApp } from 'vue'
import { createPinia } from 'pinia'

import App from './App.vue'
import router from './router'
import { setUnauthorizedHandler } from './api/client'
import { useAuthStore } from './stores/auth'

const app = createApp(App)
const pinia = createPinia()

app.use(pinia)
app.use(router)

setUnauthorizedHandler(() => {
  const authStore = useAuthStore(pinia)
  authStore.forceClear()
  const current = router.currentRoute.value
  const needsAuth = current.matched.some((r) => Boolean(r.meta.requiresAuth))
  if (needsAuth && current.name !== 'login' && current.name !== 'register') {
    void router.replace({
      name: 'login',
      query: { redirect: current.fullPath },
    })
  }
})

app.mount('#app')

// 空闲时依次预热主导航页面，避免 dev 下首次点击才现场编译；生产环境同样受益
const warmup = [
  () => import('@/views/home/CreatorHome.vue'),
  () => import('@/views/bookshelf/BookshelfView.vue'),
  () => import('@/views/pipeline/PipelineHubView.vue'),
  () => import('@/views/settings/SettingsView.vue'),
]
const idle = (cb: () => void) =>
  'requestIdleCallback' in window
    ? window.requestIdleCallback(cb, { timeout: 3000 })
    : setTimeout(cb, 800)
idle(() => {
  void warmup.reduce(
    (p, load) =>
      p.then(
        () =>
          new Promise<void>((r) =>
            idle(
              () =>
                void load()
                  .catch(() => {})
                  .finally(r),
            ),
          ),
      ),
    Promise.resolve(),
  )
})
