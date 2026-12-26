<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import type { FormInstance, FormRules } from 'element-plus'
import { ElMessage } from 'element-plus'
import { Lock, Message, User } from '@element-plus/icons-vue'
import CaptchaField from '@/components/auth/CaptchaField.vue'
import { useAuthStore } from '@/stores/auth'

const router = useRouter()
const authStore = useAuthStore()

const formRef = ref<FormInstance>()
const captchaRef = ref<InstanceType<typeof CaptchaField>>()
const submitting = ref(false)

const form = reactive({
  username: '',
  email: '',
  password: '',
  confirmPassword: '',
  captchaId: '',
  captchaCode: '',
})

const rules: FormRules<typeof form> = {
  username: [{ max: 32, message: '笔名最长不超过 32 个字符', trigger: 'blur' }],
  email: [
    { required: true, message: '请输入邮箱地址', trigger: 'blur' },
    { type: 'email', message: '请输入有效的邮箱格式', trigger: 'blur' },
  ],
  password: [
    { required: true, message: '请设置登录密码', trigger: 'blur' },
    { min: 6, max: 64, message: '密码长度需在 6 ~ 64 位之间', trigger: 'blur' },
  ],
  confirmPassword: [
    { required: true, message: '请再次确认密码', trigger: 'blur' },
    {
      validator: (_rule, value: string, callback) => {
        if (value !== form.password) {
          callback(new Error('两次输入的密码不一致'))
        } else {
          callback()
        }
      },
      trigger: 'blur',
    },
  ],
  captchaCode: [{ required: true, message: '请输入图形验证码计算结果', trigger: 'blur' }],
}

async function handleRegister(): Promise<void> {
  if (!formRef.value || submitting.value) return
  const valid = await formRef.value.validate().catch(() => false)
  if (!valid) return

  submitting.value = true
  try {
    await authStore.register({
      email: form.email.trim(),
      password: form.password,
      username: form.username.trim() || undefined,
      captcha_id: form.captchaId,
      captcha_code: form.captchaCode.trim(),
    })
    ElMessage.success('注册成功，已自动登录')
    await router.replace('/workspace')
  } catch {
    // 后端一次性核销验证码，提交失败后自动刷新新图并清空输入框
    void captchaRef.value?.refresh()
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="w-full h-full flex items-center justify-center p-6 overflow-y-auto na-scroller">
    <div class="w-full max-w-xl surface-card shadow-lg p-8 md:p-10">
      <div class="flex items-center gap-2.5 mb-6">
        <span
          class="w-8 h-8 rounded-xl bg-[var(--na-brand)] text-white flex items-center justify-center font-bold"
        >
          N
        </span>
        <span class="font-bold text-lg">创建 NovelAgent 创作者账号</span>
      </div>

      <el-form
        ref="formRef"
        :model="form"
        :rules="rules"
        label-position="top"
        size="large"
        @submit.prevent="handleRegister"
      >
        <el-form-item label="创作者笔名（可选）" prop="username">
          <el-input
            v-model="form.username"
            autocomplete="nickname"
            placeholder="例如：青衫客"
            :prefix-icon="User"
            clearable
          />
        </el-form-item>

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

        <el-form-item label="设置密码" prop="password">
          <el-input
            v-model="form.password"
            type="password"
            autocomplete="new-password"
            placeholder="至少 6 位字符"
            :prefix-icon="Lock"
            show-password
          />
        </el-form-item>

        <el-form-item label="确认密码" prop="confirmPassword">
          <el-input
            v-model="form.confirmPassword"
            type="password"
            autocomplete="new-password"
            placeholder="再次输入密码"
            :prefix-icon="Lock"
            show-password
          />
        </el-form-item>

        <el-form-item label="图形验证码" prop="captchaCode">
          <CaptchaField
            ref="captchaRef"
            v-model="form.captchaCode"
            v-model:captcha-id="form.captchaId"
          />
        </el-form-item>

        <el-button type="primary" class="w-full mt-2" native-type="submit" :loading="submitting">
          注册并开启书架
        </el-button>
      </el-form>

      <div class="mt-6 flex items-center justify-between text-sm muted-text">
        <router-link to="/" class="muted-text no-underline hover:text-[var(--na-brand)]">
          ← 返回主页
        </router-link>
        <span>
          已有账号？
          <router-link
            to="/login"
            class="text-[var(--na-brand)] font-medium no-underline hover:underline"
          >
            返回登录
          </router-link>
        </span>
      </div>
    </div>
  </div>
</template>
