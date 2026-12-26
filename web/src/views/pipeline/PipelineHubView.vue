<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'

defineOptions({ name: 'PipelineHubView' })
import { ElMessage, ElMessageBox } from 'element-plus'
import { Check, Delete, Edit, Plus } from '@element-plus/icons-vue'
import PipelinePresetDialog from '@/components/pipeline/PipelinePresetDialog.vue'
import PipelineStageDialog from '@/components/pipeline/PipelineStageDialog.vue'
import { useAgentRunStore } from '@/stores/agentRun'
import { usePipelineStore } from '@/stores/pipeline'
import type { PipelineNode, PipelinePreset } from '@/types/pipeline'

const router = useRouter()
const pipelineStore = usePipelineStore()
const agentStore = useAgentRunStore()

const activeNodeKey = ref<string>('planner')
const previewPresetId = ref<number>(0)
const settingDefaultId = ref<number>(0)

// Current active node metadata
const activeNode = computed<PipelineNode | null>(
  () =>
    pipelineStore.nodes.find((n) => n.key === activeNodeKey.value) ??
    pipelineStore.nodes[0] ??
    null,
)

const activePreviewPreset = computed<PipelinePreset | null>(
  () => pipelineStore.presets.find((p) => p.id === previewPresetId.value) ?? null,
)

// ==================== Node Prompt & Model Config ====================
const savingNode = ref(false)
const deletingNode = ref(false)
const nodeForm = reactive({
  key: '',
  name: '',
  short_desc: '',
  model: '',
  system_prompt: '',
})
const lastSyncedNode = reactive({
  key: '',
  name: '',
  short_desc: '',
  model: '',
  system_prompt: '',
})

const isNodeDirty = computed(
  () =>
    nodeForm.key === lastSyncedNode.key &&
    (nodeForm.name !== lastSyncedNode.name ||
      nodeForm.short_desc !== lastSyncedNode.short_desc ||
      nodeForm.model !== lastSyncedNode.model ||
      nodeForm.system_prompt !== lastSyncedNode.system_prompt),
)

function syncNodeForm(node: PipelineNode | null): void {
  if (!node) {
    Object.assign(nodeForm, { key: '', name: '', short_desc: '', model: '', system_prompt: '' })
    Object.assign(lastSyncedNode, { key: '', name: '', short_desc: '', model: '', system_prompt: '' })
    return
  }
  const next = {
    key: node.key,
    name: node.name,
    short_desc: node.short_desc || '',
    model: node.model || '',
    system_prompt: node.system_prompt || '',
  }
  Object.assign(nodeForm, next)
  Object.assign(lastSyncedNode, next)
}

watch(
  [() => activeNode.value?.key, () => pipelineStore.nodes],
  ([nextKey], prev) => {
    if (savingNode.value) return
    if (nextKey && activeNodeKey.value !== nextKey) {
      activeNodeKey.value = nextKey
    }
    const nodeChanged = nextKey !== prev?.[0]
    if (nodeChanged || !isNodeDirty.value) {
      syncNodeForm(activeNode.value)
    }
  },
  { immediate: true },
)

async function handleSaveNode(): Promise<void> {
  if (savingNode.value || !activeNode.value) return
  const trimmedName = nodeForm.name.trim()
  const trimmedDesc = nodeForm.short_desc.trim()
  const trimmedModel = nodeForm.model.trim()
  const trimmedPrompt = nodeForm.system_prompt.trim()
  if (!trimmedName || !trimmedPrompt) {
    ElMessage.warning('节点名称和 System Prompt 不能为空')
    return
  }
  savingNode.value = true
  try {
    const saved = await pipelineStore.upsertNode({
      key: activeNode.value.key,
      name: trimmedName,
      en_name: activeNode.value.en_name,
      short_desc: trimmedDesc,
      model: trimmedModel,
      system_prompt: trimmedPrompt,
      sort_order: activeNode.value.sort_order,
    })
    Object.assign(lastSyncedNode, {
      key: saved.key,
      name: saved.name,
      short_desc: saved.short_desc || '',
      model: saved.model || '',
      system_prompt: saved.system_prompt,
    })
    Object.assign(nodeForm, lastSyncedNode)
    ElMessage.success(`「${saved.name}」节点配置已保存`)
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    savingNode.value = false
  }
}

// ==================== Custom Node Dialog ====================
const stageDialogVisible = ref(false)

function openCreateNode(): void {
  stageDialogVisible.value = true
}

function handleNodeCreated(nodeKey: string): void {
  activeNodeKey.value = nodeKey
}

