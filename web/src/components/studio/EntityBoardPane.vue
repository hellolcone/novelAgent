<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Edit, Plus, Refresh } from '@element-plus/icons-vue'
import { agentApi } from '@/api/agent'
import type { Entity, EntityType, ForeshadowStatus } from '@/types/agent'
import EntityFormDialog from './EntityFormDialog.vue'
import type { EntityTypeOption } from './EntityFormDialog.vue'

const props = defineProps<{
  novelId: number
}>()

const activeType = ref<EntityType | ''>('')
const onlyOpenForeshadow = ref(false)
const loading = ref(false)
const entities = ref<Entity[]>([])

const dialogVisible = ref(false)
const editingEntity = ref<Entity | null>(null)
let fetchSeq = 0

const ENTITY_TYPE_OPTIONS: EntityTypeOption[] = [
  { label: '伏笔埋点', value: 'foreshadow' },
  { label: '人物状态', value: 'character_state' },
  { label: '人物关系', value: 'relation' },
  { label: '时间线', value: 'timeline' },
  { label: '道具功法', value: 'item' },
  { label: '地点势力', value: 'location' },
]

const typeTabs: Array<{ label: string; value: EntityType | '' }> = [
  { label: '全部', value: '' },
  ...ENTITY_TYPE_OPTIONS,
]

const foreshadowStatusMap: Record<
  ForeshadowStatus,
  { label: string; tagType: 'warning' | 'primary' | 'success' | 'info' }
> = {
  open: { label: '未回收', tagType: 'warning' },
  hinted: { label: '已铺垫', tagType: 'primary' },
  resolved: { label: '已回收', tagType: 'success' },
  abandoned: { label: '已废弃', tagType: 'info' },
}

function typeLabel(type: string): string {
  return ENTITY_TYPE_OPTIONS.find((t) => t.value === type)?.label ?? type
}

function parseJsonObject(raw: string): Record<string, unknown> {
  if (!raw || !raw.trim()) return {}
  try {
    const parsed = JSON.parse(raw) as unknown
    if (typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed)) {
      return parsed as Record<string, unknown>
    }
    return { 内容: parsed }
  } catch {
    return { 备注: raw }
  }
}

function getForeshadowInfo(entity: Entity): {
  status: ForeshadowStatus
  plantedSeq: string
  resolvedSeq: string
  payoffPlan: string
  related: string
} {
  const obj = parseJsonObject(entity.data_json)
  const rawStatus = String(obj.status ?? 'open') as ForeshadowStatus
  const status: ForeshadowStatus = rawStatus in foreshadowStatusMap ? rawStatus : 'open'
  return {
    status,
    plantedSeq: obj.planted_seq ? String(obj.planted_seq) : '',
    resolvedSeq: obj.resolved_seq ? String(obj.resolved_seq) : '',
    payoffPlan: obj.payoff_plan ? String(obj.payoff_plan) : '',
    related: obj.related ? String(obj.related) : '',
  }
}

function getPreviewEntries(raw: string): Array<{ key: string; value: string }> {
  const obj = parseJsonObject(raw)
  return Object.entries(obj).map(([k, v]) => ({
    key: k,
    value: typeof v === 'string' ? v : JSON.stringify(v),
  }))
}

interface EntityCardView {
  entity: Entity
  foreshadow: {
    status: ForeshadowStatus
    plantedSeq: string
    resolvedSeq: string
    payoffPlan: string
    related: string
  } | null
  previewEntries: Array<{ key: string; value: string }>
}

const visibleEntityCards = computed<EntityCardView[]>(() => {
  const cards: EntityCardView[] = []
  for (const ent of entities.value) {
    if (ent.type === 'foreshadow') {
      const info = getForeshadowInfo(ent)
      if (onlyOpenForeshadow.value && info.status !== 'open' && info.status !== 'hinted') {
        continue
      }
      cards.push({ entity: ent, foreshadow: info, previewEntries: [] })
    } else {
      if (onlyOpenForeshadow.value) continue
      cards.push({
        entity: ent,
        foreshadow: null,
        previewEntries: getPreviewEntries(ent.data_json),
      })
    }
  }
  return cards
})

function openCreate(): void {
  editingEntity.value = null
  dialogVisible.value = true
}

function openEdit(entity: Entity): void {
  editingEntity.value = entity
  dialogVisible.value = true
}

function handleEntitySaved(saved: Entity, isEdit: boolean): void {
  if (isEdit) {
    const idx = entities.value.findIndex((item) => item.id === saved.id)
    if (idx !== -1) entities.value[idx] = saved
  } else if (!activeType.value || activeType.value === saved.type) {
    entities.value.unshift(saved)
  }
}

async function fetchEntities(): Promise<void> {
  if (!props.novelId) return
  const reqSeq = ++fetchSeq
  const targetNovelId = props.novelId
  const targetType = activeType.value
  loading.value = true
  try {
    const resp = await agentApi.listEntities(targetNovelId, { type: targetType })
    if (reqSeq !== fetchSeq || props.novelId !== targetNovelId || activeType.value !== targetType) {
      return
    }
    entities.value = resp.entities ?? []
  } catch {
    if (reqSeq === fetchSeq) {
      entities.value = []
    }
  } finally {
    if (reqSeq === fetchSeq) {
      loading.value = false
    }
  }
}

