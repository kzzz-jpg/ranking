<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, type Scoreboard, type Source, type Job } from '../../api'

const scoreboards = ref<Scoreboard[]>([])
const sources = ref<Source[]>([])
const jobs = ref<Job[]>([])

onMounted(async () => {
  const [s, src, j] = await Promise.all([
    api.adminListScoreboards(),
    api.listSources(),
    api.listJobs(),
  ])
  scoreboards.value = s.items
  sources.value = src.items
  jobs.value = j.items
})

const running = () => jobs.value.filter((j) => j.status === 'running' || j.status === 'pending').length
</script>

<template>
  <div>
    <div class="admin-heading">
      <p class="page-kicker">管理區</p>
      <h1>概覽</h1>
    </div>
    <div class="stats-grid">
      <RouterLink to="/admin/scoreboards" class="stat">
        <div class="num">{{ scoreboards.length }}</div>
        <div class="muted">記分板</div>
      </RouterLink>
      <RouterLink to="/admin/sources" class="stat">
        <div class="num">{{ sources.length }}</div>
        <div class="muted">來源</div>
      </RouterLink>
      <RouterLink to="/admin/jobs" class="stat">
        <div class="num">{{ running() }}</div>
        <div class="muted">進行中任務</div>
      </RouterLink>
    </div>
  </div>
</template>

<style scoped>
.stat {
  display: block;
  padding: 14px 16px;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--text);
  text-decoration: none;
}
.stat:hover {
  text-decoration: none;
  border-color: var(--accent);
}
.stat .num {
  font-family: var(--font-mono);
  font-size: 1.65rem;
  font-weight: 650;
}
.admin-heading {
  margin-bottom: 16px;
  border-bottom: 1px solid var(--border);
}
.stats-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

@media (max-width: 700px) {
  .stats-grid {
    grid-template-columns: 1fr;
  }
}
</style>
