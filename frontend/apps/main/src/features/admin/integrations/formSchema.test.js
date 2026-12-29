// @vitest-environment jsdom
import { describe, expect, test } from 'vitest'
import { DEFAULT_DIGEST, buildIntegrationPayload, createFormSchema } from './formSchema'

const mockT = (key) => key

const baseForm = {
  name: 'Production',
  enabled: true,
  sync_interval: '60s',
  sync_direction: 'outbound'
}

const statuses = [
  { id: 1, name: 'Open', category: 'open' },
  { id: 2, name: 'Pending', category: 'waiting' }
]

const issuePaths = (result) => result.error.issues.map((issue) => issue.path[0])

describe('Integrations Form Schema', () => {
  test('accepts a valid GitLab integration', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    const result = schema.safeParse({
      ...baseForm,
      projects: ['group/project'],
      api_token: 'token',
      trigger: { tags: ['support'], statuses: [], priorities: [] },
      outbound_project: 'group/project'
    })
    expect(result.success).toBe(true)
  })

  test('requires GitLab projects and token when enabled on create', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    const result = schema.safeParse({ ...baseForm, sync_direction: 'inbound', inbox_id: 1 })
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toEqual(expect.arrayContaining(['projects', 'api_token']))
  })

  test('allows a blank token when editing an existing GitLab integration', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      projects: ['group/project'],
      api_token: '',
      trigger: { tags: ['support'], statuses: [], priorities: [] },
      outbound_project: 'group/project'
    })
    expect(result.success).toBe(true)
  })

  test('requires GitHub repositories and token when enabled on create', () => {
    const schema = createFormSchema(mockT, { provider: 'github', isNew: true })
    const result = schema.safeParse({ ...baseForm, sync_direction: 'inbound', inbox_id: 1 })
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toEqual(expect.arrayContaining(['repositories', 'api_token']))
  })

  test('requires Scion repositories and token when enabled on create', () => {
    const schema = createFormSchema(mockT, { provider: 'scion', isNew: true })
    const result = schema.safeParse({ ...baseForm, sync_direction: 'inbound', inbox_id: 1 })
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toEqual(expect.arrayContaining(['repositories', 'api_token']))
  })

  test('accepts a valid Scion integration and sends only its fields', () => {
    const schema = createFormSchema(mockT, { provider: 'scion', isNew: true })
    const parsed = schema.parse({
      ...baseForm,
      sync_direction: 'inbound',
      repositories: ['team/project'],
      api_token: 'token',
      base_url: 'https://scion.example.com',
      inbox_id: 1
    })
    const payload = buildIntegrationPayload(parsed, 'scion')
    expect(payload.provider).toBe('scion')
    expect(payload.repositories).toEqual(['team/project'])
    expect(payload.base_url).toBe('https://scion.example.com')
    expect(parsed.sync_replies).toBe(false)
    expect(payload.sync_replies).toBe(false)
    expect(payload).not.toHaveProperty('projects')
  })

  test('keeps sync replies enabled for Scion', () => {
    const schema = createFormSchema(mockT, { provider: 'scion', isNew: true })
    const parsed = schema.parse({
      ...baseForm,
      repositories: ['team/project'],
      api_token: 'token',
      base_url: 'https://scion.example.com',
      sync_replies: true
    })

    expect(parsed.sync_replies).toBe(true)
    expect(buildIntegrationPayload(parsed, 'scion').sync_replies).toBe(true)
  })

  test('validates only the active provider connection fields', () => {
    const gitlabSchema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    expect(
      gitlabSchema.safeParse({
        ...baseForm,
        projects: ['group/project'],
        api_token: 'token',
        trigger: { tags: ['support'], statuses: [], priorities: [] },
        outbound_project: 'group/project'
      }).success
    ).toBe(true)

    const githubSchema = createFormSchema(mockT, { provider: 'github', isNew: true })
    expect(
      githubSchema.safeParse({
        ...baseForm,
        sync_direction: 'inbound',
        repositories: ['owner/repo'],
        api_token: 'token',
        inbox_id: 1
      }).success
    ).toBe(true)
  })

  test('does not require connection fields when the integration is disabled', () => {
    for (const provider of ['gitlab', 'github', 'scion']) {
      const schema = createFormSchema(mockT, { provider, isNew: true })
      expect(schema.safeParse({ ...baseForm, enabled: false, inbox_id: 1 }).success).toBe(true)
    }
  })

  test('requires a sync direction', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      enabled: false,
      sync_direction: undefined
    })
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toContain('sync_direction')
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
    expect(parsed.redaction_mode).toBe('terms')
    expect(parsed.ai_redaction_provider_id).toBe(0)
    expect(parsed.baseline_on_first_run).toBe(true)
    expect(parsed.sync_comments).toBe(true)
    expect(parsed.inbound_labels).toEqual([])
    expect(parsed.opened_status).toBe('')
  })

  test('requires an inbox when the inbound direction is selected', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      enabled: true,
      sync_direction: 'inbound',
      inbox_id: 0
    })
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toContain('inbox_id')
  })

  test('does not require an inbox for the outbound direction', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      enabled: true,
      sync_direction: 'outbound',
      inbox_id: 0,
      projects: ['group/project'],
      api_token: 'token',
      trigger: { tags: ['support'], statuses: [], priorities: [] },
      outbound_project: 'group/project'
    })
    expect(result.success).toBe(true)
  })

  test('allows a disabled draft with the inbound direction and no inbox', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      enabled: false,
      sync_direction: 'inbound',
      inbox_id: 0
    })
    expect(result.success).toBe(true)
  })

  test('requires an AI provider when the AI redaction mode is selected', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      enabled: false,
      redaction_enabled: true,
      redaction_mode: 'ai',
      ai_redaction_provider_id: 0
    })
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toContain('ai_redaction_provider_id')
  })

  test('accepts an opened status from the status list', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false, statuses })
    const result = schema.safeParse({
      ...baseForm,
      enabled: false,
      sync_direction: 'inbound',
      opened_status: 'pending'
    })
    expect(result.success).toBe(true)
  })

  test('rejects an opened status that is not in the status list', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false, statuses })
    const result = schema.safeParse({
      ...baseForm,
      enabled: false,
      sync_direction: 'inbound',
      opened_status: 'Missing'
    })
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toContain('opened_status')
  })

  test('ignores the opened status when the outbound direction is selected', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false, statuses })
    const result = schema.safeParse({
      ...baseForm,
      enabled: false,
      sync_direction: 'outbound',
      opened_status: 'Missing'
    })
    expect(result.success).toBe(true)
  })

  test('builds a flat GitHub payload with a single direction and the new fields', () => {
    const schema = createFormSchema(mockT, { provider: 'github', isNew: true })
    const parsed = schema.parse({
      ...baseForm,
      sync_direction: 'inbound',
      api_token: 'token',
      repositories: ['owner/repo'],
      tags: ['GitHub'],
      inbox_id: 5,
      inbound_labels: ['bug'],
      opened_status: 'Open',
      redaction_enabled: true,
      redaction_mode: 'ai',
      ai_redaction_provider_id: 3,
      redaction_prompt: 'be careful',
      projects: ['ignored'],
      base_url: 'https://gitlab.example.com'
    })

    const payload = buildIntegrationPayload(parsed, 'github')
    expect(payload.provider).toBe('github')
    expect(payload.sync_direction).toBe('inbound')
    expect(payload.inbound_enabled).toBe(true)
    expect(payload.outbound_enabled).toBe(false)
    expect(payload.inbound_labels).toEqual(['bug'])
    expect(payload.opened_status).toBe('Open')
    expect(payload.redaction_mode).toBe('ai')
    expect(payload.redaction_prompt).toBe('be careful')
    expect(payload.repositories).toEqual(['owner/repo'])
    expect(payload).not.toHaveProperty('projects')
    expect(payload.base_url).toBe('https://gitlab.example.com')
  })

  test('builds a flat GitLab payload that only enables the outbound direction', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    const parsed = schema.parse({
      ...baseForm,
      projects: ['group/project'],
      api_token: 'token',
      labels: ['support'],
      trigger: { tags: ['support'], statuses: ['Open'], priorities: ['High'] },
      outbound_project: 'group/project',
      status_map: [{ state: 'closed', label: 'Done', status: 'Open' }]
    })

    const payload = buildIntegrationPayload(parsed, 'gitlab')
    expect(payload.provider).toBe('gitlab')
    expect(payload.projects).toEqual(['group/project'])
    expect(payload.labels).toEqual(['support'])
    expect(payload.sync_direction).toBe('outbound')
    expect(payload.inbound_enabled).toBe(false)
    expect(payload.outbound_enabled).toBe(true)
    expect(payload.trigger).toEqual({
      tags: ['support'],
      statuses: ['Open'],
      priorities: ['High']
    })
    expect(payload.outbound_project).toBe('group/project')
    expect(payload.status_map).toEqual([{ state: 'closed', label: 'Done', status: 'Open' }])
    expect(payload).not.toHaveProperty('repositories')
  })
})

