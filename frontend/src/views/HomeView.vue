<script setup lang="ts">
import { onMounted, ref, computed } from 'vue'
import { api, type Scoreboard } from '../api'

const items = ref<Scoreboard[]>([])
const loading = ref(true)
const error = ref('')

onMounted(async () => {
  try {
    const r = await api.listScoreboards()
    items.value = r.items
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
})

// Group by category, then list year-desc within each group.
const groups = computed(() => {
  const map = new Map<string, Scoreboard[]>()
  for (const s of items.value) {
    const key = s.category || '未分類'
    if (!map.has(key)) map.set(key, [])
    map.get(key)!.push(s)
  }
  const out = [] as { category: string; items: Scoreboard[] }[]
  for (const [category, list] of map) {
    list.sort((a, b) => (b.year || 0) - (a.year || 0) || a.title.localeCompare(b.title))
    out.push({ category, items: list })
  }
  out.sort((a, b) => a.category.localeCompare(b.category, 'zh-Hant'))
  return out
})

function typeLabel(t: string) {
  return t === 'domjudge' ? 'DOMjudge' : 'CMS'
}
</script>

<template>
  <div>
    <h1>記分板封存</h1>
    <p class="muted">競程比賽記分板封存與瀏覽。</p>

    <p v-if="loading" class="muted">載入中…</p>
    <p v-else-if="error" class="error">{{ error }}</p>
    <p v-else-if="!groups.length" class="muted">目前沒有已發布的記分板。</p>

    <section v-for="g in groups" :key="g.category" class="panel">
      <h2>{{ g.category }}</h2>
      <table class="grid">
        <thead>
          <tr>
            <th style="width: 80px">年份</th>
            <th>比賽</th>
            <th style="width: 90px">類型</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="s in g.items" :key="s.id">
            <td class="numeric">{{ s.year || '—' }}</td>
            <td>
              <RouterLink :to="`/s/${s.slug}`">{{ s.title }}</RouterLink>
            </td>
            <td><span class="tag">{{ typeLabel(s.type) }}</span></td>
          </tr>
        </tbody>
      </table>
    </section>
  </div>
</template>