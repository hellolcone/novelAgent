<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Right, UserFilled } from '@element-plus/icons-vue'
import BrandLogo from '@/components/common/BrandLogo.vue'
import ThemeSwitcher from '@/components/common/ThemeSwitcher.vue'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const authStore = useAuthStore()

const helpVisible = ref(false)

function handleCommunityClick(): void {
  ElMessage.info('创作者社区即将开放，敬请期待')
}
</script>

<template>
  <header
    class="h-16 2xl:h-20 px-4 md:px-8 flex items-center justify-center shrink-0 select-none z-20"
  >
    <div class="na-container flex items-center justify-between gap-4">
      <!-- Left: Brand Logo -->
      <button
        type="button"
        class="bg-transparent border-0 cursor-pointer p-0 hover:opacity-90"
        @click="router.push('/')"
      >
        <BrandLogo />
      </button>

      <!-- Center: Public Landing Navigation -->
      <nav class="na-nav hidden md:flex items-center gap-8 lg:gap-12">
        <button
          type="button"
          class="bg-transparent border-0 cursor-pointer px-1 py-1 text-[var(--na-brand)] font-semibold"
          @click="router.push('/')"
        >
          主页
        </button>
        <button
          type="button"
          class="bg-transparent border-0 cursor-pointer px-1 py-1 text-[var(--na-text-primary)] hover:text-[var(--na-brand)] transition-colors"
          @click="handleCommunityClick"
        >
          社区
        </button>
        <button
          type="button"
          class="bg-transparent border-0 cursor-pointer px-1 py-1 text-[var(--na-text-primary)] hover:text-[var(--na-brand)] transition-colors"
          @click="helpVisible = true"
        >
          帮助
        </button>
      </nav>

      <!-- Right: Auth Buttons (Guest) or Enter Workspace CTA (Logged-in) -->
      <div class="flex items-center gap-2.5 shrink-0">
        <ThemeSwitcher mode="icon" placement="bottom-end" />

        <template v-if="!authStore.isAuthenticated">
          <button
            type="button"
            class="h-10 2xl:h-11 px-5 rounded-full text-sm 2xl:text-base font-normal cursor-pointer bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)] text-[var(--na-text-primary)] hover:border-[var(--na-brand)] hover:text-[var(--na-brand)] transition-colors"
            @click="router.push('/login')"
          >
            登录 (Log In)
          </button>
          <button
            type="button"
            class="h-10 2xl:h-11 px-5 rounded-full text-sm 2xl:text-base cursor-pointer na-gold-btn"
            @click="router.push('/register')"
          >
            注册 (Sign Up)
          </button>
        </template>

        <template v-else>
          <button
            type="button"
            class="h-10 2xl:h-11 px-5 rounded-full text-sm 2xl:text-base cursor-pointer na-gold-btn flex items-center gap-1.5"
            @click="router.push('/workspace')"
          >
            <span>进入工作台</span>
            <el-icon><Right /></el-icon>
          </button>
          <button
            type="button"
            class="h-10 2xl:h-11 pl-1.5 pr-3.5 rounded-full flex items-center gap-2 bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)] cursor-pointer text-[var(--na-text-primary)] hover:border-[var(--na-brand)] transition-colors"
            @click="router.push('/workspace/settings')"
          >
            <el-avatar :size="26" :icon="UserFilled" class="!bg-[var(--na-brand)]" />
            <span class="text-sm max-w-24 truncate hidden sm:inline">{{
              authStore.displayName
            }}</span>
          </button>
        </template>
      </div>
    </div>

    <el-dialog v-model="helpVisible" title="Novel Agent 使用指南" width="min(520px, 92vw)">
      <div class="flex flex-col gap-3 text-sm leading-relaxed text-[var(--na-text-secondary)]">
        <p class="m-0">
          <strong class="text-[var(--na-text-primary)]">1. 登录进入个人工作台：</strong>
          登录后自动进入左侧导航式个人工作台，涵盖启动台、作品书架、创作管道与系统设置。
        </p>
        <p class="m-0">
          <strong class="text-[var(--na-text-primary)]">2. 创作管道与节点灵感：</strong>
          按写作流水线（选题→策划→人物→执笔→审校→润色）管理专属灵感素材、角色提示词与自定义写作管道。
        </p>
        <p class="m-0">
          <strong class="text-[var(--na-text-primary)]">3. 三栏沉浸写作与长程记忆：</strong>
          进入单本作品写作时，支持多角色 SSE 流式协作、安全采纳正文与三层记忆实体修正。
        </p>
      </div>
      <template #footer>
        <el-button type="primary" @click="helpVisible = false">知道了</el-button>
      </template>
    </el-dialog>
  </header>
</template>
