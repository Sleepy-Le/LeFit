<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'

import { ElMessage, ElMessageBox } from 'element-plus'

import {
  createAdminPoseRuleConfig,
  listAdminPoseRuleConfigs,
  publishAdminPoseRuleConfig,
  updateAdminPoseRuleConfig,
} from '@/api/adminPose'
import { toApiError } from '@/api/errors'
import type {
  PoseAction,
  PoseRuleConfigPayload,
  PoseRuleConfigView,
} from '@/types/pose'

const action = ref<PoseAction>('squat')
const configs = ref<PoseRuleConfigView[]>([])
const loading = ref(false)
const saving = ref(false)
const publishingId = ref<number | null>(null)
const error = ref('')

const dialogVisible = ref(false)
const editingId = ref<number | null>(null)
const version = ref('')
const configText = ref('')

const actionLabels: Record<PoseAction, string> = {
  squat: '深蹲',
  pushup: '俯卧撑',
  plank: '平板支撑',
}

const published = computed(() =>
  configs.value.find((item) => item.status === 'published'),
)

async function load(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    configs.value = await listAdminPoseRuleConfigs({ action_type: action.value })
  } catch (err) {
    error.value = toApiError(err).message
    configs.value = []
  } finally {
    loading.value = false
  }
}

function nextVersion(): string {
  const versions = configs.value
    .map((item) => /-v(\d+)$/.exec(item.version)?.[1])
    .filter((value): value is string => Boolean(value))
    .map(Number)
  const next = versions.length > 0 ? Math.max(...versions) + 1 : 1
  return `${action.value}-v${next}`
}

function openCreate(): void {
  const base = published.value ?? configs.value[0]
  if (!base) {
    ElMessage.warning('当前动作没有可复制的规则配置')
    return
  }
  editingId.value = null
  version.value = nextVersion()
  configText.value = JSON.stringify(base.config, null, 2)
  dialogVisible.value = true
}

function openEdit(row: PoseRuleConfigView): void {
  if (row.status !== 'draft') {
    ElMessage.warning('只有草稿可以编辑')
    return
  }
  editingId.value = row.id
  version.value = row.version
  configText.value = JSON.stringify(row.config, null, 2)
  dialogVisible.value = true
}

async function save(): Promise<void> {
  let config: PoseRuleConfigPayload
  try {
    config = JSON.parse(configText.value) as PoseRuleConfigPayload
  } catch {
    ElMessage.error('规则配置不是合法 JSON')
    return
  }
  saving.value = true
  try {
    if (editingId.value === null) {
      await createAdminPoseRuleConfig({ version: version.value.trim(), config })
      ElMessage.success('草稿已创建')
    } else {
      await updateAdminPoseRuleConfig(editingId.value, config)
      ElMessage.success('草稿已保存')
    }
    dialogVisible.value = false
    await load()
  } catch (err) {
    ElMessage.error(toApiError(err).message)
  } finally {
    saving.value = false
  }
}

async function publish(row: PoseRuleConfigView): Promise<void> {
  try {
    await ElMessageBox.confirm(
      `发布 ${row.version} 后，该版本不可修改，旧发布版本将归档。确定发布？`,
      '发布规则版本',
      { type: 'warning', confirmButtonText: '发布', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  publishingId.value = row.id
  try {
    await publishAdminPoseRuleConfig(row.id)
    ElMessage.success('规则版本已发布')
    await load()
  } catch (err) {
    ElMessage.error(toApiError(err).message)
  } finally {
    publishingId.value = null
  }
}

function formatDate(value: string | null): string {
  return value ? new Date(value).toLocaleString('zh-CN') : '—'
}

watch(action, load)

onMounted(load)
</script>

<template>
  <section class="page admin-pose-rules">
    <header class="rules-header">
      <div>
        <h1>姿态规则版本</h1>
        <p>
          发布不可变版本；会话与报告保存 `rule_version`。只允许调整 07A.5.1 的五项默认值以及文案、严重级别和视角要求。
        </p>
      </div>
      <div class="rules-header__actions">
        <el-select v-model="action" style="width: 140px">
          <el-option
            v-for="(label, value) in actionLabels"
            :key="value"
            :label="label"
            :value="value"
          />
        </el-select>
        <el-button type="primary" @click="openCreate">从当前版本建草稿</el-button>
      </div>
    </header>

    <el-alert v-if="error" type="error" :title="error" :closable="false" show-icon />

    <el-card shadow="never">
      <el-table v-loading="loading" :data="configs" size="small">
        <el-table-column label="动作" width="110">
          <template #default="{ row }">{{ actionLabels[row.action_type as PoseAction] }}</template>
        </el-table-column>
        <el-table-column prop="version" label="版本" width="130" />
        <el-table-column label="状态" width="110">
          <template #default="{ row }">
            <el-tag
              :type="row.status === 'published' ? 'success' : row.status === 'draft' ? 'warning' : 'info'"
              size="small"
            >
              {{ row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="发布时间" width="190">
          <template #default="{ row }">{{ formatDate(row.published_at) }}</template>
        </el-table-column>
        <el-table-column label="创建时间" width="190">
          <template #default="{ row }">{{ formatDate(row.created_at) }}</template>
        </el-table-column>
        <el-table-column label="操作">
          <template #default="{ row }">
            <el-button
              v-if="row.status === 'draft'"
              text
              type="primary"
              @click="openEdit(row)"
            >
              编辑
            </el-button>
            <el-button
              v-if="row.status === 'draft'"
              text
              type="success"
              :loading="publishingId === row.id"
              @click="publish(row)"
            >
              发布
            </el-button>
            <span v-if="row.status !== 'draft'" class="rules-readonly">不可修改</span>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog
      v-model="dialogVisible"
      :title="editingId === null ? '新建规则草稿' : '编辑规则草稿'"
      width="760px"
    >
      <el-form label-width="90px">
        <el-form-item label="版本号">
          <el-input v-model="version" :disabled="editingId !== null" placeholder="squat-v2" />
        </el-form-item>
        <el-form-item label="配置 JSON">
          <el-input
            v-model="configText"
            type="textarea"
            :rows="22"
            spellcheck="false"
            class="rules-json"
          />
        </el-form-item>
      </el-form>
      <el-alert
        type="info"
        :closable="false"
        show-icon
        title="服务端会校验 07A.4–07A.5.1 的固定常量；计数、深度、持续帧数等写死值不能通过后台修改。"
      />
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存草稿</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.admin-pose-rules {
  max-width: 1080px;
}

.rules-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 18px;
}

.rules-header h1 {
  margin: 0 0 4px;
}

.rules-header p {
  max-width: 680px;
  margin: 0;
  color: #909399;
  font-size: 13px;
  line-height: 1.6;
}

.rules-header__actions {
  display: flex;
  gap: 10px;
}

.rules-readonly {
  color: #c0c4cc;
  font-size: 12px;
}

.rules-json :deep(textarea) {
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px;
  line-height: 1.5;
}
</style>