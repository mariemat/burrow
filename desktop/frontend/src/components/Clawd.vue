<script setup lang="ts">
// One variant per session, slowly cycling through its four expressions; holds the normal face
// under prefers-reduced-motion. Port of AnimatedClawd in ClaudeMascot.swift.
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { cells, CH, CW, C0, R0, type Expression, type Variant } from '@/mascot/clawd'

const props = withDefaults(defineProps<{ variant: Variant; pixel?: number; period?: number }>(), { pixel: 7, period: 2.5 })
const FRAMES: Expression[] = ['normal', 'happy', 'surprised', 'sleeping']
const step = ref(0)
const reduce = window.matchMedia('(prefers-reduced-motion: reduce)')
let timer: number | undefined
// Clock-based like the Swift TimelineView, so every Clawd on screen changes face together.
const tick = () => { step.value = reduce.matches ? 0 : Math.floor(Date.now() / 1000 / props.period) % FRAMES.length }
onMounted(() => { tick(); timer = window.setInterval(tick, 250) })
onUnmounted(() => window.clearInterval(timer))
const frames = computed(() => FRAMES.map((e) => cells(e, props.variant)))
</script>

<template>
  <svg class="clawd" :width="CW * pixel" :height="CH * pixel" :viewBox="`0 0 ${CW} ${CH}`" shape-rendering="crispEdges" aria-hidden="true">
    <title>{{ variant.name }}</title>
    <g v-for="(f, i) in frames" :key="i" :style="{ opacity: i === step ? 1 : 0 }">
      <rect v-for="c in f" :key="`${c.r},${c.c}`" :x="c.c - C0" :y="c.r - R0" width="1" height="1" :fill="c.color" />
    </g>
  </svg>
</template>

<style scoped>
.clawd g { transition: opacity 0.5s ease-in-out; }
@media (prefers-reduced-motion: reduce) { .clawd g { transition: none; } }
</style>
