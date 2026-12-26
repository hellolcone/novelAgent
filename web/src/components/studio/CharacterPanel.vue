<script setup lang="ts">
import { computed, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Edit, Plus, User } from '@element-plus/icons-vue'
import { useStudioStore } from '@/stores/studio'
import type { Character, CharacterTier } from '@/types/novel'
import CharacterFormDialog from './CharacterFormDialog.vue'
import type { CharacterTierOption } from './CharacterFormDialog.vue'

const studio = useStudioStore()

const activeTierFilter = ref<CharacterTier | ''>('')
const dialogVisible = ref(false)
const editingCharacter = ref<Character | null>(null)

const tierOptions: CharacterTierOption[] = [
  { value: 'protagonist', label: '主角', tagType: 'warning' },
  { value: 'core', label: '核心配角', tagType: 'primary' },
  { value: 'antagonist', label: '核心反派', tagType: 'danger' },
  { value: 'supporting', label: '功能配角', tagType: 'info' },
]

function getTierMeta(tier?: string): CharacterTierOption {
  return tierOptions.find((t) => t.value === tier) ?? tierOptions[1]!
}

function formatStateEntries(rawJson: string): Array<{ key: string; value: string }> {
  if (!rawJson || !rawJson.trim()) return []
  try {
    const parsed = JSON.parse(rawJson) as unknown
    if (typeof parsed === 'object' && parsed !== null && !Array.isArray(parsed)) {
      return Object.entries(parsed as Record<string, unknown>).map(([k, v]) => ({
        key: k,
        value: typeof v === 'string' ? v : JSON.stringify(v),
      }))
    }
    return [{ key: '状态', value: JSON.stringify(parsed) }]
  } catch {
    return [{ key: '状态备注', value: rawJson }]
  }
}

const characterCards = computed(() => {
  const list = activeTierFilter.value
    ? studio.characters.filter((c) => (c.tier || 'core') === activeTierFilter.value)
    : studio.characters
  return list.map((char) => ({
    char,
    tierMeta: getTierMeta(char.tier),
    stateEntries: formatStateEntries(char.state_json),
  }))
})

function openCreate(): void {
  editingCharacter.value = null
  dialogVisible.value = true
}

function openEdit(char: Character): void {
  editingCharacter.value = char
  dialogVisible.value = true
}

async function handleDelete(char: Character): Promise<void> {
  try {
    await ElMessageBox.confirm(`确定删除角色「${char.name}」吗？`, '删除人物卡', {
      type: 'warning',
      confirmButtonText: '删除',
      cancelButtonText: '取消',
    })
    await studio.removeCharacter(char.id)
    ElMessage.success('已删除人物卡')
  } catch {
    // Cancelled
  }
}
</script>

<template>
  <div class="h-full flex flex-col overflow-hidden">
    <div
      class="px-3 py-2.5 flex items-center justify-between border-0 border-b border-solid border-[var(--na-border)]/60 shrink-0"
    >
      <span class="text-xs muted-text">共 {{ studio.characters.length }} 位角色</span>
      <el-button type="primary" link size="small" :icon="Plus" @click="openCreate">
        新增角色
      </el-button>
    </div>

    <!-- Tier Filter Pills -->
    <div
      class="px-2.5 py-2 flex flex-wrap items-center gap-1.5 border-0 border-b border-solid border-[var(--na-border)]/60 shrink-0"
    >
      <button
        type="button"
        class="na-filter-pill na-filter-pill--sm"
        :class="{ 'is-active': !activeTierFilter }"
        :aria-pressed="!activeTierFilter"
        @click="activeTierFilter = ''"
      >
        全部
      </button>
      <button
        v-for="t in tierOptions"
        :key="t.value"
        type="button"
        class="na-filter-pill na-filter-pill--sm"
        :class="{ 'is-active': activeTierFilter === t.value }"
        :aria-pressed="activeTierFilter === t.value"
        @click="activeTierFilter = activeTierFilter === t.value ? '' : t.value"
      >
        {{ t.label }}
      </button>
    </div>

    <div
      class="flex-1 min-h-0 overflow-y-auto na-scroller p-2.5 flex flex-col gap-2.5"
      style="overscroll-behavior: contain"
    >
      <div
        v-if="characterCards.length === 0"
        class="py-12 px-4 text-center text-xs muted-text flex flex-col items-center gap-3"
      >
        <el-icon :size="28"><User /></el-icon>
        <span>
          {{
            activeTierFilter ? '该定位下暂无角色' : '建议为主角、核心配角与反派建卡，龙套无需入库'
          }}
        </span>
        <el-button size="small" type="primary" plain round @click="openCreate"
          >新增人物卡</el-button
        >
      </div>

      <div
        v-for="card in characterCards"
        :key="card.char.id"
        class="p-3 rounded-xl bg-[var(--na-bg-subtle)] border border-solid border-[var(--na-border)]/80 flex flex-col gap-1.5"
      >
        <div class="flex items-center justify-between gap-2">
          <div class="flex items-center gap-1.5 min-w-0">
            <span class="font-semibold text-sm truncate">{{ card.char.name }}</span>
            <el-tag :type="card.tierMeta.tagType" size="small" effect="plain" round>
              {{ card.tierMeta.label }}
            </el-tag>
          </div>
          <div class="flex items-center gap-0.5 shrink-0">
            <el-button
              text
              size="small"
              :icon="Edit"
              aria-label="编辑人物卡"
              @click="openEdit(card.char)"
            />
            <el-button
              text
              size="small"
              type="danger"
              :icon="Delete"
              aria-label="删除人物卡"
              @click="handleDelete(card.char)"
            />
          </div>
        </div>

        <p
          v-if="card.char.profile"
          class="text-xs text-[var(--na-text-secondary)] m-0 line-clamp-2 leading-relaxed"
        >
          {{ card.char.profile }}
        </p>

        <div v-if="card.char.speaking_style" class="text-[11px] muted-text line-clamp-1">
          口吻：{{ card.char.speaking_style }}
        </div>

        <div
          v-if="card.stateEntries.length > 0"
          class="pt-1.5 mt-0.5 border-0 border-t border-dashed border-[var(--na-border)] flex flex-wrap gap-1"
        >
          <span
            v-for="entry in card.stateEntries"
            :key="entry.key"
            class="px-1.5 py-0.5 rounded text-[10px] bg-[var(--na-bg-elevated)] text-[var(--na-text-secondary)] border border-solid border-[var(--na-border)]"
          >
            {{ entry.key }}: {{ entry.value }}
          </span>
        </div>
      </div>
    </div>

    <CharacterFormDialog
      v-model="dialogVisible"
      :character="editingCharacter"
      :default-tier="activeTierFilter || 'core'"
      :tier-options="tierOptions"
    />
  </div>
</template>
