<script setup lang="ts">
import DOMPurify from 'dompurify'
import MarkdownIt from 'markdown-it'
import { computed } from 'vue'

const props = defineProps<{ content: string }>()

const markdown = new MarkdownIt({
  html: false,
  linkify: false,
  breaks: true,
})

// Navigation is supplied exclusively by verified sources and local record routes.
markdown.disable(['link', 'image', 'autolink'])

// Keep long URLs inert and scroll them inside the message.
markdown.renderer.rules.text = (tokens, index) => {
  const text = tokens[index]?.content ?? ''
  return text
    .split(/(https?:\/\/[^\s<>]{36,})/gi)
    .map((part, i) => {
      const safe = markdown.utils.escapeHtml(part)
      return i % 2 ? '<span class="plain-url" tabindex="0">' + safe + '</span>' : safe
    })
    .join('')
}

const rendered = computed(() => DOMPurify.sanitize(markdown.render(props.content)))
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html -- sanitized by DOMPurify -->
  <div class="markdown-content" v-html="rendered" />
</template>

<style scoped>
.markdown-content {
  overflow-wrap: anywhere;
  line-height: 1.75;
}

.markdown-content :deep(p) {
  margin: 0 0 8px;
}

.markdown-content :deep(p:last-child) {
  margin-bottom: 0;
}

.markdown-content :deep(pre) {
  overflow-x: auto;
  padding: 12px;
  border-radius: 8px;
  background: #f4f6f8;
}

.markdown-content :deep(code) {
  padding: 1px 4px;
  border-radius: 4px;
  background: #f4f6f8;
  font-family: Consolas, 'Courier New', monospace;
}

.markdown-content :deep(pre code) {
  padding: 0;
  background: transparent;
}

.markdown-content :deep(ul),
.markdown-content :deep(ol) {
  padding-left: 22px;
}

.markdown-content :deep(blockquote) {
  margin: 8px 0;
  padding-left: 12px;
  color: #606266;
  border-left: 3px solid #dcdfe6;
}

.markdown-content :deep(a) {
  color: var(--lf-action);
}
.markdown-content :deep(table) {
  display: block;
  overflow: auto;
  max-width: 100%;
  border-collapse: collapse;
}
.markdown-content :deep(:is(th, td)) {
  border: 1px solid var(--lf-line);
  padding: 6px 10px;
  min-width: 7em;
  text-align: left;
}
.markdown-content :deep(th) {
  background: var(--lf-tint);
}
.markdown-content :deep(.plain-url) {
  display: inline-block;
  max-width: 100%;
  overflow-x: auto;
  white-space: nowrap;
  vertical-align: bottom;
}
</style>
