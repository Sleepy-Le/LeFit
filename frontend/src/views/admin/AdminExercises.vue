<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { catalog, saveExercise } from '@/api/equipment'
import { toApiError } from '@/api/errors'
import type { Catalog, Exercise, ExerciseForm, EquipmentStatus } from '@/types/equipment'
function equipmentNames(x:Exercise){return x.equipment?.map(e=>e.name).join('、')}
const data = ref<Catalog>({ items: [], muscles: [] })
const loading = ref(true),
  error = ref(''),
  saving = ref(false),
  opened = ref(false)
const current = ref<Exercise>()
const aliases = ref('')
const form = ref<ExerciseForm>()
async function load() {
  loading.value = true
  error.value = ''
  try {
    data.value = await catalog(true)
  } catch (e) {
    error.value = toApiError(e).message
  } finally {
    loading.value = false
  }
}
function edit(x?: Exercise) {
  current.value = x
  aliases.value = x?.aliases.join('、') ?? ''
  form.value = {
    name: x?.name ?? '',
    aliases: [],
    primary_muscles: [...(x?.primary_muscles ?? [])],
    secondary_muscles: [...(x?.secondary_muscles ?? [])],
    pattern: x?.pattern ?? '',
    bodyweight: x?.bodyweight ?? false,
    steps: x?.steps ?? '',
    source: x?.source ?? '',
    status: 'draft',
  }
  opened.value = true
}
async function save(status: EquipmentStatus) {
  const f = form.value
  if (!f || saving.value) return
  if (
    !f.name.trim() ||
    !f.primary_muscles.length ||
    !f.pattern.trim() ||
    !f.source.trim() ||
    !f.steps.trim()
  ) {
    ElMessage.warning('请补全名称、主肌群、动作模式、教学步骤和来源')
    return
  }
  saving.value = true
  try {
    await saveExercise(
      {
        ...f,
        aliases: aliases.value
          .split(/[、，,]/)
          .map((s) => s.trim())
          .filter(Boolean),
        status,
      },
      current.value?.id,
    )
    opened.value = false
    ElMessage.success(status === 'draft' ? '已保存草稿' : '动作已发布')
    await load()
  } catch (e) {
    ElMessage.error(toApiError(e).message)
  } finally {
    saving.value = false
  }
}
onMounted(load)
</script>
<template>
  <section class="page">
    <router-link to="/admin/equipment">← 器械管理</router-link>
    <h1>标准动作</h1>
    <p>先保存动作，再到器械编辑页关联。非徒手动作还需有已发布的关联器械，用户才能看到。</p>
    <el-skeleton v-if="loading" animated />
    <el-result v-else-if="error" :title="error">
      <template #extra><el-button @click="load">重试</el-button></template>
    </el-result>
    <template v-else>
      <el-button type="primary" @click="edit()">新建动作</el-button>
      <el-table :data="data.items" empty-text="暂无动作，请新建或导入草稿">
        <el-table-column prop="name" label="动作名称" />
        <el-table-column label="可用方式">
          <template #default="{ row }">
            {{ row.bodyweight ? '徒手 ' : ''
            }}{{ equipmentNames(row) }}
          </template>
        </el-table-column>
        <el-table-column label="姿态码">
          <template #default="{ row }">{{ row.pose_code || '无' }}</template>
        </el-table-column>
        <el-table-column label="状态">
          <template #default="{ row }">
            {{
              row.status === 'draft' ? '草稿' : '已发布'
            }}
          </template>
        </el-table-column>
        <el-table-column label="管理">
          <template #default="{ row }">
            <el-button @click="edit(row)">编辑</el-button>
          </template>
        </el-table-column>
      </el-table>
    </template>
    <el-dialog v-model="opened" title="标准动作资料" width="680px" :close-on-click-modal="false">
      <el-form v-if="form" label-position="top" @submit.prevent>
        <el-form-item required label="名称">
          <el-input v-model="form.name" :readonly="!!current?.pose_code" maxlength="100" />
        </el-form-item>
        <el-form-item label="别名（用顿号分隔）"><el-input v-model="aliases" /></el-form-item>
        <el-form-item required label="动作模式（只有模式相同且主肌群重合才会互相推荐）">
          <el-input v-model="form.pattern" placeholder="例如 水平推" maxlength="64" />
        </el-form-item>
        <el-form-item required label="主要肌群">
          <el-select v-model="form.primary_muscles" multiple>
            <el-option
              v-for="m in data.muscles"
              :key="m.code"
              :value="m.code"
              :label="m.name"
              :disabled="form.secondary_muscles.includes(m.code)"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="次要肌群">
          <el-select v-model="form.secondary_muscles" multiple>
            <el-option
              v-for="m in data.muscles"
              :key="m.code"
              :value="m.code"
              :label="m.name"
              :disabled="form.primary_muscles.includes(m.code)"
            />
          </el-select>
        </el-form-item>
        <el-checkbox v-model="form.bodyweight">可徒手完成</el-checkbox>
        <el-form-item required label="教学步骤">
          <el-input v-model="form.steps" type="textarea" :rows="3" maxlength="3000" />
        </el-form-item>
        <el-form-item required label="资料来源">
          <el-input v-model="form.source" maxlength="500" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button :loading="saving" @click="save('draft')">
          {{
            current?.status === 'published' ? '下架并存为草稿' : '保存草稿'
          }}
        </el-button>
        <el-button :loading="saving" type="primary" @click="save('published')">
          核实后发布
        </el-button>
      </template>
    </el-dialog>
  </section>
</template>