describe('Integrations outbound rules', () => {
  const outboundForm = {
    ...baseForm,
    projects: ['group/a', 'group/b'],
    api_token: 'token',
    outbound_rules: [
      {
        id: 'rule-a',
        trigger: { tags: ['vip'], statuses: [], priorities: [] },
        target: 'group/a',
        labels: ['bug'],
        sla_warn_mode: 'fixed',
        sla_warn_before: '10m'
      },
      {
        id: 'rule-b',
        trigger: { tags: [], statuses: ['Open'], priorities: [] },
        target: 'group/b',
        labels: [],
        sla_warn_mode: 'auto',
        sla_warn_before: '20m'
      }
    ]
  }

  test('validates each rule trigger and target', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    const result = schema.safeParse({
      ...outboundForm,
      outbound_rules: [
        { ...outboundForm.outbound_rules[0], trigger: { tags: [], statuses: [], priorities: [] }, target: '' },
        { ...outboundForm.outbound_rules[1], target: 'group/outside' }
      ]
    })
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toEqual(
      expect.arrayContaining(['outbound_rules', 'outbound_rules'])
    )
  })

  test('defaults new rules to a fixed 30m SLA lead time', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    const result = schema.safeParse({
      ...outboundForm,
      outbound_rules: [{
        id: 'rule-c',
        trigger: { tags: ['vip'], statuses: [], priorities: [] },
        target: 'group/c',
        labels: []
      }]
    })
    expect(result.success).toBe(true)
    expect(result.data.outbound_rules[0].sla_warn_mode).toBe('fixed')
    expect(result.data.outbound_rules[0].sla_warn_before).toBe('30m')
  })

  test('validates each rule SLA mode and lead time', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    const invalid = schema.safeParse({
      ...outboundForm,
      outbound_rules: [{
        ...outboundForm.outbound_rules[0],
        sla_warn_mode: 'unknown',
        sla_warn_before: '0s'
      }]
    })
    expect(invalid.success).toBe(false)
    expect(issuePaths(invalid)).toEqual(
      expect.arrayContaining(['outbound_rules'])
    )
  })

  test('allows an outbound target outside the shared scope', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    const result = schema.safeParse({
      ...baseForm,
      projects: ['group/a'],
      api_token: 'token',
      outbound_rules: [
        {
          id: 'rule-b',
          trigger: { tags: ['vip'], statuses: [], priorities: [] },
          target: 'group/b',
          labels: [],
          sla_warn_mode: 'fixed',
          sla_warn_before: '30m'
        }
      ]
    })
    expect(result.success).toBe(true)
  })

  test('sends the rules and keeps a legacy rule only when the list is empty', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    const parsed = schema.parse(outboundForm)
    expect(buildIntegrationPayload(parsed, 'gitlab').outbound_rules).toEqual(
      outboundForm.outbound_rules
    )
    const payload = buildIntegrationPayload(parsed, 'gitlab')
    expect(payload.outbound_rules[0]).toMatchObject({
      sla_warn_mode: 'fixed',
      sla_warn_before: '10m'
    })
    expect(payload.sla_warn_mode).toBe('fixed')
    expect(payload.sla_warn_before).toBe('10m')

    const legacy = schema.parse({
      ...outboundForm,
      outbound_rules: [],
      trigger: { tags: ['support'], statuses: [], priorities: [] },
      outbound_project: 'group/a',
      labels: ['support'],
      sla_warn_mode: 'auto',
      sla_warn_before: '15m'
    })
    const legacyPayload = buildIntegrationPayload(legacy, 'gitlab')
    expect(legacyPayload.outbound_rules).toEqual([
      {
        id: '',
        trigger: { tags: ['support'], statuses: [], priorities: [] },
        target: 'group/a',
        labels: ['support'],
        sla_warn_mode: 'auto',
        sla_warn_before: '15m'
      }
    ])
    expect(legacyPayload.sla_warn_mode).toBe('auto')
    expect(legacyPayload.sla_warn_before).toBe('15m')
  })
})

