<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { api } from '../api'

const props = defineProps<{ slug: string }>()

interface Problem {
  id: string
  label?: string
  shortname?: string
  name?: string
}
interface Team {
  id: string
  name: string
  organization_id?: string
}
interface Org {
  id: string
  name: string
}
interface RowProblem {
  problem_id: string
  num_judged: number
  num_pending: number
  solved: boolean
  time: number
  first_to_solve: boolean
}
interface ScoreboardRow {
  rank: number
  team_id: string
  score: { num_solved: number; total_time: number }
  problems: RowProblem[]
}
interface RenderRow {
  rank: number
  teamName: string
  affil: string
  solved: number
  total: number
  cells: Record<string, RowProblem>
}

const loading = ref(true)
const error = ref('')
const problems = ref<Problem[]>([])
const rows = ref<RenderRow[]>([])

const EMPTY: RowProblem = {
  problem_id: '',
  num_judged: 0,
  num_pending: 0,
  solved: false,
  time: 0,
  first_to_solve: false,
}

onMounted(async () => {
  try {
    const data = await api.getScoreboardData(props.slug)
    problems.value = (data.problems as Problem[]) || []
    const teamList = (data.teams as Team[]) || []
    const teams: Record<string, Team> = Object.fromEntries(teamList.map((t) => [String(t.id), t]))
    const orgList = (data.organizations as Org[]) || []
    const orgs: Record<string, Org> = Object.fromEntries(orgList.map((o) => [String(o.id), o]))
    const sb = data.scoreboard as any
    const raw: ScoreboardRow[] = sb && sb.rows ? sb.rows : []
    rows.value = raw.map((r) => {
      const cells: Record<string, RowProblem> = {}
      for (const p of r.problems || []) cells[p.problem_id] = p
      const t = teams[String(r.team_id)]
      const affil = t && t.organization_id ? orgs[t.organization_id]?.name || '' : ''
      return {
        rank: r.rank,
        teamName: t?.name || `#${r.team_id}`,
        affil,
        solved: r.score.num_solved,
        total: r.score.total_time,
        cells,
      }
    })
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
})

const problemLabel = (p: Problem) => p.label || p.shortname || p.id

function cellOf(row: RenderRow, pid: string): RowProblem {
  return row.cells[pid] || { ...EMPTY, problem_id: pid }
}
function cellClass(p: RowProblem) {
  if (p.solved && p.first_to_solve) return 'cell first'
  if (p.solved) return 'cell ok'
  if (p.num_judged > 0) return 'cell bad'
  return 'cell empty'
}
</script>

<template>
  <div>
    <p v-if="loading" class="muted">載入排名資料中…</p>
    <p v-else-if="error" class="error">無法載入排名資料：{{ error }}</p>
    <div v-else-if="rows.length" class="panel" style="padding: 0; overflow-x: auto">
      <table class="grid standings">
        <thead>
          <tr>
            <th class="rank">名次</th>
            <th>隊伍</th>
            <th class="num">解題</th>
            <th class="num">總時間</th>
            <th v-for="p in problems" :key="p.id" class="prob" :title="p.name">
              {{ problemLabel(p) }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in rows" :key="r.rank + r.teamName">
            <td class="rank">{{ r.rank }}</td>
            <td class="team">
              <div>{{ r.teamName }}</div>
              <div class="muted affil" v-if="r.affil">{{ r.affil }}</div>
            </td>
            <td class="num solved">{{ r.solved }}</td>
            <td class="num">{{ r.total }}</td>
            <td v-for="p in problems" :key="p.id" :class="cellClass(cellOf(r, p.id))">
              <template v-if="cellOf(r, p.id).num_judged">
                <span class="attempts">{{ cellOf(r, p.id).num_judged }}</span>
                <span class="ptime" v-if="cellOf(r, p.id).solved">{{ cellOf(r, p.id).time }}</span>
              </template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-else class="muted">沒有排名資料。</p>
  </div>
</template>

<style scoped>
table.standings {
  font-family: var(--font-mono);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
table.standings th,
table.standings td {
  padding: 5px 9px;
}
th.rank,
td.rank {
  text-align: right;
  width: 52px;
  color: var(--muted);
}
th.num,
td.num {
  text-align: right;
}
td.solved {
  font-weight: 600;
}
th.prob {
  text-align: center;
  font-family: var(--font-sans);
}
td.team {
  font-family: var(--font-sans);
  min-width: 180px;
}
.affil {
  font-size: 0.8rem;
}

td.cell {
  text-align: center;
  border-left: 1px solid var(--border);
}
td.cell.empty {
  color: var(--muted-2);
}
td.cell.ok {
  background: var(--ok-weak);
  color: var(--ok);
}
td.cell.first {
  background: var(--ok);
  color: #fff;
}
td.cell.bad {
  background: var(--bad-weak);
  color: var(--bad);
}
.attempts {
  font-weight: 600;
}
.ptime {
  display: block;
  font-size: 0.78rem;
  opacity: 0.85;
}
</style>