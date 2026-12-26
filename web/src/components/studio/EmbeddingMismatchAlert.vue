<script setup lang="ts">
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { RefreshRight, Setting, WarningFilled } from '@element-plus/icons-vue'
import { agentApi } from '@/api/agent'
import { useStudioStore } from '@/stores/studio'
import type { RebuildNovelMemoryResp } from '@/types/agent'

const props = defineProps<{
  novelId: number
  novelModel: string
  novelDim: number
  currentModel: string
  currentDim: number
  compact?: boolean
}>()

const emit = defineEmits<{
  (e: 'rebuilt', resp: RebuildNovelMemoryResp): void
}>()

const router = useRouter()
const studioStore = useStudioStore()
const rebuilding = ref(false)

function goSettings(): void {
  void router.push('/workspace/settings?tab=llm')
}

async function handleOverrideRebuild(): Promise<void> {
  if (rebuilding.value) return
  try {
    await ElMessageBox.confirm(
      `确定将本书的向量模型从「${props.novelModel} (${props.novelDim}维)」覆盖为「${props.currentModel} (${props.currentDim}维)」吗？将清空本书旧向量并在后台重新向量化所有章节（正文与纯文本记忆不会丢失）。`,
      '覆盖并重建本书记忆向量',
      {
        type: 'warning',
        confirmButtonText: '确认覆盖并重建',
        cancelButtonText: '取消',
      },
    )
  } catch {
    return
  }

  rebuilding.value = true
  try {
    const resp = await agentApi.rebuildNovelMemory(props.novelId)
    if (studioStore.currentNovel && studioStore.currentNovel.id === props.novelId) {
      studioStore.currentNovel = {
        ...studioStore.currentNovel,
        embedding_model: resp.embedding_model,
        embedding_dim: resp.embedding_dim,
      }
    }
    ElMessage.success(
      resp.queued_chapters > 0
        ? `已覆盖为 ${resp.embedding_model}（${resp.embedding_dim}维），正在后台重建 ${resp.queued_chapters} 章记忆向量`
        : `已覆盖本书向量配置为 ${resp.embedding_model}（${resp.embedding_dim}维）`,
    )
    emit('rebuilt', resp)
  } catch {
    // Error toast already shown by client interceptor
  } finally {
    rebuilding.value = false
  }
}
</script>

<template>
  <div
    class="rounded-lg border border-solid border-amber-400/50 bg-amber-50/80 dark:bg-amber-950/30 text-xs flex flex-col gap-2"
    :class="compact ? 'p-2.5' : 'px-3.5 py-2.5 mx-3 mt-2'"
  >
    <div class="flex items-start gap-2">
      <el-icon class="text-amber-500 text-sm shrink-0 mt-0.5"><WarningFilled /></el-icon>
      <div class="flex-1 leading-relaxed text-[var(--na-text-primary)]">
        <span class="font-semibold">向量模型/维度未对齐：</span>
        本书已绑定
        <code class="px-1 py-0.5 rounded bg-black/5 dark:bg-white/10"
          >{{ novelModel }} ({{ novelDim }}维)</code
        >， 当前设置为
        <code class="px-1 py-0.5 rounded bg-black/5 dark:bg-white/10"
          >{{ currentModel }} ({{ currentDim }}维)</code
        >。 为避免混用向量空间，已暂降级为关键词匹配。
      </div>
    </div>

    <div class="flex items-center justify-end gap-2 flex-wrap">
      <el-button size="small" :icon="Setting" @click="goSettings"> 去更换模型 </el-button>
      <el-button
        type="warning"
        size="small"
        :icon="RefreshRight"
        :loading="rebuilding"
        @click="handleOverrideRebuild"
      >
        覆盖并重建向量
      </el-button>
    </div>
  </div>
</template>
