import { mount, flushPromises } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { expect, it } from 'vitest'
import UserNavigation from './UserNavigation.vue'

async function render(path: string) {
  const component = { template: '<div />' }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/home', name: 'home', component },
      { path: '/checkin/:date?', name: 'checkin', component },
      { path: '/checkin/confirm/:fileId', name: 'checkin-confirm', component },
      { path: '/:pathMatch(.*)*', component },
    ],
  })
  await router.push(path)
  const nav = mount(UserNavigation, { global: { plugins: [createPinia(), router] } })
  return { router, nav }
}

it('opens the selected home day and ignores malformed dates', async () => {
  const { nav, router } = await render('/home?date=2020-02-29')
  expect(nav.get('a[href*="section=food"]').attributes('href')).toBe('/checkin/2020-02-29?section=food')
  await router.push('/home?date=2020-02-31')
  expect(nav.get('a[href*="section=journal"]').attributes('href')).toBe('/checkin?section=journal')
  nav.unmount()
})

it('keeps the selected date and independent query values when switching sections', async () => {
  const { nav, router } = await render('/checkin/2026-12-01?source=calendar')
  const current = () => nav.get('nav a.tab[aria-current="page"]').text()
  expect(current()).toBe('手帐')
  await nav.get('a[href*="section=food"]').trigger('click')
  await flushPromises()
  expect(current()).toBe('饮食')
  expect(router.currentRoute.value.path).toBe('/checkin/2026-12-01')
  expect(router.currentRoute.value.query).toEqual({ source: 'calendar', section: 'food' })
  await router.push('/checkin/confirm/7')
  expect(current()).toBe('饮食')
  nav.unmount()
})

it('keeps all grouped destinations and closes disclosures on route changes', async () => {
  const { nav, router } = await render('/equipment/7')
  const training = nav.get('[aria-controls="training-links"]')
  expect(training.classes()).toContain('active')
  await training.trigger('click')
  expect(training.attributes('aria-expanded')).toBe('true')
  expect(nav.findAll('.popover a').map((link) => link.attributes('href'))).toEqual([
    '/workout', '/cycles', '/pose', '/equipment', '/profile', '/privacy', '/memories', '/privacy#rights', '/privacy#tickets', '/legal',
  ])
  await router.push('/profile/edit')
  expect(training.attributes('aria-expanded')).toBe('false')
  expect(nav.get('[aria-controls="account-links"]').classes()).toContain('active')
  await nav.get('[aria-controls="account-links"]').trigger('click')
  await nav.get('#account-links button').trigger('click')
  expect(nav.emitted('logout')).toHaveLength(1)
  nav.unmount()
})
