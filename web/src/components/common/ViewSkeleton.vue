<template>
  <div class="w-full h-full px-5 md:px-8 pt-8 flex flex-col gap-5" aria-busy="true">
    <div class="flex items-center gap-3 text-sm muted-text">
      <span
        class="inline-block w-4 h-4 rounded-full border-2 border-solid border-[var(--na-border)] border-t-[var(--na-brand)] animate-spin"
      />
      加载中…
    </div>
    <div class="h-24 rounded-2xl bg-[var(--na-bg-subtle)] animate-pulse" />
    <div class="grid grid-cols-1 md:grid-cols-3 gap-5">
      <div
        v-for="i in 3"
        :key="i"
        class="h-40 rounded-2xl bg-[var(--na-bg-subtle)] animate-pulse"
      />
    </div>
  </div>
</template>
