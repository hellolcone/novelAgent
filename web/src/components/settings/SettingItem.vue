<script setup lang="ts">
defineProps<{
  label: string
  desc?: string
}>()
</script>

<template>
  <div
    class="py-4 border-0 border-b border-solid border-[var(--na-border)]/50 last:border-b-0 grid grid-cols-1 md:grid-cols-12 gap-3 md:gap-8 items-start"
  >
    <div class="md:col-span-4">
      <div class="text-sm font-medium text-[var(--na-text-primary)]">{{ label }}</div>
      <div v-if="desc" class="text-xs muted-text mt-1 leading-relaxed">{{ desc }}</div>
    </div>
    <div class="md:col-span-8 min-w-0">
      <slot />
    </div>
  </div>
</template>
