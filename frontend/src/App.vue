<script setup lang="ts">
import { onMounted, onBeforeUnmount } from 'vue'
import { copyMarked } from '@/legal/origin'
import { useAuthStore } from '@/stores/auth'
import SiteFooter from '@/components/legal/SiteFooter.vue'

const auth = useAuthStore()
onMounted(() => document.addEventListener('copy', copyMarked))
onBeforeUnmount(() => document.removeEventListener('copy', copyMarked))
</script>
<template>
  <router-view v-if="!$route.meta.requiresAuth || auth.isAuthenticated" />
  <SiteFooter v-if="$route.name === 'legal'" />
</template>
