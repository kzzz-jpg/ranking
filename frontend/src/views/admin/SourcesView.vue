<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { api, type Source, type Job } from '../../api'

const items = ref<Source[]>([])
const error = ref('')

// create form
const fType = ref<'cms' | 'domjudge'>('cms')
const fURL = ref('')
const fBase = ref('')
const fCID = ref('')
const fUser = ref('')
const fSecret = ref('')
const fTitle = ref('')
const fCat = ref('')
const fMsg = ref('')

// fetch dialog
const fetchSrc = ref<Source | null>(null)
const fetchTitle = ref('')
const fetchCat = ref('')
const fetchYear = ref<number | null>(null)
const fetchSlug = ref('')
const fetchJob = ref<Job | null>(null)
let pollTimer: number | undefined

onMounted(load)
async function load() {
  try {
    const r = await api.listSources()
    items.value = r.items
  } catch (e: any) {
    error.value = e.message
  }
}

const createValid = computed(() => {
  if (fType.value === 'cms') return fURL.value.trim() !== ''
  return fBase.value.trim() !== '' && fCID.value.trim() !== ''
})

async function create() {
  fMsg.value = ''
  const body: any = {
    type: fType.value,
    default_title: fTitle.value,
    default_category: fCat.value,
  }
  if (fType.value === 'cms') body.url = fURL.value
  else {
    body.dj_api_base = fBase.value
    body.dj_contest_id = fCID.value
    body.dj_api_user = fUser.value
    if (fSecret.value) body.dj_api_secret = fSecret.value
  }
  try {
    await api.createSource(body)
    fURL.value = fBase.value = fCID.value = fUser.value = fSecret.value = fTitle.value = fCat.value = ''
    await load()
  } catch (e: any) {
    fMsg.value = e.message
  }
}

async function del(s: Source) {
  if (!confirm(`刪除來源 #${s.id}？`)) return
  try {
    await api.deleteSource(s.id)
    await load()
  } catch (e: any) {
    alert(e.message)
  }
}

function openFetch(s: Source) {
  fetchSrc.value = s
  fetchTitle.value = s.default_title || ''
  fetchCat.value = s.default_category || ''
  fetchYear.value = null
  fetchSlug.value = ''
  fetchJob.value = null
  if (pollTimer) window.clearInterval(pollTimer)
}

function closeFetch() {
  fetchSrc.value = null
  fetchJob.value = null
  if (pollTimer) window.clearInterval(pollTimer)
}

async function submitFetch() {
  if (!fetchSrc.value) return
  if (!fetchTitle.value.trim()) {
    alert('請填比賽名稱')
    return
  }
  try {
    const body: any = {
      title: fetchTitle.value,
      category: fetchCat.value,
    }
    if (fetchYear.value) body.year = fetchYear.value
    if (fetchSlug.value) body.slug = fetchSlug.value
    const r = await api.fetchSource(fetchSrc.value.id, body)
    const job = await api.getJob(r.job_id)
    fetchJob.value = job
    poll(job.id)
  } catch (e: any) {
    alert(e.message)
  }
}

function poll(id: number) {
  if (pollTimer) window.clearInterval(pollTimer)
  pollTimer = window.setInterval(async () => {
    try {
      const job = await api.getJob(id)
      fetchJob.value = job
      if (job.status === 'succeeded' || job.status === 'failed') {
        window.clearInterval(pollTimer)
        await load()
      }
    } catch {
      window.clearInterval(pollTimer)
    }
  }, 1500)
}

function statusClass(s: string) {
  if (s === 'succeeded') return 'ok'
  if (s === 'failed') return 'bad'
  return 'warn'
}
function desc(s: Source) {
  return s.type === 'cms' ? s.url : `${s.dj_api_base} · cid ${s.dj_contest_id}`
}
function fmt(t?: string) {
  return t ? new Date(t).toLocaleString('zh-Hant') : '—'
}
</script>

