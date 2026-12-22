import { computed, ref } from 'vue'
import axios from 'axios'
import { edition } from './2026-12-18'

import { updated } from './privacy22'

const safetyEdition = {
  ...updated,
  ai: { ...updated.ai, sections: [
    ...updated.ai.sections,
    ['结果核对与反馈', 'AI 生成、AI 估算和 AI 辅助修订会在内容旁说明。训练量、周历调课和姿态评分来自规则，历史来源不明时标为未知。审核可能拦错或漏过。请保留标识及编号，通过结果旁的举报、误判申诉或反馈联系人工。邮件默认不含正文，由你决定是否补充必要的信息。'],
    ['运动中出现危险信号', '出现胸痛、严重呼吸困难或晕厥，请立即停止运动并寻求紧急救助。请勿等待 AI 回复。'],
  ] },
}
const rightsEdition = {
  ...safetyEdition,
  privacy: { ...updated.privacy, sections: [
    ['本人数据权利', '在个人中心的隐私与安全页可导出副本、单独撤回、删除指定记录、清空记忆或注销。可在档案页补充、更正，也可通过隐私申请限制处理或请求人工协助。敏感操作须核对当前密码。下载许可十分钟有效，可提前撤销。已下载的副本由你保管。'],
    ['工单和注销', '仅收集主动提交的类型、说明、账号关联及处理时间、答复。仅本人和处理人员可查。请勿提交证件、密码和完整对话。注销永久删除账号及关联业务记录和工单。保留必要的内部编号、回执及清理进度用于重试和恢复核对。上传凭证最长一小时，读地址最长十五分钟，窗口后再次清理。处理商与备份删除需另核实，暂不能删除或依法留存的资料仅存储和采取必要保护措施，到期清除。无法登录或查询注销进度可联系下方邮箱。'],
    ...updated.privacy.sections,
  ] },
}
const operationsEdition = {
  ...rightsEdition,
  privacy: { ...rightsEdition.privacy,
    summary: '本次补充安全日志的范围、用途与留存期限。阅读或确认本政策不会开启可选授权。',
    sections: [
      ['安全与运维', '为防止滥用、排查故障与核实操作，入口按网络地址短时限流，记录请求编号、时间、操作类别、响应状态和耗时。授权及管理审计另记必要的内部编号。相关网络日志按规定至少留存六个月，限制访问，到期复核清理。该期限不适用于全部聊天、照片或健康记录。'],
      ...rightsEdition.privacy.sections,
    ],
  },
}
export const snapshots = { '2026-12-18': edition, '2026-12-18.22': updated, '2026-12-18.23': safetyEdition, '2026-12-19.24': rightsEdition, '2026-12-19.25': operationsEdition }
export const current = '2026-12-19.25'
export type DocumentKey = keyof typeof edition
export const kinds = ['terms', 'privacy', 'adult'] as const
export type Kind = (typeof kinds)[number]
export type Versions = Partial<Record<Kind, string>>
export const revisions: Record<Kind, string> = { terms: '2026-12-18', privacy: '2026-12-19.25', adult: '2026-12-18' }

interface RecordLink {
  number: string
  url: string
  icon: string
}
interface Site {
  feedback?: string
  operator: string
  email: string
  icp: string
  versions: Versions
  public_security_record?: RecordLink
}

export function trustedRecord(r?: RecordLink) {
  const code = /^\p{Script=Han}{1,3}公网安备 *([0-9]{14}) *号$/u.exec(r?.number ?? '')?.[1]
  if (
    code &&
    r?.url === 'https://beian.mps.gov.cn/#/query/webSearch?code=' + code &&
    r.icon === '/record.png'
  )
    return r
}

export const site = ref<Site>()
export const failed = ref(false)
export const compatible = computed(() =>
  kinds.every((k) => site.value?.versions[k] === revisions[k]),
)
let generation = 0
export async function loadSite() {
  const id = ++generation
  failed.value = false
  site.value = undefined
  try {
    const { data } = await axios.get('/api/v1/public/site', { timeout: 8000 })
    if (id !== generation) return
    const s: Site = data.data
    if (data.code !== 0 || !s?.versions || kinds.some((k) => !s.versions[k])) throw new Error()
    site.value = {
      operator: s.operator,
      feedback: s.feedback,
      email: s.email,
      icp: s.icp,
      versions: s.versions,
      public_security_record: trustedRecord(s.public_security_record),
    }
  } catch {
    if (id === generation) failed.value = true
  }
}
