<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import {
  compatible,
  current,
  failed,
  kinds,
  loadSite,
  revisions,
  site,
  snapshots,
  type DocumentKey,
  type Versions,
} from '@/legal/site'
import LegalArticle from './LegalArticle.vue'

const props = defineProps<{ pending?: Versions }>()
const checked = defineModel<Versions>({ required: true })
const doc = ref<DocumentKey>()
const opened = ref(false)
const documents = snapshots[current]
const required = computed(() => kinds.filter((k) => !props.pending || props.pending[k]))
const ready = computed(
  () =>
    compatible.value &&
    required.value.every((k) => !props.pending || props.pending[k] === revisions[k]),
)
watch(
  () => [site.value, props.pending],
  () => {
    checked.value = {}
  },
)
function toggle(key: (typeof kinds)[number], e: Event) {
  const next = { ...checked.value }
  if ((e.target as HTMLInputElement).checked) next[key] = revisions[key]
  else delete next[key]
  checked.value = next
}
function read(key: DocumentKey) {
  doc.value = key
  opened.value = true
}
</script>
<template>
  <div class="confirmations">
    <p v-if="failed" role="alert">
      无法读取条款版本。<button type="button" @click="loadSite">重试</button>
    </p>
    <p v-else-if="!site">正在读取条款版本…</p>
    <p v-else-if="!ready" role="alert">
      版本不一致，请刷新后重新确认。<button type="button" @click="$router.go(0)">刷新页面</button>
    </p>
    <div v-for="key in required" :key="key" class="line">
      <p v-if="pending">
        {{ key === 'adult' ? '新增成年用户自主声明。' : documents[key].summary }} ·
        {{ revisions[key] }}
      </p>
      <label>
        <input
          type="checkbox"
          :disabled="!ready"
          :checked="!!checked[key]"
          @change="toggle(key, $event)"
        >
        {{
          key === 'adult'
            ? '我确认已年满 18 周岁'
            : key === 'terms'
              ? '我同意用户服务协议'
              : '我已阅读隐私政策'
        }}
      </label>
      <button v-if="key !== 'adult'" type="button" @click="read(key)">
        查看{{ documents[key].title }}
      </button>
    </div>
    <p>
      首版仅面向成年人，属产品选择。本站未核验实名或年龄。未满 18 周岁请停止使用，误填可<a
        href="/legal#contact"
        target="_blank"
        rel="noopener"
      >联系纠正</a>。
    </p>
    <p>以上确认不包含健康信息、AI 外发或长期记忆授权。</p>
    <a href="/legal/safety" target="_blank" rel="noopener">运动安全与风险提示</a>
    <el-dialog
      v-model="opened"
      append-to-body
      destroy-on-close
      width="min(700px,94vw)"
      top="5vh"
      title="阅读原文"
    >
      <div class="reading" tabindex="0"><LegalArticle :doc="doc" /></div>
      <template #footer><el-button @click="opened = false">关闭并返回</el-button></template>
    </el-dialog>
  </div>
</template>
<style scoped>
.confirmations {
  font-size: 14px;
  line-height: 1.65;
  margin: 14px 0;
  color: #34435c;
}
.line {
  margin: 10px 0;
}
p {
  margin: 6px 0;
}
label {
  font-weight: 600;
  cursor: pointer;
}
input {
  width: 17px;
  height: 17px;
  vertical-align: middle;
  margin: 0 4px 0 0;
}
button,
a {
  padding: 2px 4px;
  color: #164fb2;
  font: inherit;
  background: none;
  border: 0;
  text-decoration: underline;
  cursor: pointer;
}
.reading {
  max-height: 62vh;
  overflow: auto;
  padding: 0 8px;
}
</style>