describe('Integrations Form Schema gap fill', () => {
  test('rejects a zero SLA warning lead time but accepts an empty one', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    expect(
      schema.safeParse({ ...baseForm, enabled: false, sla_warn_before: '0s' }).success
    ).toBe(false)
    expect(
      schema.safeParse({ ...baseForm, enabled: false, sla_warn_before: '' }).success
    ).toBe(true)
  })

  test('requires at least one outbound trigger dimension', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      enabled: true,
      sync_direction: 'outbound',
      projects: ['group/project'],
      api_token: 'token',
      outbound_project: 'group/project',
      trigger: { tags: [], statuses: [], priorities: [] }
    })
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toContain('trigger')
  })

  test('accepts an outbound integration with a target and no scope', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      enabled: true,
      sync_direction: 'outbound',
      projects: [],
      api_token: 'token',
      outbound_project: 'group/project',
      trigger: { tags: ['support'], statuses: [], priorities: [] }
    })
    expect(result.success).toBe(true)
  })

  test('requires the outbound target', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
    const result = schema.safeParse({
      ...baseForm,
      enabled: true,
      sync_direction: 'outbound',
      projects: [],
      api_token: 'token',
      outbound_project: '',
      trigger: { tags: ['support'], statuses: [], priorities: [] }
    })
    expect(result.success).toBe(false)
    expect(issuePaths(result)).toContain('outbound_project')
  })

  test('validates the status of every status mapping row', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false, statuses })
    const missing = schema.safeParse({
      ...baseForm,
      enabled: false,
      status_map: [{ state: 'open', label: '', status: '' }]
    })
    expect(missing.success).toBe(false)
    expect(missing.error.issues[0].path).toEqual(['status_map', 0, 'status'])

    const unknown = schema.safeParse({
      ...baseForm,
      enabled: false,
      status_map: [{ state: 'closed', label: 'Done', status: 'Missing' }]
    })
    expect(unknown.success).toBe(false)
    expect(unknown.error.issues[0].path).toEqual(['status_map', 0, 'status'])
  })

  test('rejects an issue state outside open and closed', () => {
    const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false, statuses })
    const result = schema.safeParse({
      ...baseForm,
      enabled: false,
      status_map: [{ state: 'opened', label: '', status: 'Open' }]
    })
    expect(result.success).toBe(false)
    expect(result.error.issues[0].path).toEqual(['status_map', 0, 'state'])
  })
})

