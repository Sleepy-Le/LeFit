import { flushPromises, mount } from '@vue/test-utils'
import { it, expect, vi } from 'vitest'
import ElementPlus from 'element-plus'
import { alternatives } from '@/api/equipment'
import type { Exercise } from '@/types/equipment'
import ExercisePanel from './ExercisePanel.vue'
import TrainingPlanCard from '@/components/chat/TrainingPlanCard.vue'

vi.mock('@/api/equipment', () => ({ alternatives: vi.fn() }))

const x: Exercise = {
  id: 11,
  name: '动作甲',
  aliases: ['甲别名'],
  primary_muscles: ['chest'],
  secondary_muscles: [],
  pattern: '推',
  steps: '步骤',
  source: '来源',
  status: 'published',
  pose_code: null,
  equipment: [{ id: 88, name: '器械' }],
  bodyweight: false,
}
const y = { ...x, id: 12, name: '动作乙', bodyweight: true }
const data = { items: [x, y], muscles: [{ code: 'chest', name: '胸肌', aliases: [] }] }
const panel = () =>
  mount(ExercisePanel, { props: { items: [x], data }, global: { plugins: [ElementPlus] } })

it('sends an exercise ID and defaults to bodyweight, then supports retry and empty reasons', async () => {
  const api = vi.mocked(alternatives)
  api
    .mockRejectedValueOnce(new Error())
    .mockResolvedValueOnce({ items: [], reason: '没有可靠替代' })
  const view = panel()
  await view.get('button').trigger('click')
  await view.get('form').trigger('submit')
  await flushPromises()
  expect(api).toHaveBeenCalledWith(11, {
    muscle: 'chest',
    equipment_ids: [],
    avoid_muscles: [],
    exclude_exercise_ids: [],
  })
  expect(view.text()).toContain('重试')
  await view.get('form').trigger('submit')
  await flushPromises()
  expect(view.text()).toContain('没有可靠替代')
  view.unmount()
})

it('discards late alternatives after changing the displayed exercise', async () => {
  let finish!: () => void
  vi.mocked(alternatives).mockReturnValueOnce(
    new Promise((resolve) => {
      finish = () => resolve({ items: [{ exercise: y, reason: '旧结果' }] })
    }),
  )
  const view = panel()
  await view.get('button').trigger('click')
  await view.get('form').trigger('submit')
  await view.setProps({ items: [y] })
  finish()
  await flushPromises()
  expect(view.text()).not.toContain('旧结果')
  expect(view.text()).toContain('可徒手')
  view.unmount()
})

it('shows old plan names without a catalog link', () => {
  const view = mount(TrainingPlanCard, {
    global: { plugins: [ElementPlus] },
    props: {
      plan: {
        schema_version: '1.0',
        cycle_weeks: 4,
        split_type: '全身',
        days: [
          {
            day_index: 1,
            focus: '全身',
            exercises: [
              {
                name: '自定义旧动作',
                equipment_id: 88,
                sets: 1,
                reps: '8',
                duration_seconds: null,
                rpe: 6,
                rest_seconds: 60,
              },
            ],
          },
        ],
        progression: '',
        cautions: [],
        source_chunk_ids: [],
      },
    },
  })
  expect(view.text()).toContain('自定义旧动作')
  expect(view.find('a').exists()).toBe(false)
  view.unmount()
})
