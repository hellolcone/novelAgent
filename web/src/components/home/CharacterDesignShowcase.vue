<script setup lang="ts">
import { computed, ref } from 'vue'

interface CharacterCardPreset {
  id: string
  name: string
  roleTag: string
  avatarBg: string
  hairColor: string
  outfitColor: string
  stats: [number, number, number, number, number]
}

const CHARACTER_PRESETS: CharacterCardPreset[] = [
  {
    id: 'protagonist',
    name: '角色',
    roleTag: '卡片',
    avatarBg: '#f6e7c6',
    hairColor: '#4e3928',
    outfitColor: '#7a5a3a',
    stats: [88, 76, 82, 74, 92],
  },
  {
    id: 'partner',
    name: '人物',
    roleTag: '卡片',
    avatarBg: '#f1e4cf',
    hairColor: '#3b2e26',
    outfitColor: '#b5863d',
    stats: [94, 85, 65, 89, 78],
  },
  {
    id: 'rival',
    name: '主角',
    roleTag: '卡片',
    avatarBg: '#efe0c0',
    hairColor: '#694426',
    outfitColor: '#9c682b',
    stats: [80, 91, 95, 82, 86],
  },
]

const selectedCharId = ref<string>('protagonist')
const selectedChar = computed<CharacterCardPreset>(
  () => CHARACTER_PRESETS.find((c) => c.id === selectedCharId.value) ?? CHARACTER_PRESETS[0]!,
)

const radarPolygonPoints = computed<string>(() => {
  const cx = 62
  const cy = 58
  const maxR = 38
  return selectedChar.value.stats
    .map((val, idx) => {
      const angle = ((Math.PI * 2) / 5) * idx - Math.PI / 2
      const r = (val / 100) * maxR
      return `${(cx + r * Math.cos(angle)).toFixed(1)},${(cy + r * Math.sin(angle)).toFixed(1)}`
    })
    .join(' ')
})
</script>