async function handleRemoveCustomNode(): Promise<void> {
  if (!activeNode.value || activeNode.value.builtin || deletingNode.value) return
  try {
    await ElMessageBox.confirm(
      `确定删除自定义节点「${activeNode.value.name}」吗？删除后将从数据库移除且不再出现在管道节点列表中。`,
      '删除自定义节点',
      {
        type: 'warning',
        confirmButtonText: '确认删除',
        cancelButtonText: '取消',
        confirmButtonClass: 'el-button--danger',
      },
    )
  } catch {
    return
  }

  deletingNode.value = true
  try {
    await pipelineStore.deleteNode(activeNode.value.key)
    activeNodeKey.value = pipelineStore.nodes[0]?.key ?? 'planner'
    ElMessage.success('已删除自定义节点')
  } catch {
    // Handled by interceptor
  } finally {
    deletingNode.value = false
  }
}

// ==================== Custom Pipeline Preset Dialog ====================
const presetDialogVisible = ref(false)
const editingPreset = ref<PipelinePreset | null>(null)

function openCreatePreset(): void {
  editingPreset.value = null
  presetDialogVisible.value = true
}

function openEditPreset(preset: PipelinePreset): void {
  editingPreset.value = preset
  presetDialogVisible.value = true
}

function togglePreviewPreset(presetId: number): void {
  previewPresetId.value = previewPresetId.value === presetId ? 0 : presetId
}

function handlePresetSaved(presetId: number): void {
  previewPresetId.value = presetId
}

async function applyPresetAsDefault(preset: PipelinePreset): Promise<void> {
  if (settingDefaultId.value) return
  settingDefaultId.value = preset.id
  try {
    await pipelineStore.setDefaultPreset(preset.id)
    ElMessage.success(`已将「${preset.name}」设为默认写作管道`)
  } catch {
    // Handled by interceptor
  } finally {
    settingDefaultId.value = 0
  }
}

function usePresetInStudio(preset: PipelinePreset): void {
  agentStore.mode = preset.mode
  agentStore.selectedRoleKeys = [...preset.node_keys]
  ElMessage.success(`已载入「${preset.name}」，请选择作品进入工作台`)
  void router.push('/workspace/novels')
}

