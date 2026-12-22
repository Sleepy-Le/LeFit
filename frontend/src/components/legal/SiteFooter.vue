<script setup lang="ts">
import { failed, loadSite, site } from '@/legal/site'
</script>
<template>
  <footer>
    <a href="/legal" target="_blank" rel="noopener">法律与帮助 · 投诉与隐私请求</a>
    <div v-if="failed" role="alert">
      站点信息加载失败 <button type="button" @click="loadSite">重试加载</button>
    </div>
    <template v-if="site">
      <div v-if="site.operator || site.email">{{ site.operator }} {{ site.email }}</div>
      <a
        v-if="site.icp"
        href="https://beian.miit.gov.cn/"
        target="_blank"
        rel="noopener noreferrer"
      >{{ site.icp }}</a>
      <a
        v-if="site.public_security_record"
        :href="site.public_security_record.url"
        target="_blank"
        rel="noopener noreferrer"
      >
        <img :src="site.public_security_record.icon" width="18" height="18" alt="">{{
          site.public_security_record.number
        }}
      </a>
    </template>
  </footer>
</template>
<style scoped>
footer {
  text-align: center;
  padding: 16px max(16px, env(safe-area-inset-right)) max(16px, env(safe-area-inset-bottom)) max(16px, env(safe-area-inset-left));
  color: var(--lf-muted, #415572);
  line-height: 1.8;
  overflow-wrap: anywhere;
  font-size: 14px;
}
a {
  display: flex;
  align-items: center;
  min-height: 44px;
  max-width: 100%;
  width: fit-content;
  margin: auto;
  text-decoration: underline;
}
img {
  vertical-align: middle;
}
</style>
