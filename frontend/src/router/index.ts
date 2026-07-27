import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { setSeo, setNoIndex } from '../utils/seo'

const routes: RouteRecordRaw[] = [
  { path: '/', name: 'home', component: () => import('../views/HomeView.vue') },
  { path: '/s/:slug', name: 'scoreboard', component: () => import('../views/ScoreboardView.vue'), props: true },

  { path: '/admin/login', name: 'admin-login', component: () => import('../views/admin/LoginView.vue') },
  {
    path: '/admin',
    component: () => import('../views/admin/AdminLayout.vue'),
    meta: { auth: true },
    children: [
      { path: '', name: 'admin-home', component: () => import('../views/admin/DashboardView.vue') },
      { path: 'scoreboards', name: 'admin-scoreboards', component: () => import('../views/admin/ScoreboardsView.vue') },
      { path: 'sources', name: 'admin-sources', component: () => import('../views/admin/SourcesView.vue') },
      { path: 'jobs', name: 'admin-jobs', component: () => import('../views/admin/JobsView.vue') },
    ],
  },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.beforeEach(async (to) => {
  const auth = useAuthStore()
  if (!auth.ready) {
    await auth.check()
  }
  if (to.meta.auth && !auth.isLoggedIn) {
    return { name: 'admin-login', query: { next: to.fullPath } }
  }
})

// SEO: admin pages are noindex; everything else defaults to indexable.
// Per-page title/description are refined inside the view components.
router.afterEach((to) => {
  if (to.path.startsWith('/admin')) {
    setNoIndex()
  } else if (to.name === 'home') {
    setSeo()
  }
})

export default router