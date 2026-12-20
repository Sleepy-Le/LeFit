<script setup lang="ts">
const messages = {
  chat: 'AI 建议可能有误，不能替代诊疗。请勿发送病历或私密照片。胸痛、严重呼吸困难或晕厥时请立即停止运动并寻求紧急救助。',
  plan: '采纳前请核对动作和负荷，遵循医嘱。AI 无法确认你当前的身体状况。',
  training: '先检查场地和负荷。疼痛、胸闷或眩晕时立即停止，必要时就医，紧急时求助。',
  camera: '视频仅在浏览器分析，上传判定事件与统计生成报告。相机角度、遮挡和光线会影响识别。姿态评分不能证明动作安全，可改用手动记录。',
  photo: '拍摄前避开人脸和隐私信息。可跳过拍照，改用手动录入。',
  upload: '照片将上传并用于识别，结果仅供参考。请移除隐私信息，也可取消后手填。',
  result: '食物、份量和营养值均为估算，请核对后保存。勿据此判断过敏原或调整用药。',
}
defineProps<{ kind: keyof typeof messages }>()
</script>
<template>
  <div class="risk-notice" :data-risk="kind">
    <strong>{{ messages[kind] }}</strong>
    <a href="/legal/safety" target="_blank" rel="noopener">风险提示全文</a>
  </div>
</template>
<style scoped>
.risk-notice {
  box-sizing: border-box;
  min-width: 0;
  width: 100%;
  padding: 9px 12px;
  margin: 8px 0 12px;
  background: #fff4df;
  border-left: 4px solid #ad5206;
  border-radius: 5px;
  color: #713700;
  font-size: 15px;
  line-height: 1.65;
  overflow-wrap: anywhere;
  text-align: left;
}
.risk-notice a {
  display: inline-block;
  color: #144ba0;
  text-decoration: underline;
  margin-left: 4px;
}
</style>
