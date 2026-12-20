<script setup lang="ts">
import { computed } from 'vue'
import { snapshots, current, site, type DocumentKey } from '@/legal/site'
const props = defineProps<{ doc?: string; version?: string }>()
const revision = computed(() => props.version || current)
const article = computed(() => {
  const list = snapshots[revision.value as keyof typeof snapshots]
  if (
    list &&
    Object.hasOwn(snapshots, revision.value) &&
    props.doc &&
    Object.hasOwn(list, props.doc)
  )
    return list[props.doc as DocumentKey]
  return undefined
})
</script>
<template>
  <article>
    <template v-if="article">
      <h2>{{ article.title }}</h2>
      <p>适用版本 {{ revision }} · 生效日 {{ revision.slice(0, 10) }} {{ version ? '· 历史快照' : '' }}</p>
      <strong>{{ article.summary }}</strong>
      <section v-for="[heading, body] in article.sections" :key="heading">
        <h3>{{ heading }}</h3>
        <p
          :class="{
            important:
              doc === 'safety' ||
              [
                '重要限制',
                '暂停与申诉',
                '未成年人',
                '外部处理与选择',
                '账号与资格',
                '识别和核对',
              ].includes(heading),
          }"
        >
          {{ body }}
        </p>
      </section>
      <nav>
        历史快照
        <a
          v-for="(_, date) in snapshots"
          :key="date"
          :href="'/legal/' + doc + '/' + date"
          target="_blank"
          rel="noopener"
        >{{ date }}</a>
      </nav>
    </template>
    <p v-else-if="doc" role="alert">未找到指定文件或版本，请选择下列现行文件。</p>
    <h3 id="contact">反馈与权利请求</h3>
    <p v-if="site?.operator">运营者 {{ site.operator }}</p>
    <p v-if="site?.email">
      请联系 <a :href="'mailto:' + site.email">{{ site.email }}</a>
    </p>
    <p v-else>当前无法显示联系邮箱，请稍后重新加载站点信息。</p>
    <p>
      邮件主题请注明条款解释、投诉、举报、申诉、未成年人纠正或隐私请求。请仅提供必要信息，勿附密码、证件或病历。无法登录也可通过邮件申请。注销进度请提供回执。收到后由人工核实、处理并答复。{{ site?.feedback || "反馈期限尚未公布。" }}紧急情况请直接寻求紧急救助。
    </p>
    <nav>
      <a
        v-for="(item, key) in snapshots[current]"
        :key="key"
        :href="'/legal/' + key"
        target="_blank"
        rel="noopener"
      >{{ item.title }}</a>
    </nav>
  </article>
</template>
<style scoped>
article {
  color: #24344c;
  font-size: 16px;
  line-height: 1.8;
  overflow-wrap: anywhere;
}
h3 {
  margin-bottom: 4px;
  font-size: 17px;
}
p {
  margin: 4px 0 16px;
  color: inherit;
}
.important {
  padding: 12px;
  background: #fff3db;
  color: #713300;
  font-weight: 600;
}
nav {
  display: flex;
  gap: 6px 18px;
  flex-wrap: wrap;
}
a {
  color: #174ea6;
  text-decoration: underline;
}
</style>