<template>
  <div
    class="p-3.5 rounded-2xl bg-[var(--na-bg-subtle)]/55 border border-solid border-[var(--na-border)] grid grid-cols-1 md:grid-cols-12 gap-3 items-center"
  >
    <div class="md:col-span-5 grid grid-cols-3 gap-2">
      <button
        v-for="ch in CHARACTER_PRESETS"
        :key="ch.id"
        type="button"
        class="p-2 rounded-xl border border-solid cursor-pointer flex flex-col items-center gap-1 transition-colors"
        :class="
          selectedCharId === ch.id
            ? 'bg-[var(--na-brand-soft)] border-[var(--na-brand)] shadow-xs'
            : 'bg-[var(--na-bg-elevated)]/80 border-[var(--na-border)] hover:border-[var(--na-brand)]/70'
        "
        @click="selectedCharId = ch.id"
      >
        <svg width="38" height="38" viewBox="0 0 40 40" fill="none" aria-hidden="true">
          <circle cx="20" cy="20" r="18" :fill="ch.avatarBg" stroke="var(--na-border)" />
          <circle cx="20" cy="15.5" r="6.5" fill="#FDE6CC" />
          <path
            d="M13 15C13.5 9.8 17 8 20 8C23.5 8 26.5 10 27 15C25.5 12.5 23 11.5 20 11.5C17 11.5 14.5 12.5 13 15Z"
            :fill="ch.hairColor"
          />
          <path
            d="M10.5 33C12 27 15.5 24.5 20 24.5C24.5 24.5 28 27 29.5 33"
            :fill="ch.outfitColor"
          />
        </svg>
        <span class="text-xs font-semibold text-[var(--na-text-primary)]">{{ ch.name }}</span>
        <span
          class="px-2 py-0.5 rounded-full text-[10px] font-medium bg-[var(--na-brand-soft)] text-[var(--na-gold-link)]"
        >
          {{ ch.roleTag }}
        </span>
      </button>
    </div>

    <div class="md:col-span-3 flex flex-col items-center justify-center">
      <svg width="112" height="86" viewBox="0 0 112 86" fill="none" aria-hidden="true">
        <line x1="56" y1="22" x2="26" y2="58" stroke="var(--na-border)" stroke-width="1.4" />
        <line x1="56" y1="22" x2="86" y2="58" stroke="var(--na-border)" stroke-width="1.4" />
        <line
          x1="26"
          y1="58"
          x2="86"
          y2="58"
          stroke="var(--na-border)"
          stroke-width="1.4"
          stroke-dasharray="3 2"
        />
        <text x="31" y="37" fill="var(--na-text-muted)" font-size="8">同门</text>
        <text x="71" y="37" fill="var(--na-text-muted)" font-size="8">宿敌</text>
        <text x="56" y="70" text-anchor="middle" fill="var(--na-text-muted)" font-size="8">
          盟友
        </text>
        <circle
          cx="56"
          cy="20"
          r="11"
          fill="var(--na-brand-soft)"
          stroke="var(--na-brand)"
          stroke-width="1.5"
        />
        <circle cx="56" cy="18" r="4" fill="var(--na-brand)" />
        <circle
          cx="26"
          cy="58"
          r="10"
          fill="var(--na-bg-elevated)"
          stroke="var(--na-border)"
          stroke-width="1.3"
        />
        <circle cx="26" cy="56" r="3.5" fill="var(--na-text-secondary)" />
        <circle
          cx="86"
          cy="58"
          r="10"
          fill="var(--na-bg-elevated)"
          stroke="var(--na-border)"
          stroke-width="1.3"
        />
        <circle cx="86" cy="56" r="3.5" fill="var(--na-brand)" />
      </svg>
      <div class="flex items-center gap-3 text-[10px] muted-text">
        <span>人物关系</span>
        <span>人物性格</span>
      </div>
    </div>

    <div class="md:col-span-4 flex items-center justify-center gap-1">
      <div class="flex flex-col items-center">
        <div class="text-[11px] font-semibold text-[var(--na-text-primary)] mb-1">属性雷达图</div>
        <svg width="124" height="106" viewBox="0 0 124 106" fill="none" aria-hidden="true">
          <polygon
            points="62,20 98.1,46.3 84.3,88.7 39.7,88.7 25.9,46.3"
            fill="var(--na-bg-elevated)"
            stroke="var(--na-border)"
            stroke-width="1"
          />
          <polygon
            points="62,33 85.8,50.3 76.7,78.2 47.3,78.2 38.2,50.3"
            fill="none"
            stroke="var(--na-border)"
            stroke-opacity="0.7"
            stroke-width="1"
          />
          <line
            x1="62"
            y1="58"
            x2="62"
            y2="20"
            stroke="var(--na-border)"
            stroke-opacity="0.7"
            stroke-width="0.9"
          />
          <line
            x1="62"
            y1="58"
            x2="98.1"
            y2="46.3"
            stroke="var(--na-border)"
            stroke-opacity="0.7"
            stroke-width="0.9"
          />
          <line
            x1="62"
            y1="58"
            x2="84.3"
            y2="88.7"
            stroke="var(--na-border)"
            stroke-opacity="0.7"
            stroke-width="0.9"
          />
          <line
            x1="62"
            y1="58"
            x2="39.7"
            y2="88.7"
            stroke="var(--na-border)"
            stroke-opacity="0.7"
            stroke-width="0.9"
          />
          <line
            x1="62"
            y1="58"
            x2="25.9"
            y2="46.3"
            stroke="var(--na-border)"
            stroke-opacity="0.7"
            stroke-width="0.9"
          />
          <polygon
            :points="radarPolygonPoints"
            fill="var(--na-brand)"
            fill-opacity="0.34"
            stroke="var(--na-brand)"
            stroke-width="1.8"
          />
          <text x="62" y="13" text-anchor="middle" fill="var(--na-text-secondary)" font-size="9">
            智谋
          </text>
          <text x="109" y="48" text-anchor="middle" fill="var(--na-text-secondary)" font-size="9">
            性格
          </text>
          <text x="93" y="99" text-anchor="middle" fill="var(--na-text-secondary)" font-size="9">
            武力
          </text>
          <text x="31" y="99" text-anchor="middle" fill="var(--na-text-secondary)" font-size="9">
            韧性
          </text>
          <text x="15" y="48" text-anchor="middle" fill="var(--na-text-secondary)" font-size="9">
            魅力
          </text>
        </svg>
      </div>
    </div>
  </div>
</template>
