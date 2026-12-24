import { formatPersonName } from '@shared-ui/utils/string'

const agentMatches = (agent, query) =>
  [agent.first_name, agent.last_name, formatPersonName(agent), agent.email].some((value) =>
    String(value ?? '')
      .toLowerCase()
      .includes(query)
  )

const teamMatches = (team, query) =>
  String(team.name ?? '')
    .toLowerCase()
    .includes(query)

export function groupAgentsByTeam(agents, teamStats, query = '') {
  const search = query.trim().toLowerCase()
  const statsTeams = new Map()
  for (const team of teamStats) {
    if (!statsTeams.has(team.id)) {
      statsTeams.set(team.id, { id: team.id, name: team.name, emoji: team.emoji })
    }
  }

  const fallbackTeams = new Map()
  for (const agent of agents) {
    for (const team of agent.teams || []) {
      if (!statsTeams.has(team.id) && !fallbackTeams.has(team.id)) {
        fallbackTeams.set(team.id, { id: team.id, name: team.name, emoji: team.emoji })
      }
    }
  }

  const teams = [
    ...statsTeams.values(),
    ...[...fallbackTeams.values()].sort((a, b) => a.name.localeCompare(b.name))
  ]
  const membersByTeam = new Map(teams.map((team) => [team.id, []]))
  const unassignedAgents = []

  for (const agent of agents) {
    const teamIds = [...new Set((agent.teams || []).map((team) => team.id))]
    if (!teamIds.length) {
      unassignedAgents.push(agent)
      continue
    }
    for (const teamId of teamIds) {
      membersByTeam.get(teamId).push(agent)
    }
  }

  const groups = []
  for (const team of teams) {
    const members = membersByTeam.get(team.id)
    if (!search || teamMatches(team, search)) {
      groups.push({ team, agents: members })
      continue
    }
    const matchedMembers = members.filter((agent) => agentMatches(agent, search))
    if (matchedMembers.length) {
      groups.push({ team, agents: matchedMembers })
    }
  }

  const unassigned = search
    ? unassignedAgents.filter((agent) => agentMatches(agent, search))
    : unassignedAgents

  return { groups, unassigned }
}
