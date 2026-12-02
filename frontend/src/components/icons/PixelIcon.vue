<template>
  <svg
    :width="size"
    :height="size"
    viewBox="0 0 16 16"
    fill="currentColor"
    shape-rendering="crispEdges"
    aria-hidden="true"
    focusable="false"
  >
    <rect v-for="(cell, index) in cells" :key="index" :x="cell.x" :y="cell.y" width="1" height="1" />
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { PIXEL_GLYPHS, type PixelGlyphName } from './pixelGlyphs'

const props = withDefaults(
  defineProps<{
    name: PixelGlyphName
    size?: number
  }>(),
  { size: 16 }
)

const cells = computed(() => {
  const rows = PIXEL_GLYPHS[props.name]
  const out: Array<{ x: number; y: number }> = []
  rows.forEach((row, y) => {
    for (let x = 0; x < row.length; x += 1) {
      if (row[x] === '#') out.push({ x, y })
    }
  })
  return out
})
</script>