describe('Integrations redaction rules', () => {
  const schema = createFormSchema(mockT, { provider: 'gitlab', isNew: false })
  const parseWithRules = (rules) =>
    schema.safeParse({
      ...baseForm,
      enabled: false,
      redaction_rules: rules
    })

  test('accepts valid nested rules and Go inline flags', () => {
    const result = parseWithRules([
      { pattern: String.raw`(?i)\bticket-\d+\b`, replacement: '#', enabled: true }
    ])
    expect(result.success).toBe(true)
  })

  test('accepts an empty replacement', () => {
    const result = parseWithRules([{ pattern: 'secret', replacement: '', enabled: true }])
    expect(result.success).toBe(true)
  })

  test('rejects empty, invalid, overlong, duplicate and too many rules', () => {
    const empty = parseWithRules([{ pattern: '   ', replacement: '', enabled: true }])
    expect(empty.success).toBe(false)
    expect(empty.error.issues[0].path).toEqual(['redaction_rules', 0, 'pattern'])

    const invalid = parseWithRules([{ pattern: '(', replacement: '', enabled: true }])
    expect(invalid.success).toBe(false)
    expect(invalid.error.issues[0].path).toEqual(['redaction_rules', 0, 'pattern'])

    const overlong = parseWithRules([
      { pattern: 'a'.repeat(1025), replacement: '', enabled: true }
    ])
    expect(overlong.success).toBe(false)
    expect(overlong.error.issues[0].path).toEqual(['redaction_rules', 0, 'pattern'])

    const duplicate = parseWithRules([
      { pattern: ' ticket ', replacement: '#', enabled: true },
      { pattern: 'ticket', replacement: '#', enabled: true }
    ])
    expect(duplicate.success).toBe(false)
    expect(duplicate.error.issues[0].path).toEqual(['redaction_rules', 1, 'pattern'])

    const tooMany = parseWithRules(
      Array.from({ length: 51 }, (_, index) => ({
        pattern: `ticket-${index}`,
        replacement: '',
        enabled: true
      }))
    )
    expect(tooMany.success).toBe(false)
    expect(tooMany.error.issues[0].path).toEqual(['redaction_rules'])
  })

  test('keeps unloaded rules null and preserves an explicit empty list', () => {
    expect(
      buildIntegrationPayload(
        { ...baseForm, enabled: false, redaction_rules: null },
        'gitlab'
      ).redaction_rules
    ).toBeNull()
    expect(
      buildIntegrationPayload(
        { ...baseForm, enabled: false, redaction_rules: [] },
        'gitlab'
      ).redaction_rules
    ).toEqual([])
  })
})

