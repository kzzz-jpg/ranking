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

const yearRange = computed(() => {
  const years = items.value.map((x) => x.year).filter(Boolean)
  if (!years.length) return '—'
  const min = Math.min(...years)
  const max = Math.max(...years)
  return min === max ? String(max) : `${min}–${max}`
})

function typeLabel(t: string) {
  return t === 'domjudge' ? 'DOMjudge' : 'CMS'
}
</script>

<template>
  <div class="home">
    <section class="archive-head">
      <div>
        <h1>Kzzz Rank</h1>
        <p class="lead">歷年競程比賽記分板</p>
        <p class="source-note">
          部分記分板資料取自
          <a href="https://github.com/sorahisa-rank/sorahisa-rank.github.io" target="_blank" rel="noopener">sorahisa-rank</a>
          的公開封存。
        </p>
      </div>
      <div class="archive-meta">
        <span><b class="numeric">{{ items.length }}</b> 份</span>
        <span><b class="numeric">{{ groups.length }}</b> 類</span>
        <span><b class="numeric">{{ yearRange }}</b></span>
      </div>
    </section>

    <p v-if="loading" class="muted">載入中…</p>
    <p v-else-if="error" class="error">{{ error }}</p>
    <p v-else-if="!groups.length" class="muted">目前沒有已發布的記分板。</p>

    <template v-else>
      <section class="archive-list" aria-label="scoreboard archive">
        <article v-for="g in groups" :key="g.category" class="category-block">
          <div class="category-head">
            <h2>{{ g.category }}</h2>
            <span class="category-count numeric">{{ g.items.length }}</span>
          </div>
          <div class="score-list">
            <RouterLink v-for="s in g.items" :key="s.id" :to="`/s/${s.slug}`" class="score-row">
              <span class="score-year numeric">{{ s.year || '—' }}</span>
              <span class="score-main">
                <strong>{{ s.title }}</strong>
                <small>/{{ s.slug }}</small>
              </span>
              <span class="tag">{{ typeLabel(s.type) }}</span>
            </RouterLink>
          </div>
        </article>
      </section>
    </template>
  </div>
</template>

<style scoped>
.archive-head {
  display: flex;
  justify-content: space-between;
  gap: 22px;
  align-items: end;
  margin-bottom: 20px;
  padding: 0 0 16px;
  border-bottom: 1px solid var(--border);
}
.lead {
  max-width: 660px;
  margin-bottom: 0;
  color: var(--muted);
}
.source-note {
  margin: 6px 0 0;
  color: var(--muted-2);
  font-size: 0.84rem;
}
.source-note a {
  color: var(--accent-ink);
  font-weight: 620;
  text-decoration: none;
}
.source-note a:hover {
  text-decoration: underline;
}
.archive-meta {
  display: flex;
  gap: 18px;
  color: var(--muted);
  font-size: 0.9rem;
  white-space: nowrap;
}
.score-row {
  display: grid;
  grid-template-columns: 76px minmax(0, 1fr) auto;
  align-items: center;
  gap: 14px;
  color: var(--text);
  text-decoration: none;
}
.score-row:hover {
  background: rgba(255, 255, 255, 0.58);
  color: var(--accent-ink);
}
.archive-list {
  display: grid;
  gap: 18px;
}
.category-block {
  padding: 0 0 16px;
  border-bottom: 1px solid var(--border);
}
.category-head {
  display: flex;
  align-items: end;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 10px;
}
.category-head h2 {
  margin: 0;
}
.category-count {
  min-width: 0;
  height: auto;
  color: var(--muted);
  font-weight: 620;
}
.score-list {
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.62), rgba(240, 241, 242, 0.34)),
    var(--surface-tint);
  border: 1px solid rgba(174, 180, 186, 0.58);
  backdrop-filter: blur(8px);
  overflow: hidden;
}
.score-row {
  min-height: 52px;
  padding: 10px 12px;
  border-bottom: 1px solid rgba(174, 180, 186, 0.48);
}
.score-row:last-child {
  border-bottom: none;
}
.score-year {
  color: var(--muted);
  font-weight: 650;
}
.score-main {
  min-width: 0;
}
.score-main strong,
.score-row strong {
  display: block;
  overflow-wrap: anywhere;
}
.score-main small {
  display: block;
  color: var(--muted-2);
  font-family: var(--font-mono);
  font-size: 0.76rem;
  margin-top: 2px;
}

@media (max-width: 820px) {
  .archive-head {
    align-items: flex-start;
    flex-direction: column;
    gap: 12px;
  }
}

@media (max-width: 560px) {
  .archive-head {
    margin-bottom: 16px;
    padding-bottom: 14px;
  }
  .archive-meta {
    width: 100%;
    justify-content: space-between;
    gap: 10px;
    font-size: 0.84rem;
  }
  .category-block {
    padding-bottom: 14px;
  }
  .score-row {
    grid-template-columns: 46px minmax(0, 1fr);
    gap: 10px;
    min-height: 58px;
    padding: 10px;
  }
  .score-row .tag {
    grid-column: 2;
    justify-self: start;
  }
  .score-main small {
    font-size: 0.72rem;
  }
}
</style>
