<script setup lang="ts">
withDefaults(
  defineProps<{
    showText?: boolean
    compact?: boolean
  }>(),
  {
    showText: true,
    compact: false,
  },
)
</script>

<template>
  <span class="inline-flex items-center gap-2.5 select-none">
    <svg
      :width="compact ? 34 : 42"
      :height="compact ? 30 : 37"
      viewBox="0 0 44 38"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      class="shrink-0"
    >
      <path
        d="M4 11C4 9.3 5.4 8 7.1 8.2L22 10.5L36.9 8.2C38.6 8 40 9.3 40 11V30.5C40 31.8 39 32.9 37.7 33L22 35.5L6.3 33C5 32.9 4 31.8 4 30.5V11Z"
        fill="#FFF8E6"
        stroke="#6B471C"
        stroke-width="2"
        stroke-linejoin="round"
      />
      <path d="M22 10.5V35.5" stroke="#8C6229" stroke-width="1.6" />
      <circle cx="22" cy="18" r="7.5" fill="url(#naBrandGlow)" />
      <text
        x="22"
        y="21"
        text-anchor="middle"
        fill="#5C3B11"
        font-size="8"
        font-weight="800"
        font-family="sans-serif"
      >
        AI
      </text>
      <path
        d="M22 3V6M12 6L14 8M32 6L30 8"
        stroke="#D79F37"
        stroke-width="1.8"
        stroke-linecap="round"
      />
      <defs>
        <radialGradient id="naBrandGlow" cx="0.5" cy="0.5" r="0.5">
          <stop offset="0%" stop-color="#FFE78C" />
          <stop offset="100%" stop-color="#EBB43B" />
        </radialGradient>
      </defs>
    </svg>

    <span
      v-if="showText"
      class="font-semibold tracking-tight text-[var(--na-text-primary)] whitespace-nowrap"
      :class="compact ? 'text-lg' : 'text-xl 2xl:text-2xl'"
    >
      Novel Agent
    </span>
  </span>
</template>
