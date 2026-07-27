<script setup lang="ts">
import { RouterView, RouterLink } from 'vue-router'
</script>

<template>
  <div class="admin-layout">
    <aside class="side">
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
  display: flex;
  gap: 22px;
  align-items: flex-start;
}
.side {
  width: 140px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  position: sticky;
  top: 12px;
}
.side a {
  color: var(--text);
  padding: 6px 10px;
  border-radius: var(--radius);
}
.side a.router-link-active {
  background: var(--accent-weak);
  color: var(--accent);
}
.content {
  flex: 1;
  min-width: 0;
}
</style>