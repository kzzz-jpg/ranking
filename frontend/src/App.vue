<script setup lang="ts">
import { onMounted } from 'vue'
import { useAuthStore } from './stores/auth'
import AppHeader from './components/AppHeader.vue'

const auth = useAuthStore()
onMounted(() => auth.check())
</script>

<template>
  <AppHeader />
  <main class="container">
    <RouterView />
  </main>
</template>