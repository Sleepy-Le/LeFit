<script setup lang="ts">
import ResourceAsk from '@/components/chat/ResourceAsk.vue'
import { onMounted, ref } from 'vue'

import { useRoute, useRouter } from 'vue-router'

import ExercisePanel from '@/components/equipment/ExercisePanel.vue'
import type { Catalog } from '@/types/equipment'
import { catalog, getEquipment } from '@/api/equipment'
import { toApiError } from '@/api/errors'
import FileImage from '@/components/FileImage.vue'
import type { EquipmentDetail } from '@/types/equipment'

const route = useRoute()
const failed = ref(false)
const missingSteps = ref(new Set<number>())
const router = useRouter()
function back(event: MouseEvent) {
  if (event.ctrlKey || event.altKey || event.shiftKey || event.metaKey || event.button !== 0) return
  const list = { name: 'equipment-list', query: route.query }
  if (history.state?.back === router.resolve(list).fullPath) {
    event.preventDefault()
    router.back()
  }
}

const loading = ref(true)
const errorMessage = ref('')
const equipment = ref<EquipmentDetail | null>(null)

const data = ref<Catalog>({ items: [], muscles: [] })
const sections = [
  { key: 'usage_steps', title: '动作步骤', empty: '暂无使用步骤' },

  { key: 'common_mistakes', title: '常见错误', empty: '暂无常见错误' },
  { key: 'precautions', title: '注意事项', empty: '暂无注意事项' },
] as const

