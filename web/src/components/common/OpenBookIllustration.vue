<script setup lang="ts">
withDefaults(
  defineProps<{
    width?: number
    height?: number
    showPageLines?: boolean
  }>(),
  {
    width: 188,
    height: 108,
    showPageLines: true,
  },
)
</script>

<template>
  <svg
    :width="width"
    :height="height"
    viewBox="0 0 188 108"
    fill="none"
    xmlns="http://www.w3.org/2000/svg"
    aria-hidden="true"
  >
    <text x="92" y="16" fill="var(--na-brand)" font-size="11" opacity="0.65" font-family="serif">
      梦
    </text>
    <text x="72" y="29" fill="var(--na-brand)" font-size="13" opacity="0.78" font-family="serif">
      文
    </text>
    <text x="108" y="34" fill="var(--na-brand)" font-size="12" opacity="0.7" font-family="serif">
      字
    </text>
    <text x="86" y="47" fill="var(--na-brand)" font-size="14" opacity="0.85" font-family="serif">
      诗
    </text>
    <text
      v-if="showPageLines"
      x="122"
      y="48"
      fill="var(--na-brand)"
      font-size="10"
      opacity="0.6"
      font-family="serif"
    >
      境
    </text>
    <path
      d="M94 94C76 82 44 79 14 87L26 52C52 46 78 51 94 64C110 51 136 46 162 52L174 87C144 79 112 82 94 94Z"
      fill="var(--na-bg-elevated)"
      stroke="var(--na-brand)"
      stroke-opacity="0.75"
      stroke-width="1.3"
    />
    <path
      d="M94 94C78 86 48 85 18 92L14 87C44 79 76 82 94 94ZM94 94C110 86 140 85 170 92L174 87C144 79 112 82 94 94Z"
      fill="var(--na-brand-soft)"
    />
    <template v-if="showPageLines">
      <path
        d="M94 64C79 55 56 53 33 58M94 72C79 64 56 62 29 68M94 80C79 73 56 71 25 78"
        stroke="var(--na-border)"
        stroke-width="1"
        stroke-linecap="round"
      />
      <path
        d="M94 64C109 55 132 53 155 58M94 72C109 64 132 62 159 68M94 80C109 73 132 71 163 78"
        stroke="var(--na-border)"
        stroke-width="1"
        stroke-linecap="round"
      />
    </template>
    <path d="M94 64V94" stroke="var(--na-brand)" stroke-opacity="0.75" stroke-width="1.4" />
    <ellipse cx="94" cy="99" rx="72" ry="4" fill="var(--na-brand)" opacity="0.16" />
  </svg>
</template>