async function handleDeletePreset(preset: PipelinePreset): Promise<void> {
  try {
    await ElMessageBox.confirm(`确定删除管道方案「${preset.name}」吗？`, '删除管道', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
  } catch {
    return
  }
  try {
    await pipelineStore.deletePreset(preset.id)
    if (previewPresetId.value === preset.id) {
      previewPresetId.value = 0
    }
    ElMessage.success('已删除管道方案')
  } catch {
    // Handled by interceptor
  }
}

let isFirstActivation = true

onMounted(() => {
  void pipelineStore.fetchAll(false, true).catch(() => null)
})

onActivated(() => {
  if (isFirstActivation) {
    isFirstActivation = false
    return
  }
  if (!pipelineStore.loaded) {
    void pipelineStore.fetchAll(false, true).catch(() => null)
  }
})
</script>

<template>
  <div class="w-full h-full overflow-y-auto na-scroller px-5 md:px-8 pt-7 md:pt-9 pb-12">
    <div class="na-container flex flex-col gap-6">
      <!-- ==================== PAGE HEADER ==================== -->
      <div class="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div>
          <h1 class="text-xl 2xl:text-2xl font-semibold m-0">创作管道中心</h1>
          <p class="text-sm muted-text m-0 mt-1">
            按小说创作流水线的每个节点配置专属提示词与指定模型，并自由组合常用写作管道
          </p>
        </div>

        <div class="flex items-center gap-2.5 shrink-0">
          <el-button type="primary" :icon="Plus" @click="openCreatePreset">
            新建自定义管道
          </el-button>
        </div>
      </div>

      <!-- ==================== SECTION A: CUSTOM PIPELINE PRESETS ==================== -->
      <section class="surface-card p-5 flex flex-col gap-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex flex-wrap items-baseline gap-2.5">
            <span class="text-base font-semibold text-[var(--na-text-primary)]"
              >常用写作管道方案</span
            >
            <span class="text-sm muted-text">点击预览链路，可在写作工作台一键选用</span>
          </div>
          <el-button v-if="previewPresetId" size="small" text @click="previewPresetId = 0">
            取消高亮
          </el-button>
        </div>

        <div
          v-if="pipelineStore.loading && pipelineStore.presets.length === 0"
          class="py-8 text-center text-sm muted-text"
        >
          正在加载写作管道方案...
        </div>

        <div v-else class="grid grid-cols-1 md:grid-cols-2 2xl:grid-cols-4 gap-4">
          <div
            v-for="preset in pipelineStore.presets"
            :key="preset.id"
            role="button"
            tabindex="0"
            :aria-pressed="previewPresetId === preset.id"
            class="p-4 rounded-xl border border-solid cursor-pointer transition-colors flex flex-col justify-between gap-3 focus-visible:outline-2 focus-visible:outline-[var(--na-brand)]"
            :class="
              previewPresetId === preset.id
                ? 'border-[var(--na-brand)] bg-[var(--na-brand-soft)]/75 shadow-sm'
                : preset.is_default
                  ? 'border-[var(--na-brand)]/70 bg-[var(--na-brand-soft)]/35 hover:border-[var(--na-brand)]'
                  : 'border-[var(--na-border)] bg-[var(--na-bg-subtle)]/60 hover:border-[var(--na-brand)]'
            "
            @click="togglePreviewPreset(preset.id)"
            @keydown.enter.self="togglePreviewPreset(preset.id)"
            @keydown.space.prevent.self="togglePreviewPreset(preset.id)"
          >
            <div>
              <div class="flex items-center justify-between gap-2">
                <div class="flex items-center gap-2 min-w-0">
                  <span class="text-base font-semibold truncate">{{ preset.name }}</span>
                  <span
                    v-if="preset.is_default"
                    class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-xs font-medium bg-[var(--na-brand)] text-[#fffdf7] shrink-0"
                  >
                    <el-icon :size="12"><Check /></el-icon>
                    <span>默认</span>
                  </span>
                </div>
                <div class="flex items-center gap-0.5 shrink-0" @click.stop>
                  <el-button
                    text
                    size="small"
                    :icon="Edit"
                    aria-label="编辑管道方案"
                    @click="openEditPreset(preset)"
                  />
                  <el-button
                    v-if="!preset.builtin"
                    text
                    size="small"
                    type="danger"
                    :icon="Delete"
                    aria-label="删除管道方案"
                    @click="handleDeletePreset(preset)"
                  />
                </div>
              </div>
              <p class="m-0 mt-1.5 text-sm muted-text line-clamp-2 leading-relaxed">
                {{ preset.description }}
              </p>

              <!-- Pipeline Flow Pills -->
              <div class="flex flex-wrap items-center gap-1.5 mt-3">
                <template v-for="(nk, i) in preset.node_keys" :key="`${preset.id}-${nk}-${i}`">
                  <span
                    class="px-2.5 py-0.5 rounded-md text-xs bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)] text-[var(--na-text-primary)]"
                  >
                    {{ pipelineStore.getNodeName(nk) }}
                  </span>
                  <span v-if="i < preset.node_keys.length - 1" class="text-xs muted-text">→</span>
                </template>
              </div>
            </div>

            <div
              class="flex items-center justify-between pt-2.5 border-0 border-t border-solid border-[var(--na-border)]/60"
              @click.stop
            >
              <span
                v-if="preset.is_default"
                class="inline-flex items-center gap-1 text-sm font-semibold text-[var(--na-brand)]"
              >
                <el-icon><Check /></el-icon>
                <span>当前默认</span>
              </span>
              <el-button
                v-else
                link
                type="primary"
                :loading="settingDefaultId === preset.id"
                @click="applyPresetAsDefault(preset)"
              >
                设为默认
              </el-button>
              <el-button size="small" plain type="primary" @click="usePresetInStudio(preset)">
                去写作使用
              </el-button>
            </div>
          </div>
        </div>
      </section>

      <!-- ==================== SECTION B: HORIZONTAL PIPELINE NODE BAR ==================== -->
      <section class="surface-card p-4">
        <div class="flex items-center gap-2.5 overflow-x-auto na-scroller pb-1">
          <template v-for="(node, idx) in pipelineStore.nodes" :key="node.key">
            <button
              type="button"
              class="px-4 py-2.5 rounded-xl border border-solid cursor-pointer transition-colors flex items-center gap-2.5 shrink-0 text-left"
              :class="
                activeNode?.key === node.key
                  ? 'border-[var(--na-brand)] bg-[var(--na-brand-soft)] text-[var(--na-text-primary)] shadow-xs'
                  : activePreviewPreset?.node_keys.includes(node.key)
                    ? 'border-[var(--na-brand)]/60 bg-[var(--na-brand-soft)]/55 text-[var(--na-text-primary)]'
                    : 'border-[var(--na-border)] bg-[var(--na-bg-elevated)] text-[var(--na-text-secondary)] hover:border-[var(--na-brand)]'
              "
              @click="activeNodeKey = node.key"
            >
              <span
                class="w-6 h-6 rounded-full text-xs flex items-center justify-center shrink-0"
                :class="
                  activeNode?.key === node.key
                    ? 'bg-[var(--na-brand)] text-[#fffdf7] font-semibold'
                    : 'bg-[var(--na-bg-subtle)] text-[var(--na-text-secondary)]'
                "
              >
                {{ idx + 1 }}
              </span>
              <div class="min-w-0">
                <div
                  class="text-sm flex items-center gap-1.5"
                  :class="activeNode?.key === node.key ? 'font-semibold' : ''"
                >
                  <span>{{ node.name }}</span>
                </div>
                <div class="text-xs muted-text">{{ node.en_name || node.key }}</div>
              </div>
            </button>

            <span
              v-if="idx < pipelineStore.nodes.length - 1"
              class="muted-text text-sm shrink-0"
            >
              →
            </span>
          </template>

          <button
            type="button"
            class="ml-1 px-4 py-2.5 rounded-xl border border-dashed border-[var(--na-border)] bg-transparent hover:border-[var(--na-brand)] hover:text-[var(--na-brand)] cursor-pointer text-sm muted-text flex items-center gap-1 shrink-0 transition-colors"
            @click="openCreateNode"
          >
            <el-icon><Plus /></el-icon>
            <span>自定义节点</span>
          </button>
        </div>
      </section>

      <!-- ==================== SECTION C: ACTIVE NODE PROMPT & MODEL CONFIG ==================== -->
      <section v-if="activeNode" class="surface-card p-6 flex flex-col gap-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 class="text-lg font-semibold m-0">
              「{{ activeNode.name }}」节点与 Prompt 配置
            </h2>
            <p class="text-sm muted-text m-0 mt-1">
              {{ activeNode.short_desc || '配置该流水线节点在协同写作时的系统提示词与专属模型' }}
            </p>
          </div>

          <el-tag :type="activeNode.builtin ? 'info' : 'warning'" effect="plain" round>
            {{ activeNode.builtin ? '内置标准节点' : '自定义节点' }}
          </el-tag>
        </div>

        <el-form label-position="top">
          <div class="grid grid-cols-1 md:grid-cols-3 gap-4">
            <el-form-item label="节点标识 (Key)">
              <div
                class="h-8 px-3 rounded-lg bg-[var(--na-bg-subtle)]/70 border border-solid border-[var(--na-border)]/70 flex items-center text-sm font-mono text-[var(--na-text-secondary)] w-full"
              >
                {{ nodeForm.key || '—' }}
              </div>
            </el-form-item>

            <el-form-item label="节点显示名称" required>
              <el-input v-model="nodeForm.name" placeholder="节点名称" maxlength="100" />
            </el-form-item>

            <el-form-item label="指定模型（留空跟随系统默认模型）">
              <el-input
                v-model="nodeForm.model"
                placeholder="如：gpt-4o / deepseek-chat"
                maxlength="100"
                clearable
              />
            </el-form-item>
          </div>

          <el-form-item label="节点职责简介">
            <el-input
              v-model="nodeForm.short_desc"
              placeholder="简述该节点在创作流水线中负责的环节..."
              maxlength="255"
              clearable
            />
          </el-form-item>

          <el-form-item label="系统提示词 (System Prompt)" required>
            <el-input
              v-model="nodeForm.system_prompt"
              type="textarea"
              :rows="10"
              placeholder="定义该节点的职责边界、写作偏好与输出规范..."
            />
          </el-form-item>

          <div class="flex items-center justify-between pt-1">
            <el-button
              v-if="!activeNode.builtin"
              type="danger"
              plain
              size="small"
              :loading="deletingNode"
              @click="handleRemoveCustomNode"
            >
              删除此自定义节点
            </el-button>
            <span v-else class="text-sm muted-text">内置标准节点（可自定义覆盖提示词与模型）</span>

            <el-button
              type="primary"
              :icon="Check"
              :loading="savingNode"
              @click="handleSaveNode"
            >
              保存节点配置
            </el-button>
          </div>
        </el-form>
      </section>
    </div>

    <PipelineStageDialog v-model="stageDialogVisible" @created="handleNodeCreated" />

    <PipelinePresetDialog
      v-model="presetDialogVisible"
      :preset="editingPreset"
      @saved="handlePresetSaved"
    />
  </div>
</template>
