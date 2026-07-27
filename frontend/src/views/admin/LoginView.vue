<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../../stores/auth'

const auth = useAuthStore()
const route = useRoute()
const router = useRouter()

const username = ref('')
const password = ref('')
const error = ref('')
const busy = ref(false)

async function submit() {
  error.value = ''
  busy.value = true
  try {
    await auth.login(username.value, password.value)
    const next = (route.query.next as string) || '/admin'
    router.push(next)
  } catch (e: any) {
    error.value = e.message || '登入失敗'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div style="max-width: 360px; margin: 48px auto">
    <h1>管理員登入</h1>
    <form @submit.prevent="submit">
      <label class="field">
        <span>帳號</span>
        <input v-model="username" type="text" autocomplete="username" required />
      </label>
      <label class="field">
        <span>密碼</span>
        <input v-model="password" type="password" autocomplete="current-password" required />
      </label>
      <p v-if="error" class="error">{{ error }}</p>
      <button class="primary" :disabled="busy" style="width: 100%">登入</button>
    </form>
  </div>
</template>