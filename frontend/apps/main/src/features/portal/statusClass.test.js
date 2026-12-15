import { describe, expect, it } from 'vitest'
import { portalStatusLabel } from './statusClass'

const labels = {
  'zh-CN': {
    'portal.status.open': '处理中',
    'portal.status.waiting': '等待您的回复',
    'portal.status.resolved': '已解决'
  },
  'en-US': {
    'portal.status.open': 'In progress',
    'portal.status.waiting': 'Awaiting your reply',
    'portal.status.resolved': 'Resolved'
  }
}
let locale = 'zh-CN'
const t = (key) => labels[locale][key]

describe('portalStatusLabel', () => {
  it('localizes backend labels from the other locale', () => {
    locale = 'zh-CN'
    expect(portalStatusLabel(t, 'open', 'In progress')).toBe('处理中')
    expect(portalStatusLabel(t, 'waiting', 'Awaiting your reply')).toBe('等待您的回复')

    locale = 'en-US'
    expect(portalStatusLabel(t, 'resolved', '已解决')).toBe('Resolved')
  })

  it('keeps admin custom labels', () => {
    locale = 'zh-CN'
    expect(portalStatusLabel(t, 'open', 'We are on it')).toBe('We are on it')
  })
})
