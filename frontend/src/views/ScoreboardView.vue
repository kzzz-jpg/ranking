<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, type Scoreboard } from '../api'
import DomjudgeStandings from '../components/DomjudgeStandings.vue'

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

const rawURL = computed(() => `/raw/${props.slug}/`)
</script>

<template>
  <div>
    <p v-if="loading" class="muted">載入中…</p>
    <p v-else-if="error" class="error">{{ error }}</p>
    <template v-else-if="sb">
      <div class="row between" style="margin-bottom: 12px">
        <div>
          <RouterLink to="/" class="muted">← 返回總覽</RouterLink>
          <h1 style="margin: 4px 0 0">{{ sb.title }}</h1>
          <p class="muted" style="margin: 0">
            <span v-if="sb.category">{{ sb.category }}</span>
            <span v-if="sb.year"> · {{ sb.year }}</span>
            · {{ sb.type === 'domjudge' ? 'DOMjudge' : 'CMS' }}
          </p>
        </div>
        <a v-if="sb.external_url" :href="sb.external_url" target="_blank" rel="noopener" class="tag accent"
          >原始頁面</a
        >
      </div>

      <div v-if="sb.type === 'cms'" class="frame-wrap">
        <iframe :src="rawURL" title="scoreboard" frameborder="0"></iframe>
      </div>

      <DomjudgeStandings v-else :slug="props.slug" />
    </template>
  </div>
</template>

<style scoped>
.frame-wrap {
  border: 1px solid var(--border);
  border-radius: var(--radius);
  background: var(--surface);
  overflow: hidden;
}
.frame-wrap iframe {
  display: block;
  width: 100%;
  height: 80vh;
  min-height: 600px;
  border: 0;
}
</style>