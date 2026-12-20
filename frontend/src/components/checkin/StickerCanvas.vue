<script setup lang="ts">
import { computed, ref, watch } from 'vue'

import { clamp, dragPosition } from './journal'
import FileImage from '@/components/FileImage.vue'
import type { Checkin, CheckinItem, LayoutItem } from '@/types/checkin'

interface StickerGroup {
  stickerId: number
  items: CheckinItem[]
  x: number
  y: number
  scale: number
  rotation: number
  zIndex: number
}

const props = defineProps<{
  checkin: Checkin
  saving?: boolean
}>()

const emit = defineEmits<{
  save: [items: LayoutItem[]]
}>()

const groups = ref<StickerGroup[]>([])
const active = ref<number>()
const selected = computed(() => groups.value.find((g) => g.stickerId === active.value))
let drag: { pointer: number; x: number; y: number; px: number; py: number } | undefined
function buildGroups(): void {
  const map = new Map<number, StickerGroup>()
  for (const item of props.checkin.items) {
    if (!item.sticker_file_id) {
      continue
    }
    const existing = map.get(item.sticker_file_id)
    if (existing) {
      existing.items.push(item)
    } else {
      map.set(item.sticker_file_id, {
        stickerId: item.sticker_file_id,
        items: [item],
        x: item.position_x,
        y: item.position_y,
        scale: item.scale || 1,
        rotation: item.rotation,
        zIndex: item.z_index,
      })
    }
  }
  groups.value = [...map.values()].sort((a, b) => a.zIndex - b.zIndex)
  active.value = groups.value[0]?.stickerId
  drag = undefined
}

watch(() => props.checkin, buildGroups, { immediate: true, deep: true })

function startDrag(event: PointerEvent, group: StickerGroup): void {
  if (event.button !== 0 || drag || props.saving) return
  active.value = group.stickerId
  drag = { pointer: event.pointerId, x: group.x, y: group.y, px: event.clientX, py: event.clientY }
  const target = event.currentTarget as HTMLElement
  target.focus({ preventScroll: true })
  target.setPointerCapture(event.pointerId)
}
function moveDrag(event: PointerEvent, group: StickerGroup) {
  if (!drag || event.pointerId !== drag.pointer || props.saving) return
  const rect = (event.currentTarget as HTMLElement).parentElement!.getBoundingClientRect()
  Object.assign(group, dragPosition(drag, event, rect))
}
function endDrag(event: PointerEvent) {
  if (drag?.pointer === event.pointerId) drag = undefined
}
function nudge(e: KeyboardEvent, g: StickerGroup) {
  if (!e.key.startsWith('Arrow') || props.saving) return
  e.preventDefault()
  g.x = clamp(g.x + (e.key === 'ArrowLeft' ? -0.01 : e.key === 'ArrowRight' ? 0.01 : 0))
  g.y = clamp(g.y + (e.key === 'ArrowUp' ? -0.01 : e.key === 'ArrowDown' ? 0.01 : 0))
}
function raise(g: StickerGroup) {
  groups.value = groups.value.filter((item) => item !== g).concat(g)
  groups.value.forEach((item, i) => (item.zIndex = i))
}
function adjustScale(group: StickerGroup, delta: number): void {
  group.scale = Math.min(4, Math.max(0.2, Math.round((group.scale + delta) * 10) / 10))
}

function rotate(group: StickerGroup, delta: number): void {
  group.rotation = Math.min(180, Math.max(-180, group.rotation + delta))
}

function save(): void {
  const items: LayoutItem[] = []
  for (const group of groups.value) {
    for (const item of group.items) {
      items.push({
        item_id: item.id,
        position_x: group.x,
        position_y: group.y,
        scale: group.scale,
        rotation: group.rotation,
        z_index: group.zIndex,
      })
    }
  }
  emit('save', items)
}
</script>

<template>
  <div class="sticker-canvas">
    <div
      v-for="group in groups"
      :key="group.stickerId"
      class="sticker-canvas__item"
      tabindex="0"
      role="button"
      :aria-label="'餐照贴纸 ' + group.items[0].name"
      :aria-pressed="active === group.stickerId"
      :style="{
        left: `${group.x * 100}%`,
        top: `${group.y * 100}%`,
        transform: `translate(-50%, -50%) scale(${group.scale}) rotate(${group.rotation}deg)`,
        zIndex: group.zIndex,
      }"
      @focus="active = group.stickerId"
      @keydown="nudge($event, group)"
      @dragstart.prevent
      @pointerdown="startDrag($event, group)"
      @pointermove="moveDrag($event, group)"
      @pointerup="endDrag"
      @pointercancel="endDrag"
      @lostpointercapture="endDrag"
    >
      <FileImage :file-id="group.stickerId" alt="打卡贴纸" />
    </div>
  </div>
  <fieldset v-if="selected" :disabled="saving" class="sticker-canvas__controls">
    <select v-model="active" aria-label="选中餐照贴纸">
      <option v-for="g in groups" :key="g.stickerId" :value="g.stickerId">
        {{ g.items[0].name }}
      </option>
    </select>
    <button aria-label="放大" @click="adjustScale(selected, 0.2)">＋</button>
    <button aria-label="缩小" @click="adjustScale(selected, -0.2)">−</button>
    <button aria-label="左旋" @click="rotate(selected, -15)">⟲</button>
    <button aria-label="右旋" @click="rotate(selected, 15)">⟳</button>
    <button v-if="groups.length > 1" @click="raise(selected)">置顶</button>
    <el-button type="primary" plain :loading="saving" @click="save">保存排版</el-button>
  </fieldset>
</template>
<style scoped>
.sticker-canvas {
  position: relative;
  aspect-ratio: 4/3;
  max-width: 560px;
  margin: auto;
  overflow: hidden;
  isolation: isolate;
  border-radius: 16px;
  background: #f9f5eb radial-gradient(#98764630 1px, transparent 1px) 0 0/16px 16px;
}
.sticker-canvas__item {
  position: absolute;
  width: 26%;
  aspect-ratio: 1;
  cursor: grab;
  user-select: none;
  touch-action: none;
}
.sticker-canvas__item[aria-pressed='true'] {
  outline: 2px dashed var(--lf-sage);
}
.sticker-canvas__item :deep(.file-image) {
  background: transparent;
  pointer-events: none;
}
.sticker-canvas__item :deep(img) {
  object-fit: contain;
}
fieldset {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
  border: 0;
  padding: 12px 0 0;
  margin: 0;
}
select,
button:not(.el-button) {
  min-width: 44px;
  min-height: 44px;
  max-width: 100%;
  border: 1px solid var(--lf-line);
  border-radius: 12px;
  background: white;
  color: var(--lf-pine);
  font-size: 1rem;
  cursor: pointer;
}
</style>
