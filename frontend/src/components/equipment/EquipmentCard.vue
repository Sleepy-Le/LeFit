<script setup lang="ts">
import FileImage from '@/components/FileImage.vue'
import type { EquipmentCard } from '@/types/equipment'

defineProps<{
  equipment: EquipmentCard
}>()
</script>

<template>
  <router-link
    :to="{ name: 'equipment-detail', params: { id: equipment.id }, query: $route.query }"
    class="equipment-card"
  >
    <div class="equipment-card__image">
      <FileImage :file-id="equipment.image_file_id" :alt="equipment.name" />
    </div>
    <div class="equipment-card__body">
      <div class="equipment-card__meta">
        <el-tag size="small" type="info">{{ equipment.category_name }}</el-tag>
      </div>
      <h3>{{ equipment.name }}</h3>
      <p>{{ equipment.summary }}</p>
    </div>
  </router-link>
</template>

<style scoped>
.equipment-card {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: #fff;
  border: 1px solid #ebeef5;
  border-radius: 14px;
  transition:
    transform 0.18s ease,
    box-shadow 0.18s ease;
}

.equipment-card:hover {
  transform: translateY(-2px);
  box-shadow: 0 12px 28px rgb(31 45 80 / 10%);
}

.equipment-card__image {
  height: 150px;
}

.equipment-card__body {
  padding: 14px 16px 18px;
}

.equipment-card__meta {
  margin-bottom: 8px;
}

.equipment-card h3 {
  margin: 0 0 6px;
  font-size: 17px;
}

.equipment-card p {
  margin: 0;
  color: var(--lf-muted);
  font-size: 13px;
  line-height: 1.6;
}
.equipment-card__image :deep(.file-image) {
  background: var(--lf-tint);
}
.equipment-card__image :deep(.file-image__placeholder) {
  color: var(--lf-muted);
}
</style>
