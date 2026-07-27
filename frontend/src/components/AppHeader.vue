<script setup lang="ts">
import { useAuthStore } from '../stores/auth'
import { useRouter } from 'vue-router'

const auth = useAuthStore()
const router = useRouter()

async function logout() {
  await auth.logout()
  router.push('/')
}
</script>

<template>
  <header class="app-header">
    <div class="container row between">
      <div class="row">
        <RouterLink to="/" class="brand">記分板封存</RouterLink>
      </div>
      <nav class="row">
        <RouterLink to="/">總覽</RouterLink>
        <template v-if="auth.isLoggedIn">
          <RouterLink to="/admin">管理</RouterLink>
          <RouterLink to="/admin/scoreboards">記分板</RouterLink>
          <RouterLink to="/admin/sources">來源</RouterLink>
          <RouterLink to="/admin/jobs">任務</RouterLink>
          <button class="link" @click="logout">登出</button>
        </template>
        <template v-else>
          <RouterLink to="/admin/login">管理員登入</RouterLink>
        </template>
      </nav>
    </div>
  </header>
</template>

<style scoped>
.app-header {
  border-bottom: 1px solid var(--border);
  background: var(--surface);
  margin-bottom: 22px;
}
.app-header .container {
  padding-top: 12px;
  padding-bottom: 12px;
}
.brand {
  font-weight: 600;
  font-size: 1rem;
  color: var(--text);
}
nav a {
  color: var(--text);
  padding: 4px 2px;
}
nav a.router-link-active {
  color: var(--accent);
  border-bottom: 2px solid var(--accent);
}
nav .row {
  gap: 16px;
}
</style>