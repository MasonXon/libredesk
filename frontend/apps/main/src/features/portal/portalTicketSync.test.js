import { describe, expect, it } from 'vitest'
import { mergePortalTicket } from './portalTicketSync'

describe('mergePortalTicket', () => {
  it('returns the latest ticket when nothing is loaded yet', () => {
    const latest = { reference_number: '123', messages: [{ id: 1 }] }
    expect(mergePortalTicket(null, latest)).toBe(latest)
  })

  it('keeps earlier loaded pages, refreshes matching ids and sorts by id', () => {
    const current = {
      reference_number: '123',
      subject: 'Old subject',
      page: 2,
      total_pages: 3,
      messages: [
        { id: 1, text: 'older' },
        { id: 3, text: 'still here' }
      ]
    }
    const latest = {
      reference_number: '123',
      subject: 'New subject',
      page: 1,
      total_pages: 4,
      messages: [
        { id: 3, text: 'updated' },
        { id: 4, text: 'newest' }
      ]
    }

    expect(mergePortalTicket(current, latest)).toEqual({
      reference_number: '123',
      subject: 'New subject',
      page: 2,
      total_pages: 4,
      messages: [
        { id: 1, text: 'older' },
        { id: 3, text: 'updated' },
        { id: 4, text: 'newest' }
      ]
    })
  })
})
