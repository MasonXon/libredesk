// @vitest-environment jsdom
import { describe, expect, test } from 'vitest'
import { buildIntegrationPayload, createFormSchema } from './formSchema'

const mockT = (key) => key

const baseForm = {
  name: 'Production',
  enabled: true,
  sync_interval: '60s'
}

const issuePaths = (result) => result.error.issues.map((issue) => issue.path[0])

describe('Integrations Form Schema', () => {
  test('accepts a valid GitLab integration', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    const result = schema.safeParse({
      ...baseForm,
      projects: ['group/project'],
      api_token: 'token'
    })
    expect(result.success).toBe(true)
  })

  test('requires GitLab projects and token when enabled on create', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    const result = schema.safeParse(baseForm)
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toEqual(expect.arrayContaining(['projects', 'api_token']))
  })

  test('allows a blank token when editing an existing GitLab integration', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      projects: ['group/project'],
      api_token: ''
    })
    expect(result.success).toBe(true)
  })

  test('requires GitHub repositories and token when enabled on create', () => {
    const schema = createFormSchema(mockT, { provider: 'github', isNew: true })
    const result = schema.safeParse(baseForm)
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toEqual(expect.arrayContaining(['repositories', 'api_token']))
  })

  test('validates only the active provider connection fields', () => {
    const gitlabSchema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    expect(
      gitlabSchema.safeParse({
        ...baseForm,
        projects: ['group/project'],
        api_token: 'token'
      }).success
    ).toBe(true)

    const githubSchema = createFormSchema(mockT, { provider: 'github', isNew: true })
    expect(
      githubSchema.safeParse({
        ...baseForm,
        repositories: ['owner/repo'],
        api_token: 'token',
        inbox_id: 1
      }).success
    ).toBe(true)
  })

  test('does not require connection fields when the integration is disabled', () => {
    for (const provider of ['gitlab', 'github']) {
      const schema = createFormSchema(mockT, { provider, isNew: true })
      expect(schema.safeParse({ ...baseForm, enabled: false, inbox_id: 1 }).success).toBe(true)
    }
  })

  test('accepts h/m/s durations of at least 10s and rejects invalid sync intervals', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    for (const interval of ['10s', '30s', '5m', '1h']) {
      expect(
        schema.safeParse({ ...baseForm, enabled: false, sync_interval: interval }).success
      ).toBe(true)
    }
    for (const interval of ['', '5s', '9s', '60', '1d', 'abc']) {
      expect(
        schema.safeParse({ ...baseForm, enabled: false, sync_interval: interval }).success
      ).toBe(false)
    }
  })

  test('accepts empty optional URLs and rejects invalid ones', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const emptyUrls = schema.safeParse({
      ...baseForm,
      enabled: false,
      base_url: ''
    })
    expect(emptyUrls.success).toBe(true)

    expect(
      schema.safeParse({ ...baseForm, enabled: false, base_url: 'gitlab.example.com' }).success
    ).toBe(false)
  })

  test('defaults the SLA warning mode to fixed and the AI redaction provider to none', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const parsed = schema.parse({ ...baseForm, enabled: false })
    expect(parsed.sla_warn_mode).toBe('fixed')
    expect(parsed.ai_redaction_provider_id).toBe(0)
    expect(parsed.baseline_on_first_run).toBe(true)
    expect(parsed.sync_comments).toBe(true)
    expect(parsed.inbound_enabled).toBe(false)
    expect(parsed.outbound_enabled).toBe(true)
  })

  test('defaults GitHub to inbound and GitLab to outbound', () => {
    const gitlab = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const parsedGitLab = gitlab.parse({ ...baseForm, enabled: false })
    expect(parsedGitLab.inbound_enabled).toBe(false)
    expect(parsedGitLab.outbound_enabled).toBe(true)

    const github = createFormSchema(mockT, { provider: 'github', isNew: false })
    const parsedGitHub = github.parse({ ...baseForm, enabled: false, inbox_id: 1 })
    expect(parsedGitHub.inbound_enabled).toBe(true)
    expect(parsedGitHub.outbound_enabled).toBe(false)
  })

  test('requires an inbox when inbound sync is enabled', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      enabled: true,
      inbound_enabled: true,
      inbox_id: 0
    })
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toContain('inbox_id')
  })

  test('allows a disabled draft with inbound enabled and no inbox', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      enabled: false,
      inbound_enabled: true,
      inbox_id: 0
    })
    expect(result.success).toBe(true)
  })

  test('requires an AI provider when AI redaction is enabled', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      enabled: false,
      ai_redaction_enabled: true,
      ai_redaction_provider_id: 0
    })
    expect(issuePaths(result)).toContain('ai_redaction_provider_id')
  })

  test('builds a flat GitHub payload with only GitHub connection fields', () => {
    const schema = createFormSchema(mockT, { provider: 'github', isNew: true })
    const parsed = schema.parse({
      ...baseForm,
      api_token: 'token',
      repositories: ['owner/repo'],
      tags: ['GitHub'],
      inbox_id: 5,
      projects: ['ignored'],
      base_url: 'https://gitlab.example.com'
    })

    const payload = buildIntegrationPayload(parsed, 'github')
    expect(payload.provider).toBe('github')
    expect(payload.name).toBe('Production')
    expect(payload.sync_interval).toBe('60s')
    expect(payload.repositories).toEqual(['owner/repo'])
    expect(payload.tags).toEqual(['GitHub'])
    expect(payload.inbound_enabled).toBe(true)
    expect(payload.outbound_enabled).toBe(false)
    expect(payload.baseline_on_first_run).toBe(true)
    expect(payload.sync_comments).toBe(true)
    expect(payload.labels).toEqual([])
    expect(payload).not.toHaveProperty('projects')
    expect(payload).not.toHaveProperty('base_url')
  })

  test('builds a flat GitLab payload with only GitLab connection fields', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    const parsed = schema.parse({
      ...baseForm,
      projects: ['group/project'],
      api_token: 'token',
      labels: ['support']
    })

    const payload = buildIntegrationPayload(parsed, 'gitlab')
    expect(payload.provider).toBe('gitlab')
    expect(payload.projects).toEqual(['group/project'])
    expect(payload.labels).toEqual(['support'])
    expect(payload.inbound_enabled).toBe(false)
    expect(payload.outbound_enabled).toBe(true)
    expect(payload.tags).toEqual([])
    expect(payload).not.toHaveProperty('repositories')
  })
})
