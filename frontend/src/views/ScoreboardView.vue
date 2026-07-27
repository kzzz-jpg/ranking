<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { api, type Scoreboard } from '../api'
import DomjudgeStandings from '../components/DomjudgeStandings.vue'
import { setSeo } from '../utils/seo'

const props = defineProps<{ slug: string }>()

const sb = ref<Scoreboard | null>(null)
const error = ref('')
const loading = ref(true)

onMounted(async () => {
  try {
    sb.value = await api.getScoreboard(props.slug)
  } catch (e: any) {
    error.value = e.message
  } finally {
    loading.value = false
  }
})

// Reflect the loaded scoreboard into <title>/meta so each contest page is
// individually discoverable in search results.
watch(
  sb,
  (s) => {
    if (!s) return
    const typeLabel = s.type === 'domjudge' ? 'DOMjudge' : 'CMS'
    const year = s.year ? ` ${s.year}` : ''
    setSeo({
      title: s.title,
      description: `${s.title}${year}的記分板，${typeLabel} 排名與成績。`,
      type: 'article',
    })
  },
  { immediate: true },
)

// Archived CMS trees are served from a separate raw subdomain (VITE_RAW_ORIGIN)
// so third-party dump scripts cannot reach the admin API/cookies on the main
// origin. Falls back to the same-origin /raw path in dev.
const rawOrigin = import.meta.env.VITE_RAW_ORIGIN || ''
const rawURL = computed(() => `${rawOrigin}/raw/${props.slug}/`)
</script>

<template>
  <div class="scoreboard-page">
    <p v-if="loading" class="muted">載入中…</p>
    <p v-else-if="error" class="error">{{ error }}</p>
    <template v-else-if="sb">
      <div class="scoreboard-header">
        <div>
          <RouterLink to="/" class="back-link">返回總覽</RouterLink>
          <p class="page-kicker">{{ sb.type === 'domjudge' ? 'DOMjudge 排名' : 'CMS 排名' }}</p>
          <h1>{{ sb.title }}</h1>
          <p class="meta">
            <span v-if="sb.category">{{ sb.category }}</span>
            <span v-if="sb.year"> · {{ sb.year }}</span>
          </p>
        </div>
        <a v-if="sb.external_url" :href="sb.external_url" target="_blank" rel="noopener" class="source-link"
          >原始頁面</a
        >
      </div>

      <div v-if="sb.type === 'cms'" class="frame-wrap">
        <iframe
          :src="rawURL"
          title="scoreboard"
          frameborder="0"
          sandbox="allow-scripts allow-same-origin"
        ></iframe>
      </div>

      <DomjudgeStandings v-else :slug="props.slug" />
    </template>
  </div>
</template>

<style scoped>
.scoreboard-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-end;
  gap: 20px;
  padding: 0 0 18px;
  margin-bottom: 16px;
  border-bottom: 1px solid var(--border);
}
.scoreboard-header h1 {
  max-width: 860px;
  margin-bottom: 8px;
}
.back-link {
  display: inline-block;
  margin-bottom: 14px;
  color: var(--muted);
  font-weight: 620;
  text-decoration: none;
}
.back-link::before {
  content: "< ";
  font-family: var(--font-mono);
}
.meta {
  margin: 0;
  color: var(--muted);
}
.source-link {
  display: inline-flex;
  align-items: center;
  min-height: 36px;
  padding: 7px 12px;
  border: 1px solid #b9c9da;
  border-radius: var(--radius);
  background: var(--accent-weak);
  color: var(--accent-ink);
  font-weight: 650;
  text-decoration: none;
  white-space: nowrap;
}
.frame-wrap {
  border: 1px solid var(--border-strong);
  background: var(--surface);
  overflow: hidden;
  box-shadow: var(--shadow);
}
.frame-wrap iframe {
  display: block;
  width: 100%;
  height: calc(100vh - 210px);
  min-height: 600px;
  border: 0;
}

@media (max-width: 680px) {
  .scoreboard-header {
    align-items: flex-start;
    flex-direction: column;
    gap: 12px;
    padding-bottom: 14px;
  }
  .scoreboard-header h1 {
    margin-bottom: 6px;
  }
  .source-link {
    width: 100%;
    justify-content: center;
  }
  .frame-wrap {
    margin-inline: -9px;
  }
  .frame-wrap iframe {
    height: calc(100vh - 190px);
    min-height: 480px;
  }
}
</style>
