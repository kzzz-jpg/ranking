<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, type Job } from '../../api'

const items = ref<Job[]>([])
const selected = ref<Job | null>(null)
const error = ref('')

onMounted(async () => {
  try {
    const r = await api.listJobs()
    items.value = r.items
  } catch (e: any) {
    error.value = e.message
  }
})

async function open(j: Job) {
  try {
    selected.value = await api.getJob(j.id)
  } catch (e: any) {
    alert(e.message)
  }
}

function statusClass(s: string) {
  if (s === 'succeeded') return 'ok'
  if (s === 'failed') return 'bad'
  return 'warn'
}
function fmt(t?: string) {
  return t ? new Date(t).toLocaleString('zh-Hant') : '—'
}
</script>

<template>
  <div>
    <div class="admin-heading">
      <p class="page-kicker">任務紀錄</p>
      <h1>抓取任務</h1>
    </div>
    <p v-if="error" class="error">{{ error }}</p>
    <div class="table-wrap">
      <table class="grid">
        <thead>
          <tr>
            <th style="width: 60px">#</th>
            <th style="width: 80px">類型</th>
            <th>來源</th>
            <th style="width: 100px">狀態</th>
            <th style="width: 160px">建立時間</th>
            <th style="width: 80px"></th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="j in items" :key="j.id">
            <td class="numeric">{{ j.id }}</td>
            <td><span class="tag">{{ j.type === 'domjudge' ? 'DOMjudge' : 'CMS' }}</span></td>
            <td class="muted" style="word-break: break-all">{{ j.source_url }}</td>
            <td><span class="tag" :class="statusClass(j.status)">{{ j.status }}</span></td>
            <td class="muted">{{ fmt(j.created_at) }}</td>
            <td><button class="link" @click="open(j)">log</button></td>
          </tr>
          <tr v-if="!items.length"><td colspan="6" class="muted">尚無任務。</td></tr>
        </tbody>
      </table>
    </div>

    <section v-if="selected" class="panel">
      <h2>任務 #{{ selected.id }}</h2>
      <div class="row" style="margin-bottom: 8px">
        <span class="tag" :class="statusClass(selected.status)">{{ selected.status }}</span>
        <span class="muted">scoreboard_id: {{ selected.scoreboard_id || '—' }}</span>
      </div>
      <pre class="log">{{ selected.log || '(無輸出)' }}</pre>
    </section>
  </div>
</template>

<style scoped>
.admin-heading {
  margin-bottom: 16px;
  border-bottom: 1px solid var(--border);
}
.table-wrap {
  overflow-x: auto;
}
.log {
  max-height: 360px;
  overflow: auto;
  background: #20252b;
  color: #f4f6f8;
  border: 1px solid #20252b;
  padding: 12px 14px;
  font-family: var(--font-mono);
  font-size: 0.82rem;
  white-space: pre-wrap;
}
</style>
