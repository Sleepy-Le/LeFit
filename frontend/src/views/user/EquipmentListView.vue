<script setup lang="ts">
import { computed, ref, watch, nextTick, onBeforeUnmount } from 'vue'
import { useRoute, useRouter, onBeforeRouteLeave } from 'vue-router'
import { catalog, listCategories, listEquipment } from '@/api/equipment'
import { toApiError } from '@/api/errors'
import EquipmentCard from '@/components/equipment/EquipmentCard.vue'
import ExercisePanel from '@/components/equipment/ExercisePanel.vue'
import type { Catalog, EquipmentCategory, EquipmentCard as Card } from '@/types/equipment'
const route = useRoute(),
  router = useRouter()
const loading = ref(true),
  error = ref(''),
  items = ref<Card[]>([]),
  categories = ref<EquipmentCategory[]>([])
const data = ref<Catalog>({ items: [], muscles: [] })
const query = ref(''),
  muscle = ref(''),
  category = ref<number>(),
  page = ref(1),
  total = ref(0)
const size = 12
const actions = computed(() => route.query.tab === 'actions')
const matching = computed(() =>
  data.value.items.filter((x) => {
    const codes = [...x.primary_muscles, ...x.secondary_muscles]
    const words = [
      x.name,
      ...x.aliases,
      ...data.value.muscles
        .filter((m) => codes.includes(m.code))
        .flatMap((m) => [m.name, ...m.aliases]),
    ]
    return (
      (!muscle.value || codes.includes(muscle.value)) &&
      words.some((w) => w.toLowerCase().includes(String(route.query.query ?? '').toLowerCase()))
    )
  }),
)
const expanded = ref(history.state?.filtersOpen === true)
const filters = computed(
  () =>
    [
      route.query.query,
      categories.value.find((c) => c.id === category.value)?.name,
      data.value.muscles.find((m) => m.code === muscle.value)?.name,
    ]
      .filter(Boolean)
      .join(' · ') || '全部分类与肌群',
)
let token = 0
onBeforeUnmount(() => {
  token++
})
onBeforeRouteLeave((to) => {
  if (to.name === 'equipment-detail')
    history.replaceState(
      { ...history.state, catalogY: window.scrollY, filtersOpen: expanded.value },
      '',
    )
})
let restore = history.state?.catalogY

