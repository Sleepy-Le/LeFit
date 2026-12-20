<script setup lang="ts">
import type { SourceItem } from '@/types/chat'

const props = defineProps<{ sources: SourceItem[] }>()

function title(source: SourceItem): string {
  return source.title || source.doc_id || '知识库资料'
}
</script>

<template>
  <section v-if="props.sources.length" class="sources">
    <div class="sources__label">公共知识库引用</div>
    <ul class="sources__list">
      <li v-for="source in props.sources" :key="source.source_id" class="sources__item">
        <div class="sources__head">
          <span class="sources__title">{{ title(source) }}</span>
          <el-tag v-if="source.section_path" size="small" type="info">
            {{ source.section_path }}
          </el-tag>
        </div>
        <small>分块 {{ source.source_id }}</small>
        <p v-if="source.snippet" class="sources__snippet">{{ source.snippet }}</p>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.sources {
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px dashed #dcdfe6;
}

.sources__label {
  margin-bottom: 6px;
  color: #536458;
  font-size: 14px;
}

.sources__list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
}

.sources__item {
  padding: 8px 10px;
  border-radius: 8px;
  background: var(--lf-bg);
}

.sources__head {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.sources__title {
  color: #303133;
  font-size: 13px;
  font-weight: 600;
}

.sources__snippet {
  margin: 4px 0 0;
  color: #606266;
  font-size: 14px;
  line-height: 1.6;
}
</style>
