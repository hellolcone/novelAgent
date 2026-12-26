<script setup lang="ts">
import { computed } from 'vue'
import { RouterView, useRoute } from 'vue-router'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import LandingHeader from '@/components/layout/LandingHeader.vue'
import { useThemeStore } from '@/stores/theme'
import { useSettingsStore } from '@/stores/settings'

const route = useRoute()
useThemeStore()
useSettingsStore()

const showLandingHeader = computed(() => Boolean(route.meta.landingHeader))
</script>

<template>
  <el-config-provider :locale="zhCn">
    <div class="w-full h-full flex flex-col overflow-hidden text-[var(--na-text-primary)]">
      <LandingHeader v-if="showLandingHeader" />
      <component
        :is="showLandingHeader ? 'main' : 'div'"
        class="flex-1 min-h-0 overflow-hidden flex flex-col"
      >
        <RouterView />
      </component>
    </div>
  </el-config-provider>
</template>