async function load() {
  const seq = ++token
  loading.value = true
  error.value = ''
  query.value = String(route.query.query ?? '')
  muscle.value = String(route.query.muscle ?? '')
  category.value = Number(route.query.category_id) || undefined
  page.value = Number(route.query.page) || 1
  try {
    const [groups, index, result] = await Promise.all([
      listCategories(),
      catalog(),
      actions.value
        ? null
        : listEquipment({
            category_id: category.value,
            query: query.value,
            muscle: muscle.value,
            page: page.value,
            size,
          }),
    ])
    if (seq !== token) return
    categories.value = groups
    data.value = index
    items.value = result?.items ?? []
    total.value = result?.total ?? 0
  } catch (e) {
    if (seq === token) error.value = toApiError(e).message
  } finally {
    if (seq === token) {
      loading.value = false
      if (typeof restore === 'number' && !error.value) {
        await nextTick()
        if (seq === token) {
          window.scrollTo(0, restore)
          restore = undefined
        }
      }
    }
  }
}
function search(p = 1, tab = actions.value) {
  const next = {
    name: 'equipment-list',
    query: {
      tab: tab ? 'actions' : undefined,
      category_id: tab ? undefined : category.value,
      muscle: muscle.value || undefined,
      query: query.value.trim() || undefined,
      page: p > 1 ? p : undefined,
    },
  }
  if (router.resolve(next).fullPath === route.fullPath) void load()
  else void router.replace(next)
}
function selectMuscle(code: string) {
  muscle.value = code
  search()
}
function reset() {
  category.value = undefined
  query.value = ''
  muscle.value = ''
  search()
}
watch(() => route.fullPath, load, { immediate: true })
</script>
<template>
  <section class="page equipment-page">
    <header class="equipment-header">
      <h1>器械库</h1>
      <el-radio-group
        :model-value="actions"
        aria-label="资料类型"
        @change="search(1, Boolean($event))"
      >
        <el-radio-button :value="false">器械资料</el-radio-button>
        <el-radio-button :value="true">标准动作</el-radio-button>
      </el-radio-group>
    </header>
    <button class="toggle" :aria-expanded="expanded" @click="expanded = !expanded">
      {{ expanded ? '收起筛选' : '筛选' }} · {{ filters }}
    </button>
    <div :class="{ collapsed: !expanded }">
      <form class="search" @submit.prevent="search()">
        <el-input
          v-model="query"
          maxlength="100"
          clearable
          placeholder="输入名称、别名或肌群"
          @clear="search()"
        />
        <el-select
          v-if="!actions"
          v-model="category"
          placeholder="全部分类"
          clearable
          class="category-select"
          @change="search()"
        >
          <el-option v-for="c in categories" :key="c.id" :label="c.name" :value="c.id" />
        </el-select>
        <el-button native-type="submit" type="primary">搜索</el-button>
        <el-button @click="reset">重置</el-button>
      </form>
      <div class="groups" aria-label="目标肌群">
        <el-button
          v-for="m in [{ code: '', name: '全部肌群' }, ...data.muscles]"
          :key="m.code"
          round
          :aria-pressed="muscle === m.code"
          :type="muscle === m.code ? 'primary' : 'default'"
          @click="selectMuscle(m.code)"
        >
          {{ m.name }}
        </el-button>
      </div>
    </div>
    <el-skeleton v-if="loading" :rows="6" animated />
    <el-result v-else-if="error" icon="warning" :title="error">
      <template #extra><el-button @click="load">重试</el-button></template>
    </el-result>
    <ExercisePanel v-else-if="actions" :items="matching" :data="data" />
    <template v-else>
      <p>共 {{ total }} 件器械</p>
      <el-empty v-if="!items.length" description="没有符合条件的已发布器械，可重置筛选后再试。" />
      <div v-else class="equipment-grid">
        <EquipmentCard v-for="item in items" :key="item.id" :equipment="item" />
      </div>
      <el-pagination
        v-if="total > size"
        :current-page="page"
        :page-size="size"
        :total="total"
        :pager-count="5"
        layout="prev, pager, next"
        class="equipment-pagination"
        @current-change="search"
      />
    </template>
  </section>
</template>

<style scoped>
.search,
.groups {
  display: flex;
  gap: 10px;
  margin-bottom: 18px;
}
.groups {
  flex-wrap: wrap;
}
.groups .el-button,
.search .el-button {
  margin: 0;
}
.search .category-select {
  flex: 0 0 200px;
}
.equipment-page {
  max-width: 1080px;
}

.equipment-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 20px;
}

.equipment-header p {
  margin: 0;
}

.category-select {
  width: 200px;
}

.equipment-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 16px;
}

.equipment-pagination {
  justify-content: center;
  margin-top: 20px;
}
.toggle {
  display: none;
}
:deep(.el-radio-button__inner),
:deep(.el-input__wrapper),
:deep(.el-select__wrapper) {
  min-height: 44px;
  align-content: center;
}
@media (max-width: 767px) {
  .toggle {
    display: block;
    text-align: left;
    width: 100%;
    border: 1px solid var(--lf-line);
    background: var(--lf-tint);
    color: var(--lf-pine);
    padding: 12px;
    border-radius: 16px;
    font: inherit;
    overflow-wrap: anywhere;
    margin-bottom: 14px;
  }
  .collapsed {
    display: none;
  }
  .equipment-pagination {
    flex-wrap: wrap;
  }
  .search,
  .equipment-header {
    flex-wrap: wrap;
  }
  .search .category-select {
    flex-basis: 100%;
  }
}
</style>