describe('Integrations Scion reply strategy', () => {
  const scionForm = {
    ...baseForm,
    repositories: ['team/project'],
    api_token: 'token',
    base_url: 'https://scion.example.com'
  }

  test('defaults Scion to immediate replies with default digest settings', () => {
    const schema = createFormSchema(mockT, { provider: 'scion', isNew: true })
    const parsed = schema.parse(scionForm)
    expect(parsed.reply_mode).toBe('immediate')
    expect(parsed.digest).toEqual(DEFAULT_DIGEST)
    expect(DEFAULT_DIGEST.summary_prompt).toBe('')
    const payload = buildIntegrationPayload(parsed, 'scion')
    expect(payload.reply_mode).toBe('immediate')
    expect(payload.digest).toEqual({
      ...DEFAULT_DIGEST,
      flush_on_state_change: DEFAULT_DIGEST.flush_on_reopen
    })
  })

  test('does not send Scion reply fields for GitLab or GitHub', () => {
    const gitlabSchema = createFormSchema(mockT, { provider: 'gitlab', isNew: true })
    const gitlab = gitlabSchema.parse({
      ...baseForm,
      projects: ['group/project'],
      api_token: 'token',
      trigger: { tags: ['support'], statuses: [], priorities: [] },
      outbound_project: 'group/project'
    })
    const gitlabPayload = buildIntegrationPayload(gitlab, 'gitlab')
    expect(gitlabPayload).not.toHaveProperty('reply_mode')
    expect(gitlabPayload).not.toHaveProperty('digest')

    const githubSchema = createFormSchema(mockT, { provider: 'github', isNew: true })
    const github = githubSchema.parse({
      ...baseForm,
      sync_direction: 'inbound',
      repositories: ['owner/repo'],
      api_token: 'token',
      inbox_id: 1
    })
    const githubPayload = buildIntegrationPayload(github, 'github')
    expect(githubPayload).not.toHaveProperty('reply_mode')
    expect(githubPayload).not.toHaveProperty('digest')
  })

  test('requires at least one digest trigger in digest mode', () => {
    const schema = createFormSchema(mockT, { provider: 'scion', isNew: true })
    const result = schema.safeParse({
      ...scionForm,
      reply_mode: 'digest',
      digest: {
        ...DEFAULT_DIGEST,
        silence_minutes: 0,
        max_wait_minutes: 0,
        max_comments: 0,
        flush_on_close: false,
        flush_on_reopen: false,
        flush_labels: []
      }
    })
    expect(result.success).toBe(false)
    expect(result.error.issues).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          path: ['digest'],
          message: 'admin.integrations.scion.digest.triggerRequired'
        })
      ])
    )
  })

  test('accepts a reopen-only digest trigger', () => {
    const schema = createFormSchema(mockT, { provider: 'scion', isNew: true })
    const result = schema.safeParse({
      ...scionForm,
      reply_mode: 'digest',
      digest: {
        ...DEFAULT_DIGEST,
        silence_minutes: 0,
        max_wait_minutes: 0,
        max_comments: 0,
        flush_on_close: false,
        flush_on_reopen: true,
        flush_labels: []
      }
    })
    expect(result.success).toBe(true)
  })

  test('requires an AI provider when the digest summary uses AI', () => {
    const schema = createFormSchema(mockT, { provider: 'scion', isNew: true })
    const result = schema.safeParse({
      ...scionForm,
      reply_mode: 'digest',
      digest: { ...DEFAULT_DIGEST, summary_mode: 'ai', ai_provider_id: 0 }
    })
    expect(result.success).toBe(false)
    expect(result.error.issues).toEqual(
      expect.arrayContaining([
        expect.objectContaining({
          path: ['digest', 'ai_provider_id'],
          message: 'admin.integrations.scion.digest.aiProvider.required'
        })
      ])
    )
  })

  test('allows hidden digest settings in non-digest modes', () => {
    const schema = createFormSchema(mockT, { provider: 'scion', isNew: true })
    for (const replyMode of ['immediate', 'manual']) {
      const parsed = schema.parse({
        ...scionForm,
        reply_mode: replyMode,
        digest: {
          ...DEFAULT_DIGEST,
          silence_minutes: 0,
          max_wait_minutes: 0,
          max_comments: 0,
          flush_on_close: false,
          flush_on_reopen: false,
          flush_labels: [' '],
          summary_mode: 'ai',
          ai_provider_id: 0,
          summary_prompt: 'hidden prompt'
        }
      })
      expect(parsed.reply_mode).toBe(replyMode)
      expect(parsed.digest.summary_mode).toBe('ai')
      expect(parsed.digest.ai_provider_id).toBe(0)
      expect(parsed.digest.summary_prompt).toBe('hidden prompt')
      const payload = buildIntegrationPayload(parsed, 'scion')
      expect(payload.digest.flush_on_reopen).toBe(false)
      expect(payload.digest.flush_on_state_change).toBe(false)
      expect(payload.digest.summary_prompt).toBe('hidden prompt')
    }
  })

  test('preserves valid digest values and accepts label-only triggers', () => {
    const schema = createFormSchema(mockT, { provider: 'scion', isNew: true })
    const digest = {
      silence_minutes: 0,
      max_wait_minutes: 120,
      max_comments: 25,
      flush_on_close: false,
      flush_on_reopen: true,
      flush_labels: ['customer-reply'],
      summary_mode: 'ai',
      ai_provider_id: 7,
      summary_prompt: '自定义提示词',
      template: '<p>{{.Subject}}</p>'
    }
    const parsed = schema.parse({ ...scionForm, reply_mode: 'digest', digest })
    expect(parsed.digest).toEqual(digest)
    const payload = buildIntegrationPayload(parsed, 'scion')
    expect(payload.reply_mode).toBe('digest')
    expect(payload.digest).toEqual({ ...digest, flush_on_state_change: true })
    expect(payload.digest.flush_on_reopen).toBe(true)
    expect(payload.digest.flush_on_state_change).toBe(true)
  })

  test('counts the digest template length in runes', () => {
    const schema = createFormSchema(mockT, { provider: 'scion', isNew: true })
    const accepted = schema.safeParse({
      ...scionForm,
      reply_mode: 'digest',
      digest: { ...DEFAULT_DIGEST, template: '中'.repeat(10000) }
    })
    expect(accepted.success).toBe(true)

    const rejected = schema.safeParse({
      ...scionForm,
      reply_mode: 'digest',
      digest: { ...DEFAULT_DIGEST, template: '中'.repeat(10001) }
    })
    expect(rejected.success).toBe(false)
    expect(rejected.error.issues.map((issue) => issue.path)).toContainEqual([
      'digest',
      'template'
    ])
  })

  test('counts the digest summary prompt length in code points', () => {
    const schema = createFormSchema(mockT, { provider: 'scion', isNew: true })
    const accepted = schema.safeParse({
      ...scionForm,
      reply_mode: 'digest',
      digest: {
        ...DEFAULT_DIGEST,
        summary_mode: 'ai',
        ai_provider_id: 7,
        summary_prompt: '中'.repeat(10000)
      }
    })
    expect(accepted.success).toBe(true)

    const rejected = schema.safeParse({
      ...scionForm,
      reply_mode: 'digest',
      digest: {
        ...DEFAULT_DIGEST,
        summary_mode: 'ai',
        ai_provider_id: 7,
        summary_prompt: '中'.repeat(10001)
      }
    })
    expect(rejected.success).toBe(false)
    expect(rejected.error.issues.map((issue) => issue.path)).toContainEqual([
      'digest',
      'summary_prompt'
    ])
  })

  test('rejects out-of-range digest numbers and invalid flush labels', () => {
    const schema = createFormSchema(mockT, { provider: 'scion', isNew: true })
    const tooLong = schema.safeParse({
      ...scionForm,
      reply_mode: 'digest',
      digest: { ...DEFAULT_DIGEST, silence_minutes: 10081 }
    })
    expect(tooLong.success).toBe(false)
    expect(tooLong.error.issues.map((issue) => issue.path)).toContainEqual([
      'digest',
      'silence_minutes'
    ])

    const emptyLabel = schema.safeParse({
      ...scionForm,
      reply_mode: 'digest',
      digest: { ...DEFAULT_DIGEST, flush_labels: ['customer-reply', '  '] }
    })
    expect(emptyLabel.success).toBe(false)
    expect(emptyLabel.error.issues.map((issue) => issue.path)).toContainEqual([
      'digest',
      'flush_labels'
    ])

    const tooManyLabels = schema.safeParse({
      ...scionForm,
      reply_mode: 'digest',
      digest: {
        ...DEFAULT_DIGEST,
        flush_labels: Array.from({ length: 51 }, (_, index) => `label-${index}`)
      }
    })
    expect(tooManyLabels.success).toBe(false)
    expect(tooManyLabels.error.issues.map((issue) => issue.path)).toContainEqual([
      'digest',
      'flush_labels'
    ])
  })
})
