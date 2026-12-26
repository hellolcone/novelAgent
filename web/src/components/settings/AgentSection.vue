<script setup lang="ts">
import { computed, onMounted, watch } from 'vue'
import SettingItem from '@/components/settings/SettingItem.vue'
import { useSettingsStore } from '@/stores/settings'
import { useAgentRunStore } from '@/stores/agentRun'
import { usePipelineStore } from '@/stores/pipeline'

const store = useSettingsStore()
const agentRunStore = useAgentRunStore()
const pipelineStore = usePipelineStore()

const roleOptions = computed(() =>
  pipelineStore.nodes.map((n) => ({
    key: n.key,
    label: `${n.name} (${n.key})`,
  })),
)

onMounted(() => {
  void pipelineStore.fetchAll(false, true).catch(() => null)
})

watch(
  () => store.settings.agent.defaultMode,
  (mode) => {
    if (!agentRunStore.isRunning) {
      agentRunStore.mode = mode
    }
  },
)

watch(
  () => store.settings.agent.defaultRoleKeys,
  (keys) => {
    if (!agentRunStore.isRunning) {
      agentRunStore.selectedRoleKeys = [...keys]
    }
  },
  { deep: true },
)
</script>

<template>
  <div>
    <el-alert
      type="info"
      show-icon
      :closable="false"
      class="mb-2"
      title="这里设置工作台的默认值，每次打开工作台时作为起点，进入后仍可临时修改。"
    />

    <SettingItem label="默认编排模式" desc="流水线按固定顺序协作；动态路由由 Supervisor 决定下一步">
      <el-radio-group v-model="store.settings.agent.defaultMode">
        <el-radio-button value="pipeline">流水线 Pipeline</el-radio-button>
        <el-radio-button value="supervisor">动态路由 Supervisor</el-radio-button>
      </el-radio-group>
    </SettingItem>

    <SettingItem label="默认执行节点" desc="留空则使用后端默认编排链">
      <el-select
        v-model="store.settings.agent.defaultRoleKeys"
        multiple
        clearable
        collapse-tags
        collapse-tags-tooltip
        placeholder="留空 = 后端默认"
        class="w-full"
      >
        <el-option v-for="r in roleOptions" :key="r.key" :label="r.label" :value="r.key" />
      </el-select>
    </SettingItem>

    <SettingItem label="记忆召回条数 (Top-K)" desc="语义记忆检索面板的默认召回数量">
      <el-input-number
        v-model="store.settings.agent.memoryTopK"
        :min="1"
        :max="20"
        controls-position="right"
      />
    </SettingItem>
  </div>
</template>
