import { describe, expect, test } from 'vitest'
import { groupAgentsByTeam } from './teamGroups'

const team = (id, name, emoji = '') => ({ id, name, emoji })
const agent = (id, fields = {}) => ({
  id,
  first_name: 'Agent',
  last_name: String(id),
  email: `agent${id}@example.com`,
  teams: [],
  ...fields
})

const ids = (list) => list.map((item) => item.id)

describe('groupAgentsByTeam', () => {
  const sales = team(1, 'Sales', '💼')
  const support = team(2, 'Support', '🛟')
  const empty = team(3, 'Empty')

  test('places a multi-team agent in every team and de-duplicates repeated team ids', () => {
    const ada = agent(1, {
      first_name: 'Ada',
      last_name: 'Lovelace',
      teams: [sales, support, sales]
    })
    const grace = agent(2, {
      first_name: 'Grace',
      last_name: 'Hopper',
      teams: [sales]
    })
    const stats = [
      { ...sales, members: 2 },
      { ...support, members: 1 }
    ]

    const result = groupAgentsByTeam([ada, grace], stats)

    expect(result.groups).toEqual([
      { team: sales, agents: [ada, grace] },
      { team: support, agents: [ada] }
    ])
    expect(result.unassigned).toEqual([])
  })

  test('keeps agents without teams in unassigned only', () => {
    const assigned = agent(1, { teams: [sales] })
    const noTeams = agent(2)
    const missingTeams = agent(3)
    delete missingTeams.teams

    const result = groupAgentsByTeam([assigned, noTeams, missingTeams], [{ ...sales, members: 1 }])

    expect(ids(result.groups[0].agents)).toEqual([1])
    expect(ids(result.unassigned)).toEqual([2, 3])
  })

  test('keeps zero-member teams from stats', () => {
    const result = groupAgentsByTeam(
      [],
      [
        { ...sales, members: 1 },
        { ...empty, members: 0 }
      ]
    )

    expect(result.groups).toEqual([
      { team: sales, agents: [] },
      { team: empty, agents: [] }
    ])
    expect(result.unassigned).toEqual([])
  })

  test('appends teams missing from stats sorted by name', () => {
    const zeta = team(4, 'Zeta')
    const alpha = team(3, 'Alpha')
    const agentOne = agent(1, { teams: [zeta, alpha] })
    const agentTwo = agent(2, { teams: [support] })

    const result = groupAgentsByTeam([agentOne, agentTwo], [{ ...support, members: 1 }])

    expect(result.groups.map((group) => group.team.name)).toEqual(['Support', 'Alpha', 'Zeta'])
    expect(ids(result.groups[1].agents)).toEqual([1])
    expect(ids(result.groups[2].agents)).toEqual([1])
  })

  test('falls back to agent teams when stats are empty', () => {
    const assigned = agent(1, { teams: [sales, support] })
    const unassigned = agent(2)

    const result = groupAgentsByTeam([assigned, unassigned], [])

    expect(result.groups).toEqual([
      { team: sales, agents: [assigned] },
      { team: support, agents: [assigned] }
    ])
    expect(result.unassigned).toEqual([unassigned])
  })

  test('filters by first name, last name, full name and email', () => {
    const ada = agent(1, {
      first_name: 'Ada',
      last_name: 'Lovelace',
      email: 'ada@example.com',
      teams: [sales, support]
    })
    const alan = agent(2, {
      first_name: 'Alan',
      last_name: 'Turing',
      email: 'alan@example.com',
      teams: [sales]
    })
    const grace = agent(3, {
      first_name: 'Grace',
      last_name: 'Hopper',
      email: 'grace@example.com',
      teams: [support]
    })
    const stats = [
      { ...sales, members: 2 },
      { ...support, members: 2 },
      { ...empty, members: 0 }
    ]
    const agents = [ada, alan, grace]

    expect(
      groupAgentsByTeam(agents, stats, 'ADA').groups.map((group) => [
        group.team.name,
        ids(group.agents)
      ])
    ).toEqual([
      ['Sales', [1]],
      ['Support', [1]]
    ])
    expect(
      groupAgentsByTeam(agents, stats, 'turing').groups.map((group) => [
        group.team.name,
        ids(group.agents)
      ])
    ).toEqual([['Sales', [2]]])
    expect(
      groupAgentsByTeam(agents, stats, 'ada lovelace').groups.map((group) => [
        group.team.name,
        ids(group.agents)
      ])
    ).toEqual([
      ['Sales', [1]],
      ['Support', [1]]
    ])
    expect(
      groupAgentsByTeam(agents, stats, 'grace@example').groups.map((group) => [
        group.team.name,
        ids(group.agents)
      ])
    ).toEqual([['Support', [3]]])
  })

  test('keeps all members of a matching team and empty teams only when the team name matches', () => {
    const ada = agent(1, { first_name: 'Ada', teams: [sales] })
    const alan = agent(2, { first_name: 'Alan', teams: [sales, support] })
    const stats = [
      { ...sales, members: 2 },
      { ...support, members: 1 },
      { ...empty, members: 0 }
    ]

    const teamMatch = groupAgentsByTeam([ada, alan], stats, '  SALES ')
    expect(teamMatch.groups).toEqual([{ team: sales, agents: [ada, alan] }])

    const emptyMatch = groupAgentsByTeam([ada, alan], stats, 'empty')
    expect(emptyMatch.groups).toEqual([{ team: empty, agents: [] }])

    const noEmptyMatch = groupAgentsByTeam([ada, alan], stats, 'support')
    expect(noEmptyMatch.groups).toEqual([{ team: support, agents: [alan] }])
  })

  test('filters unassigned agents and omits the bucket when none match', () => {
    const assigned = agent(1, { first_name: 'Ada', teams: [sales] })
    const unassignedAda = agent(2, { first_name: 'Ada' })
    const unassignedGrace = agent(3, { first_name: 'Grace' })
    const stats = [{ ...sales, members: 1 }]

    const all = groupAgentsByTeam([assigned, unassignedAda, unassignedGrace], stats)
    expect(ids(all.unassigned)).toEqual([2, 3])

    const matched = groupAgentsByTeam([assigned, unassignedAda, unassignedGrace], stats, 'grace')
    expect(matched.groups).toEqual([])
    expect(ids(matched.unassigned)).toEqual([3])

    const none = groupAgentsByTeam([assigned, unassignedAda, unassignedGrace], stats, 'nobody')
    expect(none.groups).toEqual([])
    expect(none.unassigned).toEqual([])
  })

  test('returns empty groups and unassigned when nothing matches', () => {
    const ada = agent(1, { first_name: 'Ada', teams: [sales] })

    expect(groupAgentsByTeam([ada], [{ ...sales, members: 1 }], 'zzz')).toEqual({
      groups: [],
      unassigned: []
    })
  })

  test('matches case-insensitively and trims the query', () => {
    const ada = agent(1, { first_name: 'Ada', last_name: 'Lovelace', teams: [sales] })
    const stats = [{ ...sales, members: 1 }]

    expect(groupAgentsByTeam([ada], stats, '  aDa  ')).toEqual(
      groupAgentsByTeam([ada], stats, 'ada')
    )
    expect(groupAgentsByTeam([ada], stats, '   ')).toEqual(groupAgentsByTeam([ada], stats))
  })
})
