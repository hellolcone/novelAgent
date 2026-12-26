<script setup lang="ts">
import { nextTick, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { FormInstance, FormRules } from 'element-plus'
import { ElMessage } from 'element-plus'
import { Lock, Message } from '@element-plus/icons-vue'
import { CODE_CAPTCHA_REQUIRED } from '@/api/auth'
import CaptchaField from '@/components/auth/CaptchaField.vue'
import { useAuthStore } from '@/stores/auth'
import { ApiError } from '@/types/api'

const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()

const formRef = ref<FormInstance>()
const captchaRef = ref<InstanceType<typeof CaptchaField>>()
const submitting = ref(false)
const needCaptcha = ref(false)

const form = reactive({
  email: '',
  password: '',
  captchaId: '',
  captchaCode: '',
})

const rules: FormRules<typeof form> = {
  email: [
    { required: true, message: '请输入注册邮箱', trigger: 'blur' },
    { type: 'email', message: '邮箱格式不正确', trigger: 'blur' },
  ],
  password: [
    { required: true, message: '请输入登录密码', trigger: 'blur' },
    { min: 6, message: '密码长度至少 6 位', trigger: 'blur' },
  ],
  captchaCode: [
    {
      validator: (_rule, value: string, callback) => {
        if (needCaptcha.value && !value.trim()) {
          callback(new Error('请输入图形验证码计算结果'))
        } else {
          callback()
        }
      },
      trigger: 'blur',
    },
  ],
}

function resolveSafeRedirect(raw: unknown): string {
  if (typeof raw !== 'string') return '/workspace'
  const trimmed = raw.trim()
  if (!trimmed.startsWith('/') || trimmed.startsWith('//') || trimmed.startsWith('/\\')) {
    return '/workspace'
  }
  return trimmed
}

async function handleSubmit(): Promise<void> {
  if (!formRef.value || submitting.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return

  submitting.value = true
  try {
    await authStore.login({
      email: form.email.trim(),
      password: form.password,
      captcha_id: needCaptcha.value ? form.captchaId : undefined,
      captcha_code: needCaptcha.value ? form.captchaCode.trim() : undefined,
    })
    ElMessage.success('欢迎回来，开始今日创作')
    await router.replace(resolveSafeRedirect(route.query.redirect))
  } catch (err: unknown) {
    // 后端返回 10428 时按需展开图形验证码；若已展开则自动刷新新图（一次性核销）
    if (err instanceof ApiError && err.code === CODE_CAPTCHA_REQUIRED) {
      needCaptcha.value = true
      await nextTick()
      void captchaRef.value?.refresh()
    } else if (needCaptcha.value) {
      void captchaRef.value?.refresh()
    }
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="w-full h-full flex items-center justify-center p-6 overflow-y-auto na-scroller">
    <div
      class="w-full max-w-6xl grid grid-cols-1 md:grid-cols-12 surface-card shadow-lg overflow-hidden"
    >
      <!-- Left Brand Showcase -->
      <div
        class="md:col-span-5 p-8 flex flex-col justify-between bg-[var(--na-brand-soft)] border-b md:border-b-0 md:border-r border-solid border-[var(--na-border)]"
      >
        <div>
          <div class="flex items-center gap-2.5 mb-6">
            <span
              class="w-9 h-9 rounded-xl bg-[var(--na-brand)] text-white flex items-center justify-center font-bold text-lg"
            >
              N
            </span>
            <span class="font-bold text-xl tracking-tight">NovelAgent</span>
          </div>
          <h1 class="text-2xl font-bold leading-snug m-0 mb-3">
            多角色协作与长程记忆驱动的 AI 小说工作台
          </h1>
          <p class="text-sm leading-relaxed text-[var(--na-text-secondary)] m-0">
            策划、执笔、人物、审校、润色五类角色协同流水线，结合三层语义与实体记忆，让百万字长篇连载保持人设不崩、伏笔不断。
          </p>
        </div>

        <div
          class="mt-8 pt-6 border-t border-solid border-[var(--na-border)] flex flex-col gap-2 text-xs text-[var(--na-text-secondary)]"
        >
          <div>· 三栏沉浸式纯净正文编辑器</div>
          <div>· SSE 实时多角色步骤流与安全采纳</div>
          <div>· 人物状态 / 关系 / 伏笔 / 时间线追踪</div>
        </div>
      </div>

      <!-- Right Form -->
      <div class="md:col-span-7 p-8 md:p-10 flex flex-col justify-center">
        <div class="mb-6">
          <h2 class="text-xl font-bold m-0 mb-1.5">登录账号</h2>
          <p class="text-xs muted-text m-0">使用邮箱与密码进入你的个人创作书架</p>
        </div>

        <el-form
          ref="formRef"
          :model="form"
          :rules="rules"
          label-position="top"
          size="large"
          @submit.prevent="handleSubmit"
        >
          <el-form-item label="邮箱地址" prop="email">
            <el-input
              v-model="form.email"
              type="email"
              autocomplete="email"
              placeholder="name@example.com"
              :prefix-icon="Message"
              clearable
            />
          </el-form-item>

          <el-form-item label="登录密码" prop="password">
            <el-input
              v-model="form.password"
              type="password"
              autocomplete="current-password"
              placeholder="请输入密码"
              :prefix-icon="Lock"
              show-password
            />
          </el-form-item>

          <el-form-item v-if="needCaptcha" label="图形验证码" prop="captchaCode">
            <CaptchaField
              ref="captchaRef"
              v-model="form.captchaCode"
              v-model:captcha-id="form.captchaId"
              :auto-load="false"
            />
          </el-form-item>

          <el-button type="primary" class="w-full mt-2" native-type="submit" :loading="submitting">
            进入工作台
          </el-button>
        </el-form>

        <div class="mt-6 flex items-center justify-between text-sm muted-text">
          <router-link to="/" class="muted-text no-underline hover:text-[var(--na-brand)]">
            ← 返回主页
          </router-link>
          <span>
            还没有账号？
            <router-link
              to="/register"
              class="text-[var(--na-brand)] font-medium no-underline hover:underline"
            >
              立即注册
            </router-link>
          </span>
        </div>
      </div>
    </div>
  </div>
</template>