async function handleDelete(entity: Entity): Promise<void> {
  const targetNovelId = props.novelId
  try {
    await ElMessageBox.confirm(`确定删除记忆实体「${entity.name}」吗？`, '删除确认', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
    await agentApi.deleteEntity(targetNovelId, entity.id)
    entities.value = entities.value.filter((item) => item.id !== entity.id)
    ElMessage.success('已删除')
  } catch {
    // Cancelled
  }
}

watch([() => props.novelId, activeType], () => {
  if (activeType.value && activeType.value !== 'foreshadow') {
    onlyOpenForeshadow.value = false
  }
  void fetchEntities()
})

onMounted(() => {
  void fetchEntities()
})
</script>

<template>
  <div class="flex flex-col gap-2.5">
    <!-- Top Controls -->
    <div class="flex items-center justify-between gap-2">
      <el-button type="primary" size="small" plain :icon="Plus" @click="openCreate">
        新增伏笔 / 实体
      </el-button>

      <div class="flex items-center gap-1.5">
        <el-checkbox
          v-if="activeType === '' || activeType === 'foreshadow'"
          v-model="onlyOpenForeshadow"
          size="small"
        >
          仅看未回收伏笔
        </el-checkbox>
        <el-button
          size="small"
          text
          :icon="Refresh"
          :loading="loading"
          aria-label="刷新记忆实体"
          @click="fetchEntities"
        />
      </div>
    </div>

    <!-- 6-Category Filter Tabs -->
    <div class="flex flex-wrap items-center gap-1.5">
      <button
        v-for="tab in typeTabs"
        :key="tab.value || 'all'"
        type="button"
        class="na-filter-pill na-filter-pill--sm"
        :class="{ 'is-active': activeType === tab.value }"
        :aria-pressed="activeType === tab.value"
        @click="activeType = tab.value"
      >
        {{ tab.label }}
      </button>
    </div>

    <div v-if="loading" class="py-4">
      <el-skeleton :rows="3" animated />
    </div>

    <div v-else-if="visibleEntityCards.length === 0" class="py-6 text-center text-xs muted-text">
      暂无记录，可点击上方「新增伏笔 / 实体」手动建档，或在章节完成后一键沉淀记忆
    </div>

    <!-- Entity Cards -->
    <div v-else class="flex flex-col gap-2">
      <div
        v-for="card in visibleEntityCards"
        :key="card.entity.id"
        class="p-2.5 rounded-lg bg-[var(--na-bg-subtle)] border border-solid border-[var(--na-border)] flex flex-col gap-1.5"
      >
        <div class="flex items-center justify-between gap-2">
          <div class="flex items-center gap-1.5 min-w-0">
            <el-tag size="small" effect="plain">{{ typeLabel(card.entity.type) }}</el-tag>
            <span class="font-semibold text-xs truncate">{{ card.entity.name }}</span>
            <el-tag
              v-if="card.foreshadow"
              :type="foreshadowStatusMap[card.foreshadow.status].tagType"
              size="small"
              effect="light"
              round
            >
              {{ foreshadowStatusMap[card.foreshadow.status].label }}
            </el-tag>
          </div>
          <div class="flex items-center gap-0.5 shrink-0">
            <el-button
              size="small"
              text
              :icon="Edit"
              aria-label="编辑实体"
              @click="openEdit(card.entity)"
            />
            <el-button
              size="small"
              text
              type="danger"
              :icon="Delete"
              aria-label="删除实体"
              @click="handleDelete(card.entity)"
            />
          </div>
        </div>

        <!-- Structured Foreshadowing Card Body -->
        <div
          v-if="card.foreshadow"
          class="flex flex-col gap-1 text-[11px] text-[var(--na-text-secondary)]"
        >
          <div
            v-if="card.foreshadow.plantedSeq || card.foreshadow.resolvedSeq"
            class="flex gap-3 muted-text"
          >
            <span v-if="card.foreshadow.plantedSeq"
              >埋下：第 {{ card.foreshadow.plantedSeq }} 章</span
            >
            <span v-if="card.foreshadow.resolvedSeq"
              >回收：第 {{ card.foreshadow.resolvedSeq }} 章</span
            >
          </div>
          <div v-if="card.foreshadow.payoffPlan" class="leading-relaxed">
            预期回收：{{ card.foreshadow.payoffPlan }}
          </div>
          <div v-if="card.foreshadow.related" class="muted-text">
            关联：{{ card.foreshadow.related }}
          </div>
        </div>

        <!-- Structured Key-Value Body for Other Entity Types -->
        <div v-else class="flex flex-wrap gap-1.5">
          <span
            v-for="row in card.previewEntries"
            :key="row.key"
            class="px-2 py-0.5 rounded bg-[var(--na-bg-elevated)] border border-solid border-[var(--na-border)] text-[11px] text-[var(--na-text-secondary)]"
          >
            <strong class="text-[var(--na-text-primary)]">{{ row.key }}：</strong>{{ row.value }}
          </span>
        </div>
      </div>
    </div>

    <EntityFormDialog
      v-model="dialogVisible"
      :novel-id="novelId"
      :entity="editingEntity"
      :default-type="activeType || 'foreshadow'"
      :type-options="ENTITY_TYPE_OPTIONS"
      @saved="handleEntitySaved"
    />
  </div>
</template>