async function load(): Promise<void> {
  loading.value = true
  errorMessage.value = ''
  try {
    const [detail, index] = await Promise.all([getEquipment(Number(route.params.id)), catalog()])
    equipment.value = detail
    data.value = index
  } catch (error) {
    errorMessage.value = toApiError(error).message
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <section class="page equipment-detail">
    <el-skeleton v-if="loading" :rows="8" animated />

    <el-result
      v-else-if="errorMessage || !equipment"
      icon="warning"
      title="器械不可用"
      :sub-title="errorMessage || '该器械不存在或已下架'"
    >
      <template #extra>
        <el-button @click="load">重试</el-button>
        <router-link :to="{ name: 'equipment-list', query: route.query }" @click.capture="back">
          <el-button type="primary">返回器械库</el-button>
        </router-link>
      </template>
    </el-result>

    <template v-else>
      <router-link
        :to="{ name: 'equipment-list', query: route.query }"
        class="back-link"
        @click.capture="back"
      >
        ← 返回器械库
      </router-link>
      <div class="detail-grid">
        <div v-if="equipment.image_file_id && !failed" class="detail-image">
          <FileImage
            :file-id="equipment.image_file_id"
            :alt="equipment.name"
            @failed="failed = true"
          />
        </div>
        <div v-else class="no-photo">
          <svg
            width="84"
            height="50"
            viewBox="0 0 84 50"
            fill="none"
            stroke="currentColor"
            stroke-width="4"
            aria-hidden="true"
          >
            <path d="M3 25h78" />
            <rect
              v-for="x in [10, 21, 54, 65]"
              :key="x"
              :x="x"
              :y="x === 10 || x === 65 ? 12 : 5"
              width="9"
              :height="x === 10 || x === 65 ? 26 : 40"
              rx="4"
              fill="var(--lf-tint)"
            /></svg>暂无可用图片 · 请查看文字步骤
        </div>
        <div class="detail-summary" style="overflow-wrap: anywhere">
          <el-tag type="info">{{ equipment.category_name }}</el-tag>
          <h1>{{ equipment.name }}</h1>
          <h2>认识器械</h2>
          <p>{{ equipment.summary }}</p>
          <p v-if="equipment.guide.aliases?.length">
            别名 {{ equipment.guide.aliases.join('、') }}
          </p>
          <p>
            目标肌群
            {{
              [
                ...new Set([
                  ...equipment.target_muscles,
                  ...data.muscles
                    .filter((m) => equipment?.guide.muscles?.includes(m.code))
                    .map((m) => m.name),
                ]),
              ].join('、') || '待补充'
            }}
          </p>
          <ResourceAsk :resource="{ kind: 'equipment', id: equipment.id }" />
        </div>
      </div>

      <el-card shadow="never" class="detail-section">
        <h2>使用准备与调节</h2>
        <ul v-if="equipment.guide.preparation?.length">
          <li v-for="item in equipment.guide.preparation" :key="item">{{ item }}</li>
        </ul>
        <div v-else class="detail-empty">暂无准备说明</div>
      </el-card>
      <el-card v-for="section in sections" :key="section.key" shadow="never" class="detail-section">
        <h2>{{ section.title }}</h2>
        <ol v-if="section.key === 'usage_steps' && equipment[section.key].length > 0">
          <li v-for="(item, i) in equipment.usage_steps" :key="i">
            {{ item }}
            <div
              v-if="equipment.guide.step_images?.[i] && !missingSteps.has(i)"
              style="width: min(100%, 320px); height: 210px"
            >
              <FileImage
                :file-id="equipment.guide.step_images[i]"
                :alt="'第' + (i + 1) + '步示意图'"
                @failed="missingSteps.add(i)"
              />
            </div>
            <small v-else-if="missingSteps.has(i)">示意图暂不可用，请按文字步骤核对。</small>
          </li>
        </ol>
        <ul v-else-if="equipment[section.key].length > 0">
          <li v-for="item in equipment[section.key]" :key="item">{{ item }}</li>
        </ul>
        <div v-else class="detail-empty">{{ section.empty }}</div>
      </el-card>
      <p style="overflow-wrap: anywhere">资料来源 {{ equipment.guide.source || '暂未提供' }}</p>
      <h2>关联动作</h2>
      <ExercisePanel :data="data" :items="equipment.exercises" />
    </template>
  </section>
</template>

<style scoped>
.equipment-detail {
  max-width: 960px;
}

.back-link {
  display: inline-block;
  margin-bottom: 16px;
  color: var(--lf-action);
  font-size: 14px;
}

.detail-grid {
  display: grid;
  grid-template-columns: minmax(240px, 360px) 1fr;
  gap: 28px;
  align-items: center;
  padding: 24px;
  background: #fff;
  border: 1px solid #ebeef5;
  border-radius: 16px;
}

.detail-image {
  height: 260px;
  overflow: hidden;
  border-radius: 12px;
}

.detail-summary h1 {
  margin: 12px 0 8px;
}

.detail-summary p {
  margin: 0;
}

.ask-ai {
  margin-top: 14px;
}

.detail-section {
  margin-top: 16px;
}

.detail-section h2 {
  margin: 0 0 12px;
  font-size: 18px;
}

.detail-section ol,
.detail-section ul {
  margin: 0;
  padding-left: 20px;
  color: #606266;
  line-height: 1.9;
}

.detail-empty {
  padding: 16px;
  color: var(--lf-muted);
  text-align: center;
  background: #fafbfd;
  border-radius: 10px;
  font-size: 13px;
}

.no-photo {
  display: grid;
  place-items: center;
  gap: 10px;
  padding: 32px 10px;
  background: var(--lf-tint);
  color: var(--lf-action);
  border-radius: 16px;
  font-size: 0.875rem;
}
.detail-summary p {
  margin-block: 8px;
}
small {
  display: block;
  color: var(--lf-muted);
}
.detail-summary h2 {
  font-size: 1rem;
  margin: 8px 0;
}
.detail-summary :deep(.el-tag) {
  color: var(--lf-muted);
}
.detail-section li::marker {
  color: var(--lf-action);
  font-weight: bold;
}
:deep(.file-image img) {
  object-fit: contain;
}
.back-link {
  min-height: 44px;
  display: inline-flex;
  align-items: center;
  margin: 0;
}
@media (max-width: 720px) {
  .detail-grid {
    padding: 16px;
    gap: 12px;
  }
  .no-photo {
    padding: 14px 4px;
  }
  .detail-grid {
    grid-template-columns: 1fr;
  }
}
</style>
