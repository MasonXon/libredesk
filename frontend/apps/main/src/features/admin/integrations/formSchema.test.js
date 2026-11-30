// @vitest-environment jsdom
import { describe, test, expect } from 'vitest'
import { createFormSchema } from './formSchema'

const mockT = (key) => key
const schema = createFormSchema(mockT)

const validForm = {
  sync_interval: '60s'
}

describe('Integrations Form Schema', () => {
  test('valid minimal form', () => {
    expect(() => schema.parse(validForm)).not.toThrow()
  })

  test('accepts h/m/s durations', () => {
    for (const interval of ['30s', '5m', '1h']) {
      expect(() => schema.parse({ ...validForm, sync_interval: interval })).not.toThrow()
    }
  })

  test('rejects invalid sync interval', () => {
    for (const interval of ['', '60', '1d', 'abc']) {
      expect(() => schema.parse({ ...validForm, sync_interval: interval })).toThrow()
    }
  })

  test('rejects invalid URLs', () => {
    expect(() => schema.parse({ ...validForm, gitlab_base_url: 'gitlab.example.com' })).toThrow()
    expect(() => schema.parse({ ...validForm, ai_redaction_url: 'not a url' })).toThrow()
  })

  test('accepts empty URLs', () => {
    expect(() => schema.parse({
      ...validForm,
      gitlab_base_url: '',
      ai_redaction_url: ''
    })).not.toThrow()
  })

  test('defaults inbox_id to 0 and coerces input strings', () => {
    expect(schema.parse(validForm).inbox_id).toBe(0)
    expect(schema.parse({ ...validForm, inbox_id: '3' }).inbox_id).toBe(3)
  })

  test('rejects negative inbox_id', () => {
    expect(() => schema.parse({ ...validForm, inbox_id: -1 })).toThrow()
  })

  test('sla warning lead time may be empty or a duration', () => {
    for (const value of ['', '30m', '1h']) {
      expect(() => schema.parse({ ...validForm, sla_warn_before: value })).not.toThrow()
    }
    expect(() => schema.parse({ ...validForm, sla_warn_before: 'abc' })).toThrow()
  })

  test('accepts github sync toggles and tags', () => {
    const parsed = schema.parse({
      ...validForm,
      github_baseline_on_first_run: true,
      github_sync_comments: false,
      github_tags: ['GitHub']
    })
    expect(parsed.github_tags).toEqual(['GitHub'])
    expect(parsed.github_sync_comments).toBe(false)
  })

  test('lists default to empty arrays when omitted', () => {
    const parsed = schema.parse(validForm)
    expect(parsed.gitlab_labels).toEqual([])
    expect(parsed.github_repositories).toEqual([])
    expect(parsed.redaction_terms).toEqual([])
  })

  test('accepts webhook secrets', () => {
    const parsed = schema.parse({
      ...validForm,
      gitlab_webhook_secret: 'gitlab-secret',
      github_webhook_secret: 'github-secret'
    })
    expect(parsed.gitlab_webhook_secret).toBe('gitlab-secret')
    expect(parsed.github_webhook_secret).toBe('github-secret')
  })

  test('accepts full form', () => {
    expect(() => schema.parse({
      sync_interval: '5m',
      gitlab_enabled: true,
      gitlab_base_url: 'https://gitlab.example.com',
      gitlab_token: '',
      gitlab_project: 'group/project',
      gitlab_labels: ['support'],
      gitlab_trigger_tag: '转研发',
      gitlab_webhook_secret: '',
      github_enabled: true,
      github_token: '',
      github_repositories: ['owner/repo'],
      github_tls_insecure: false,
      github_ca_cert: '',
      github_webhook_secret: '',
      redaction_enabled: true,
      redaction_terms: ['secret'],
      ai_redaction_enabled: false,
      ai_redaction_url: '',
      ai_redaction_key: '',
      ai_redaction_model: ''
    })).not.toThrow()
  })
})