<template>
  <div>
    <div class="admin-heading">
      <p class="page-kicker">來源管理</p>
      <h1>來源</h1>
    </div>

    <section class="panel form-panel">
      <h2>新增來源</h2>
      <div class="row" style="margin-bottom: 8px">
        <label class="tag-radio"><input type="radio" value="cms" v-model="fType" /> CMS Ranking</label>
        <label class="tag-radio"><input type="radio" value="domjudge" v-model="fType" /> DOMjudge</label>
      </div>

      <template v-if="fType === 'cms'">
        <label class="field">
          <span>CMS Ranking base URL</span>
          <input v-model="fURL" type="url" placeholder="https://example/ranking/" />
        </label>
      </template>
      <template v-else>
        <div class="row">
          <label class="field" style="flex: 3">
            <span>DOMjudge API base</span>
            <input v-model="fBase" type="url" placeholder="https://domjudge.example" />
          </label>
          <label class="field" style="width: 160px">
            <span>Contest ID（短名或數字）</span>
            <input v-model="fCID" type="text" placeholder="preliminary" />
          </label>
        </div>
        <div class="row">
          <label class="field" style="flex: 1">
            <span>API user（公開場可留空）</span>
            <input v-model="fUser" type="text" />
          </label>
          <label class="field" style="flex: 1">
            <span>API secret（token，公開場可留空）</span>
            <input v-model="fSecret" type="password" placeholder="留空則沿用舊值" />
          </label>
        </div>
      </template>

      <div class="row create-row">
        <label class="field" style="flex: 1">
          <span>預設比賽名稱</span>
          <input v-model="fTitle" type="text" />
        </label>
        <label class="field" style="flex: 1">
          <span>預設分類</span>
          <input v-model="fCat" type="text" />
        </label>
        <button class="primary" :disabled="!createValid" @click="create">
          新增
        </button>
      </div>
      <p v-if="fMsg" class="error">{{ fMsg }}</p>
    </section>

    <p v-if="error" class="error">{{ error }}</p>
    <div class="table-wrap">
      <table class="grid">
      <thead>
        <tr>
          <th style="width: 60px">類型</th>
          <th>端點</th>
          <th>預設名稱 / 分類</th>
          <th style="width: 180px">上次抓取</th>
          <th style="width: 150px"></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="s in items" :key="s.id">
          <td><span class="tag">{{ s.type === 'domjudge' ? 'DOMjudge' : 'CMS' }}</span></td>
          <td>{{ desc(s) }}</td>
          <td>
            <div>{{ s.default_title || '—' }}</div>
            <div class="muted" style="font-size: 0.8rem">{{ s.default_category || '' }}</div>
          </td>
          <td class="muted">{{ fmt(s.last_fetched_at) }}</td>
          <td>
            <div class="source-actions">
            <button class="link" @click="openFetch(s)">抓取</button>
            <button class="link danger" @click="del(s)">刪除</button>
            </div>
          </td>
        </tr>
        <tr v-if="!items.length">
          <td colspan="5" class="muted">尚無來源。</td>
        </tr>
      </tbody>
      </table>
    </div>

    <section v-if="fetchSrc" class="panel form-panel fetch-panel">
      <h2>從來源 #{{ fetchSrc.id }} 抓取</h2>
      <p class="muted" style="margin-top: -6px">{{ desc(fetchSrc) }}</p>
      <div class="row">
        <label class="field" style="flex: 2">
          <span>比賽名稱</span>
          <input v-model="fetchTitle" type="text" />
        </label>
        <label class="field" style="flex: 2">
          <span>分類</span>
          <input v-model="fetchCat" type="text" />
        </label>
        <label class="field" style="width: 110px">
          <span>年份（可空）</span>
          <input v-model="fetchYear" type="number" />
        </label>
        <label class="field" style="width: 160px">
          <span>slug（可空）</span>
          <input v-model="fetchSlug" type="text" />
        </label>
      </div>
      <div class="row">
        <button class="primary" @click="submitFetch" :disabled="!!fetchJob && fetchJob.status !== 'failed'">
          開始抓取
        </button>
        <button @click="closeFetch">關閉</button>
        <span v-if="fetchJob" class="row" style="gap: 8px">
          <span class="tag" :class="statusClass(fetchJob.status)">{{ fetchJob.status }}</span>
          <RouterLink v-if="fetchJob.scoreboard_id" :to="`/admin/scoreboards`">查看記分板</RouterLink>
        </span>
      </div>
      <pre v-if="fetchJob?.log" class="log">{{ fetchJob.log }}</pre>
    </section>
  </div>
</template>

<style scoped>
.admin-heading {
  margin-bottom: 16px;
  border-bottom: 1px solid var(--border);
}
.form-panel {
  border-top: 2px solid var(--border-strong);
}
.fetch-panel {
  margin-top: 18px;
}
.table-wrap {
  overflow-x: auto;
}
.create-row {
  align-items: flex-end;
}
.create-row .field {
  margin-bottom: 0;
}
.source-actions {
  display: flex;
  align-items: center;
  gap: 16px;
  white-space: nowrap;
}
.tag-radio {
  display: inline-flex;
  gap: 6px;
  align-items: center;
  color: var(--text);
  margin-right: 12px;
}
.log {
  max-height: 240px;
  overflow: auto;
  background: var(--surface-2);
  border: 1px solid var(--border);
  padding: 10px 12px;
  font-family: var(--font-mono);
  font-size: 0.82rem;
  white-space: pre-wrap;
}
</style>
