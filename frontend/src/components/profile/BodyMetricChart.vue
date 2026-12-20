<script setup lang="ts">
import { computed } from 'vue'

import type { BodyMetric } from '@/types/profile'

const props = defineProps<{
  items: BodyMetric[]
}>()

const width = 640
const height = 220
const padding = { top: 20, right: 20, bottom: 32, left: 44 }

const points = computed(() => {
  return props.items
    .filter((item) => item.weight_kg !== null)
    .slice()
    .sort((a, b) => new Date(a.recorded_at).getTime() - new Date(b.recorded_at).getTime())
    .map((item) => ({
      weight: item.weight_kg as number,
      time: new Date(item.recorded_at).getTime(),
      label: new Date(item.recorded_at).toLocaleDateString('zh-CN'),
    }))
})

const range = computed(() => {
  const values = points.value.map((point) => point.weight)
  if (values.length === 0) {
    return null
  }
  let min = Math.min(...values)
  let max = Math.max(...values)
  if (min === max) {
    min -= 1
    max += 1
  }
  return { min, max }
})

const coordinates = computed(() => {
  if (!range.value) {
    return []
  }
  const innerWidth = width - padding.left - padding.right
  const innerHeight = height - padding.top - padding.bottom
  const minTime = points.value[0].time
  const maxTime = points.value[points.value.length - 1].time
  return points.value.map((point, index) => {
    let ratio = 0.5
    if (points.value.length > 1) {
      ratio = maxTime === minTime ? index / (points.value.length - 1) : (point.time - minTime) / (maxTime - minTime)
    }
    const x = padding.left + ratio * innerWidth
    const y =
      padding.top + ((range.value!.max - point.weight) / (range.value!.max - range.value!.min)) * innerHeight
    return { x, y, ...point }
  })
})

const polyline = computed(() => coordinates.value.map((point) => `${point.x},${point.y}`).join(' '))

const axisLabels = computed(() => {
  if (!range.value) {
    return []
  }
  return [range.value.max, (range.value.max + range.value.min) / 2, range.value.min].map(
    (value, index) => ({
      value: Math.round(value * 10) / 10,
      y: padding.top + (index / 2) * (height - padding.top - padding.bottom),
    }),
  )
})

const dateLabels = computed(() => {
  if (points.value.length === 0) {
    return []
  }
  return [points.value[0], points.value[points.value.length - 1]]
})
</script>

<template>
  <div class="chart">
    <div v-if="points.length === 0" class="chart__empty" data-testid="metric-chart-empty">
      暂无体重数据，记录一次体重后会显示趋势。
    </div>
    <svg
      v-else
      :viewBox="`0 0 ${width} ${height}`"
      class="chart__svg"
      role="img"
      aria-label="体重趋势图"
      data-testid="metric-chart"
    >
      <line
        v-for="label in axisLabels"
        :key="`grid-${label.value}-${label.y}`"
        :x1="padding.left"
        :x2="width - padding.right"
        :y1="label.y"
        :y2="label.y"
        class="chart__grid"
      />
      <text
        v-for="label in axisLabels"
        :key="`axis-${label.value}-${label.y}`"
        :x="padding.left - 8"
        :y="label.y + 4"
        class="chart__axis"
        text-anchor="end"
      >
        {{ label.value }}
      </text>
      <polyline v-if="coordinates.length > 1" :points="polyline" class="chart__line" />
      <circle
        v-for="point in coordinates"
        :key="point.time"
        :cx="point.x"
        :cy="point.y"
        r="4"
        class="chart__dot"
      />
      <text
        v-if="dateLabels.length > 0"
        :x="padding.left"
        :y="height - 8"
        class="chart__date"
        text-anchor="start"
      >
        {{ dateLabels[0].label }}
      </text>
      <text
        v-if="dateLabels.length > 1"
        :x="width - padding.right"
        :y="height - 8"
        class="chart__date"
        text-anchor="end"
      >
        {{ dateLabels[dateLabels.length - 1].label }}
      </text>
    </svg>
  </div>
</template>

<style scoped>
.chart {
  width: 100%;
}

.chart__svg {
  width: 100%;
  height: auto;
}

.chart__grid {
  stroke: #ebeef5;
  stroke-width: 1;
}

.chart__axis,
.chart__date {
  fill: #909399;
  font-size: 11px;
}

.chart__line {
  fill: none;
  stroke: #2f6bff;
  stroke-width: 2.5;
  stroke-linejoin: round;
  stroke-linecap: round;
}

.chart__dot {
  fill: #fff;
  stroke: #2f6bff;
  stroke-width: 2;
}

.chart__empty {
  padding: 48px 16px;
  text-align: center;
  color: #909399;
  background: #fafbfd;
  border-radius: 10px;
}
</style>