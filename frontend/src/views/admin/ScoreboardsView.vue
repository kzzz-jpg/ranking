<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, type Scoreboard } from '../../api'

const items = ref<Scoreboard[]>([])
const loading = ref(true)
const error = ref('')

const editing = ref<Scoreboard | null>(null)
const editForm = ref({ title: '', category: '', year: 0, status: 'published', external_url: '' })
const editMsg = ref('')

// upload
const upTitle = ref('')
const upCategory = ref('')
const upYear = ref<number | null>(null)
const upSlug = ref('')
const upFile = ref<File | null>(null)
const upMsg = ref('')
const upBusy = ref(false)

async function load() {
  loading.value = true
  try {
    const r = await api.adminListScoreboards()
    items.value = r.items
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
}
onMounted(load)

function startEdit(s: Scoreboard) {
  editing.value = s
  editForm.value = {
    title: s.title,
    category: s.category,
    year: s.year,
    status: s.status,
    external_url: s.external_url || '',
  }
  editMsg.value = ''
}
function cancelEdit() {
  editing.value = null
}

async function saveEdit() {
  if (!editing.value) return
  try {
    await api.updateScoreboard(editing.value.id, {
      title: editForm.value.title,
      category: editForm.value.category,
      year: editForm.value.year || 0,
      status: editForm.value.status as any,
      external_url: editForm.value.external_url,
    } as any)
    editMsg.value = '已儲存'
    await load()
    const fresh = items.value.find((x) => x.id === editing.value!.id)
    if (fresh) editing.value = fresh
  } catch (e: any) {
    editMsg.value = e.message
  }
}

async function del(s: Scoreboard) {
  if (!confirm(`刪除「${s.title}」？此操作會一併移除其檔案，無法復原。`)) return
  try {
    await api.deleteScoreboard(s.id)
    if (editing.value?.id === s.id) editing.value = null
    await load()
  } catch (e: any) {
    alert(e.message)
  }
}

function onFile(e: Event) {
  const f = (e.target as HTMLInputElement).files?.[0]
  upFile.value = f || null
}

async function upload() {
  if (!upFile.value) {
    upMsg.value = '請選擇 zip 檔'
    return
  }
  if (!upTitle.value.trim()) {
    upMsg.value = '請填比賽名稱'
    return
  }
  upBusy.value = true
  upMsg.value = ''
  try {
    const form = new FormData()
    form.append('file', upFile.value)
    form.append('title', upTitle.value)
    form.append('category', upCategory.value)
    if (upYear.value) form.append('year', String(upYear.value))
    if (upSlug.value) form.append('slug', upSlug.value)
    const r = await api.uploadZip(form)
    upMsg.value = `已匯入：${r.slug}`
    upTitle.value = upCategory.value = upSlug.value = ''
    upYear.value = null
    upFile.value = null
    ;(document.getElementById('upfile') as HTMLInputElement).value = ''
    await load()
  } catch (e: any) {
    upMsg.value = e.message
  } finally {
    upBusy.value = false
  }
}

function statusTag(s: string) {
  return s === 'published' ? 'ok' : 'warn'
}
function typeLabel(t: string) {
  return t === 'domjudge' ? 'DOMjudge' : 'CMS'
}
</script>

<template>
  <div class="admin-page">
    <div class="admin-heading">
      <p class="page-kicker">封存管理</p>
      <h1>記分板</h1>
    </div>

    <section class="panel form-panel">
      <h2>上傳 CMS dump（zip）</h2>
      <p class="muted" style="margin-top: -6px">把 <code>ranking/</code> 整包壓成 zip 上傳。Config.js 會自動修補。</p>
      <div class="row">
        <label class="field" style="flex: 2">
          <span>比賽名稱</span>
          <input v-model="upTitle" type="text" />
        </label>
        <label class="field" style="flex: 2">
          <span>分類（自由文字）</span>
          <input v-model="upCategory" type="text" />
        </label>
        <label class="field" style="width: 110px">
          <span>年份</span>
          <input v-model="upYear" type="number" />
        </label>
        <label class="field" style="width: 160px">
          <span>slug（可空，自動取）</span>
          <input v-model="upSlug" type="text" />
        </label>
      </div>
      <div class="row">
        <input id="upfile" type="file" accept=".zip" @change="onFile" style="flex: 1" />
        <button class="primary" :disabled="upBusy" @click="upload">{{ upBusy ? '上傳中…' : '上傳' }}</button>
      </div>
      <p v-if="upMsg" class="notice">{{ upMsg }}</p>
    </section>

    <section v-if="editing" class="panel form-panel">
      <h2>編輯：{{ editing.title }}</h2>
      <div class="row">
        <label class="field" style="flex: 2">
          <span>比賽名稱</span>
          <input v-model="editForm.title" type="text" />
        </label>
        <label class="field" style="flex: 2">
          <span>分類</span>
          <input v-model="editForm.category" type="text" />
        </label>
        <label class="field" style="width: 110px">
          <span>年份</span>
          <input v-model="editForm.year" type="number" />
        </label>
        <label class="field" style="width: 150px">
          <span>狀態</span>
          <select v-model="editForm.status">
            <option value="published">published</option>
            <option value="draft">draft</option>
          </select>
        </label>
      </div>
      <label class="field" v-if="editing.type === 'domjudge'">
        <span>原始頁面 URL（可空，iframe fallback）</span>
        <input v-model="editForm.external_url" type="url" />
      </label>
      <div class="row">
        <button class="primary" @click="saveEdit">儲存</button>
        <button @click="cancelEdit">取消</button>
        <span class="spacer"></span>
        <button class="danger" @click="del(editing)">刪除</button>
      </div>
      <p v-if="editMsg" class="notice">{{ editMsg }}</p>
    </section>

    <p v-if="loading" class="muted">載入中…</p>
    <p v-else-if="error" class="error">{{ error }}</p>
    <div v-else class="table-wrap">
      <table class="grid">
      <thead>
        <tr>
          <th style="width: 70px">年份</th>
          <th>比賽</th>
          <th>分類</th>
          <th style="width: 80px">類型</th>
          <th style="width: 90px">狀態</th>
          <th style="width: 130px"></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="s in items" :key="s.id">
          <td class="numeric">{{ s.year || '—' }}</td>
          <td>
            <RouterLink :to="`/s/${s.slug}`">{{ s.title }}</RouterLink>
            <div class="muted" style="font-size: 0.8rem">/{{ s.slug }}</div>
          </td>
          <td>{{ s.category || '—' }}</td>
          <td><span class="tag">{{ typeLabel(s.type) }}</span></td>
          <td><span class="tag" :class="statusTag(s.status)">{{ s.status }}</span></td>
          <td>
            <button class="link" @click="startEdit(s)">編輯</button>
          </td>
        </tr>
      </tbody>
      </table>
    </div>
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
.table-wrap {
  overflow-x: auto;
}
</style>
