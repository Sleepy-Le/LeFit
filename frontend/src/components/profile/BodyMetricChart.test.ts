import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'

import BodyMetricChart from './BodyMetricChart.vue'
import type { BodyMetric } from '@/types/profile'

function metric(id: number, weight: number, recordedAt: string): BodyMetric {
  return {
    id,
    weight_kg: weight,
    body_fat_pct: null,
    recorded_at: recordedAt,
  }
}

describe('BodyMetricChart', () => {
  it('shows an empty state without weight data', () => {
    const wrapper = mount(BodyMetricChart, { props: { items: [] } })

    expect(wrapper.find('[data-testid="metric-chart-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="metric-chart"]').exists()).toBe(false)
  })

  it('renders one point without a polyline', () => {
    const wrapper = mount(BodyMetricChart, {
      props: { items: [metric(1, 80, '2026-12-01T08:00:00Z')] },
    })

    expect(wrapper.find('[data-testid="metric-chart"]').exists()).toBe(true)
    expect(wrapper.findAll('circle')).toHaveLength(1)
    expect(wrapper.find('polyline').exists()).toBe(false)
  })

  it('renders a line for multiple weight points ordered by time', () => {
    const wrapper = mount(BodyMetricChart, {
      props: {
        items: [
          metric(2, 79, '2026-12-02T08:00:00Z'),
          metric(1, 80, '2026-12-01T08:00:00Z'),
        ],
      },
    })

    expect(wrapper.findAll('circle')).toHaveLength(2)
    const polyline = wrapper.find('polyline')
    expect(polyline.exists()).toBe(true)
    const points = polyline.attributes('points') ?? ''
    const [firstX] = points.split(' ')[0].split(',')
    const [secondX] = points.split(' ')[1].split(',')
    expect(Number(firstX)).toBeLessThan(Number(secondX))
  })
})