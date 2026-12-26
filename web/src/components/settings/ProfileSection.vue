<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import type { FormInstance, FormRules } from 'element-plus'
import { ElMessage } from 'element-plus'
import { Key, Refresh, SwitchButton, UserFilled } from '@element-plus/icons-vue'
import SettingItem from '@/components/settings/SettingItem.vue'
import { useAuthStore } from '@/stores/auth'
import { formatUnixTime } from '@/utils/format'

const router = useRouter()
const auth = useAuthStore()

const username = ref(auth.user?.username ?? '')
const savingName = ref(false)

const pwdVisible = ref(false)
const pwdSaving = ref(false)
const pwdFormRef = ref<FormInstance>()
const pwdForm = reactive({ oldPassword: '', newPassword: '', confirm: '' })

const pwdRules: FormRules<typeof pwdForm> = {
  oldPassword: [{ required: true, message: '请输入当前密码', trigger: 'blur' }],
  newPassword: [
    { required: true, message: '请输入新密码', trigger: 'blur' },
    { min: 6, max: 64, message: '密码长度需在 6 ~ 64 位之间', trigger: 'blur' },
  ],
  confirm: [
    { required: true, message: '请再次输入新密码', trigger: 'blur' },
    {
      validator: (_rule, value: string, callback) => {
        callback(value === pwdForm.newPassword ? undefined : new Error('两次输入的新密码不一致'))
      },
      trigger: 'blur',
    },
  ],
}

watch(
  () => auth.user?.username,
  (name) => {
    username.value = name ?? ''
  },
)

const nameChanged = computed(() => username.value.trim() !== (auth.user?.username ?? ''))

async function handleRefresh(): Promise<void> {
  const profile = await auth.fetchMe(false)
  if (profile) ElMessage.success('已同步最新账号信息')
}

async function handleSaveName(): Promise<void> {
  if (savingName.value) return
  const name = username.value.trim()
  if (!name) {
    ElMessage.warning('笔名不能为空')
    return
  }
  savingName.value = true
  try {
    await auth.updateUsername(name)
    ElMessage.success('笔名已更新')
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    savingName.value = false
  }
}

function openPwdDialog(): void {
  pwdForm.oldPassword = ''
  pwdForm.newPassword = ''
  pwdForm.confirm = ''
  pwdVisible.value = true
}

async function handleChangePassword(): Promise<void> {
  if (!pwdFormRef.value || pwdSaving.value) return
  const valid = await pwdFormRef.value.validate().catch(() => false)
  if (!valid) return
  pwdSaving.value = true
  try {
    await auth.changePassword({
      old_password: pwdForm.oldPassword,
      new_password: pwdForm.newPassword,
    })
    ElMessage.success('密码已修改')
    pwdVisible.value = false
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    pwdSaving.value = false
  }
}

function handleNameKeydown(e: Event | KeyboardEvent): void {
  if ('isComposing' in e && (e.isComposing || e.keyCode === 229)) return
  void handleSaveName()
}

function handlePasswordKeydown(e: Event | KeyboardEvent): void {
  if ('isComposing' in e && (e.isComposing || e.keyCode === 229)) return
  void handleChangePassword()
}

async function handleLogout(): Promise<void> {
  await auth.logout()
  await router.replace('/')
}

onMounted(() => {
  void auth.fetchMe(true)
})
</script>

<template>
  <div>
    <div
      class="flex items-center gap-4 pb-6 mb-2 border-0 border-b border-solid border-[var(--na-border)]/60"
    >
      <el-avatar :size="64" :icon="UserFilled" class="!bg-[var(--na-brand)]" />
      <div class="min-w-0">
        <div class="text-xl font-semibold truncate">{{ auth.displayName }}</div>
        <div class="text-sm muted-text truncate">{{ auth.user?.email }}</div>
      </div>
      <el-button
        class="ml-auto"
        :icon="Refresh"
        :loading="auth.loadingProfile"
        @click="handleRefresh"
      >
        同步账号信息
      </el-button>
    </div>

    <SettingItem label="用户 ID" desc="账号在系统中的唯一标识">
      <span class="font-mono text-sm">{{ auth.user?.id ?? '—' }}</span>
    </SettingItem>

    <SettingItem label="登录邮箱" desc="用于登录，不可修改">
      <span class="text-sm">{{ auth.user?.email || '—' }}</span>
    </SettingItem>

    <SettingItem label="创作者笔名" desc="显示在顶栏和书架中的名字">
      <div class="flex items-center gap-3">
        <el-input
          v-model="username"
          maxlength="32"
          show-word-limit
          placeholder="输入你的笔名"
          @keydown.enter="handleNameKeydown"
        />
        <el-button
          type="primary"
          :disabled="!nameChanged"
          :loading="savingName"
          @click="handleSaveName"
        >
          保存
        </el-button>
      </div>
    </SettingItem>

    <SettingItem label="登录密码" desc="定期修改密码有助于保护作品安全">
      <el-button :icon="Key" @click="openPwdDialog">修改密码</el-button>
    </SettingItem>

    <SettingItem label="注册时间">
      <span class="text-sm">{{ formatUnixTime(auth.user?.created_at, 'full') }}</span>
    </SettingItem>

    <div class="pt-5">
      <el-button type="danger" plain :icon="SwitchButton" @click="handleLogout">退出登录</el-button>
    </div>

    <el-dialog v-model="pwdVisible" title="修改登录密码" width="min(440px, 92vw)" destroy-on-close>
      <el-form ref="pwdFormRef" :model="pwdForm" :rules="pwdRules" label-position="top">
        <el-form-item label="当前密码" prop="oldPassword">
          <el-input
            v-model="pwdForm.oldPassword"
            type="password"
            show-password
            autocomplete="current-password"
          />
        </el-form-item>
        <el-form-item label="新密码" prop="newPassword">
          <el-input
            v-model="pwdForm.newPassword"
            type="password"
            show-password
            autocomplete="new-password"
          />
        </el-form-item>
        <el-form-item label="确认新密码" prop="confirm">
          <el-input
            v-model="pwdForm.confirm"
            type="password"
            show-password
            autocomplete="new-password"
            @keydown.enter="handlePasswordKeydown"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pwdVisible = false">取消</el-button>
        <el-button type="primary" :loading="pwdSaving" @click="handleChangePassword"
          >确认修改</el-button
        >
      </template>
    </el-dialog>
  </div>
</template>
