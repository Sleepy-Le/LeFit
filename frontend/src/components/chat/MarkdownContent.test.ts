import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'

import MarkdownContent from './MarkdownContent.vue'

describe('MarkdownContent', () => {
  it('renders markdown while removing scripts and unsafe links', () => {
    const wrapper = mount(MarkdownContent, {
      props: {
        content:
          '**粗体**\n\n<script>alert(1)</script>\n\n[x](javascript:alert(1))\n\n<img src=x onerror=alert(1)>',
      },
    })

    const html = wrapper.html()
    expect(html).toContain('<strong>粗体</strong>')
    expect(html).not.toContain('<script')
    expect(html).not.toContain('href="javascript:')
    expect(html).not.toContain('<img')
  })

  it('never loads images or navigates to model supplied links', () => {
    const wrapper = mount(MarkdownContent, {
      props: {
        content: '[标题](https://invalid.example) ![图](https://invalid.example/p) a.example.com',
      },
    })
    expect(wrapper.find('a,img').exists()).toBe(false)
  })

  it('keeps long addresses inert, escaped and keyboard accessible', () => {
    const url = 'https://example.invalid/?q=' + 'x'.repeat(80) + '&name="hi"'
    const wrapper = mount(MarkdownContent, { props: { content: url } })
    expect(wrapper.get('.plain-url').text()).toBe(url)
    expect(wrapper.get('.plain-url').attributes('tabindex')).toBe('0')
    expect(wrapper.find('a,img').exists()).toBe(false)
  })

  it('renders code blocks', () => {
    const wrapper = mount(MarkdownContent, {
      props: { content: '```\nconst x = 1\n```' },
    })

    expect(wrapper.html()).toContain('<pre>')
    expect(wrapper.text()).toContain('const x = 1')
  })
})
