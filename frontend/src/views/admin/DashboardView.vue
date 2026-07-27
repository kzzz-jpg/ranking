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
    <h1>概覽</h1>
    <div class="row" style="gap: 14px">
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
  min-width: 120px;
  padding: 16px 18px;
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--surface);
  color: var(--text);
}
.stat:hover {
  text-decoration: none;
  border-color: var(--text);
}
.stat .num {
  font-family: var(--font-mono);
  font-size: 1.6rem;
  font-weight: 600;
}
</style>