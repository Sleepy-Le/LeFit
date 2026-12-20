<script setup lang="ts">
import LegalArticle from '@/components/legal/LegalArticle.vue'
</script>
<template>
  <main>
    <a href="/">返回 LeFit</a>
    <h1>法律与帮助</h1>
    <LegalArticle
      :doc="$route.params.doc?.toString()"
      :version="$route.params.version?.toString()"
    />
  </main>
</template>
<style scoped>
main {
  max-width: 800px;
  margin: auto;
  background: white;
  padding: clamp(18px, 4vw, 48px);
}
a {
  text-decoration: underline;
  color: #174ea6;
}
</style>
