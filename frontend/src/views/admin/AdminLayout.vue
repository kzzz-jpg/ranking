<script setup lang="ts">
import { RouterView, RouterLink } from 'vue-router'
</script>

<template>
  <div class="admin-layout">
    <aside class="side">
      <div class="side-title">Admin</div>
      <RouterLink to="/admin">概覽</RouterLink>
      <RouterLink to="/admin/scoreboards">記分板</RouterLink>
      <RouterLink to="/admin/sources">來源</RouterLink>
      <RouterLink to="/admin/jobs">任務</RouterLink>
    </aside>
    <section class="content">
      <RouterView />
    </section>
  </div>
</template>

<style scoped>
.admin-layout {
  display: grid;
  grid-template-columns: 160px minmax(0, 1fr);
  gap: 24px;
  align-items: flex-start;
}
.side {
  display: flex;
  flex-direction: column;
  gap: 4px;
  position: sticky;
  top: 92px;
  padding: 8px 0;
  background: transparent;
  border: 1px solid var(--border);
}
.side-title {
  color: var(--muted-2);
  font-family: var(--font-mono);
  font-size: 0.72rem;
  padding: 4px 10px 8px;
  text-transform: uppercase;
}
.side a {
  color: var(--muted);
  padding: 8px 10px;
  border-left: 2px solid transparent;
  font-weight: 620;
  text-decoration: none;
}
.side a.router-link-active {
  background: var(--surface-2);
  border-left-color: var(--accent);
  color: var(--text);
}
.content {
  flex: 1;
  min-width: 0;
}

@media (max-width: 780px) {
  .admin-layout {
    grid-template-columns: 1fr;
  }
  .side {
    position: static;
    flex-direction: row;
    overflow-x: auto;
    gap: 0;
    padding: 0;
    border-left: none;
    border-right: none;
    background: rgba(255, 255, 255, 0.72);
  }
  .side-title {
    display: none;
  }
  .side a {
    flex: 0 0 auto;
    border-left: none;
    border-bottom: 2px solid transparent;
    white-space: nowrap;
  }
  .side a.router-link-active {
    border-left-color: transparent;
    border-bottom-color: var(--accent);
  }
}
</style>
