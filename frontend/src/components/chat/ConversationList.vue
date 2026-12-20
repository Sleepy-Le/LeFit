<script setup lang="ts">
import type { ChatSession } from '@/types/chat'

const props = defineProps<{
  sessions: ChatSession[]
  activeId: number | null
  archived: boolean
  loading: boolean
  writable: boolean
  busy: boolean
  cooling: boolean
}>()

const emit = defineEmits<{
  select: [sessionId: number]
  create: []
  toggleArchived: []
  pin: [session: ChatSession]
  rename: [session: ChatSession]
  archive: [session: ChatSession]
  delete: [session: ChatSession]
}>()

function titleOf(session: ChatSession): string {
  return session.title.trim() || '新对话'
}

function formatTime(value: string | null): string {
  if (!value) {
    return ''
  }
  return new Date(value).toLocaleString('zh-CN', {
    timeZone: 'Asia/Shanghai',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function handleCommand(command: string | number | object, session: ChatSession): void {
  switch (String(command)) {
    case 'pin':
      emit('pin', session)
      break
    case 'rename':
      emit('rename', session)
      break
    case 'archive':
      emit('archive', session)
      break
    case 'delete':
      emit('delete', session)
      break
  }
}
</script>

<template>
  <aside class="conversations">
    <div class="conversations__header">
      <span class="conversations__title">{{ props.archived ? '归档会话' : '会话' }}</span>
      <el-button
        v-if="writable"
        type="primary"
        size="small"
        :disabled="props.archived || busy || cooling"
        @click="$emit('create')"
      >
        新建
      </el-button>
      <router-link v-else to="/privacy">查看授权</router-link>
    </div>

    <el-scrollbar class="conversations__list">
      <el-skeleton v-if="props.loading" :rows="4" animated />
      <div v-else-if="props.sessions.length === 0" class="conversations__empty">
        {{
          props.archived ? '没有归档会话' : !writable ? '暂无会话' : '还没有会话，点击“新建”开始。'
        }}
      </div>
      <template v-else>
        <div
          v-for="session in props.sessions"
          :key="session.id"
          class="conversation"
          :class="{ 'conversation--active': session.id === props.activeId }"
          @click="$emit('select', session.id)"
        >
          <div class="conversation__top">
            <button
              class="conversation__name"
              :aria-current="session.id === activeId"
              @click.stop="$emit('select', session.id)"
            >
              {{ titleOf(session) }}
            </button>
            <el-dropdown trigger="click" @command="handleCommand($event, session)" @click.stop>
              <el-button aria-label="会话操作" :disabled="busy" text size="small" @click.stop>
                ⋯
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item v-if="writable" command="pin">
                    {{ session.pinned ? '取消置顶' : '置顶' }}
                  </el-dropdown-item>
                  <el-dropdown-item v-if="writable" command="rename">重命名</el-dropdown-item>
                  <el-dropdown-item v-if="writable" command="archive">
                    {{ session.archived ? '取消归档' : '归档' }}
                  </el-dropdown-item>
                  <el-dropdown-item command="delete" :divided="writable">删除</el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
          <p class="conversation__preview">
            {{ session.last_message_preview || '暂无消息' }}
          </p>
          <div class="conversation__meta">
            <el-tag v-if="session.pinned" size="small" type="warning">置顶</el-tag>
            <span>{{ formatTime(session.last_message_at || session.updated_at) }}</span>
          </div>
        </div>
      </template>
    </el-scrollbar>

    <div class="conversations__footer">
      <el-button text @click="$emit('toggleArchived')">
        {{ props.archived ? '返回会话' : '查看归档' }}
      </el-button>
    </div>
  </aside>
</template>

<style scoped>
.conversations {
  display: flex;
  width: 290px;
  flex-direction: column;
  border-right: 1px solid #ebeef5;
  background: #fff;
}

.conversations__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 16px;
  border-bottom: 1px solid #ebeef5;
}

.conversations__title {
  font-weight: 600;
}

.conversations__list {
  flex: 1;
}

.conversations__empty {
  padding: 24px 16px;
  color: #536458;
  font-size: 14px;
}

.conversation {
  padding: 12px 16px;
  border-bottom: 1px solid #f2f3f5;
  cursor: pointer;
}

.conversation:hover,
.conversation--active {
  background: var(--lf-tint);
}

.conversation__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.conversation__name {
  overflow: hidden;
  font-size: 14px;
  font-weight: 600;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.conversation__preview {
  overflow: hidden;
  margin: 4px 0;
  color: #536458;
  font-size: 12px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.conversation__meta {
  display: flex;
  align-items: center;
  gap: 8px;
  color: #536458;
  font-size: 11px;
}

.conversations__footer {
  padding: 10px 16px;
  border-top: 1px solid #ebeef5;
}
.conversations {
  height: 100%;
  max-width: 100%;
  background: var(--lf-bg);
}
.conversations__list {
  min-height: 0;
}
.conversation {
  margin: 6px 8px;
  border-radius: 16px;
  padding: 6px 12px 12px;
}
.conversation--active {
  box-shadow: inset 3px 0 var(--lf-sage);
}
.conversation__name {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--lf-pine);
  text-align: left;
  cursor: pointer;
  flex: 1;
  min-height: 44px;
  font-size: 16px;
}
.conversations .el-button {
  min-width: 44px;
  min-height: 44px;
  border-radius: 14px;
}
.conversation__meta,
.conversation__preview {
  font-size: 13px;
}
</style>
