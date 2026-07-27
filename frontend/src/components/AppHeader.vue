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
    <div class="container header-inner">
      <div class="brand-wrap">
        <RouterLink to="/" class="brand">Kzzz Rank</RouterLink>
      </div>
      <nav>
        <RouterLink to="/" exact-active-class="router-link-exact-active">總覽</RouterLink>
        <template v-if="auth.isLoggedIn">
          <RouterLink to="/admin">管理</RouterLink>
          <RouterLink to="/admin/scoreboards">記分板</RouterLink>
          <RouterLink to="/admin/sources">來源</RouterLink>
          <RouterLink to="/admin/jobs">任務</RouterLink>
          <button class="link" @click="logout">登出</button>
        </template>
      </nav>
    </div>
  </header>
</template>

<style scoped>
.app-header {
  border-bottom: 1px solid rgba(174, 180, 186, 0.55);
  background:
    linear-gradient(rgba(232, 238, 245, 0.48), rgba(250, 251, 251, 0.72)),
    var(--surface-tint);
  backdrop-filter: blur(12px);
  margin-bottom: 24px;
  position: sticky;
  top: 0;
  z-index: 20;
}
.header-inner {
  min-height: 54px;
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 20px;
}
.brand-wrap {
  display: flex;
  align-items: baseline;
  min-width: 0;
}
.brand {
  font-weight: 700;
  font-size: 1.02rem;
  color: var(--text);
  text-decoration: none;
  white-space: nowrap;
}
nav a,
nav button.link {
  color: var(--muted);
  padding: 7px 2px;
  font-weight: 620;
  text-decoration: none;
  white-space: nowrap;
}
nav a.router-link-active,
nav a.router-link-exact-active {
  color: var(--text);
  box-shadow: inset 0 -2px 0 var(--accent);
}
nav {
  display: flex;
  align-items: center;
  gap: 16px;
  overflow-x: auto;
}

@media (max-width: 720px) {
  .app-header {
    margin-bottom: 18px;
  }
  .header-inner {
    min-height: 50px;
    align-items: center;
    flex-direction: row;
    gap: 14px;
  }
  .brand {
    font-size: 0.98rem;
  }
  nav {
    flex: 1;
    justify-content: flex-start;
    gap: 14px;
    min-width: 0;
  }
}
</style>
