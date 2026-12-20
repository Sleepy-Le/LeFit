<script setup lang="ts">
import { ref } from 'vue'
import { Lock, View, Hide } from '@element-plus/icons-vue'
const model = defineModel<string>({ required: true })
const visible = ref(false)
</script>
<template>
  <el-input v-model="model" :prefix-icon="Lock" :type="visible ? 'text' : 'password'">
    <template #suffix>
      <button
        type="button"
        :aria-label="visible ? '隐藏密码' : '显示密码'"
        @mousedown.prevent
        @click="visible = !visible"
      >
        <el-icon><Hide v-if="visible" /><View v-else /></el-icon>
      </button>
    </template>
  </el-input>
</template>
<style scoped>
button {
  cursor: pointer;
  color: #162a1d;
  background: none;
  border: none;
  display: grid;
  place-items: center;
  width: 44px;
  height: 44px;
  font-size: 21px;
}
</style>
