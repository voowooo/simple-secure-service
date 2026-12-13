import { createRouter, createWebHistory } from 'vue-router'
import type { RouteRecordRaw } from 'vue-router'
import { apiRequest } from '../lib/api'
import { supabase } from '../lib/supabase'

declare module 'vue-router' {
  interface RouteMeta {
    title?: string
    requiresAuth?: boolean
    requiresAdmin?: boolean
    guestOnly?: boolean
  }
}

const routes: RouteRecordRaw[] = [
  {
    path: '/',
    name: 'home',
    component: () => import('../views/HomeView.vue'),
    meta: { title: 'Главная' },
  },
  {
    path: '/login',
    name: 'login',
    component: () => import('../views/SignInView.vue'),
    meta: { title: 'Вход', guestOnly: true },
  },
  {
    path: '/signup',
    name: 'signup',
    component: () => import('../views/SignUpView.vue'),
    meta: { title: 'Регистрация', guestOnly: true },
  },
  {
    path: '/profile',
    name: 'profile',
    component: () => import('../views/ProfileView.vue'),
    meta: { title: 'Профиль', requiresAuth: true },
  },
  {
    path: '/users/:id',
    name: 'user-profile',
    component: () => import('../views/UserProfileView.vue'),
    meta: { title: 'Профиль пользователя' },
  },
  {
    path: '/admin/verification',
    name: 'admin-verification',
    component: () => import('../views/AdminVerificationView.vue'),
    meta: {
      title: 'Заявки на галочку',
      requiresAuth: true,
      requiresAdmin: true,
    },
  },
  {
    path: '/account',
    redirect: { name: 'profile' },
  },
  {
    path: '/:pathMatch(.*)*',
    name: 'not-found',
    component: () => import('../views/NotFoundView.vue'),
    meta: { title: 'Страница не найдена' },
  },
]

export const router = createRouter({
  history: createWebHistory(import.meta.env.BASE_URL),
  routes,
  scrollBehavior: () => ({ top: 0 }),
})

router.beforeEach(async (to) => {
  document.title = to.meta.title ? `${to.meta.title} — ЭТОСТЬ` : 'ЭТОСТЬ'

  if (!to.meta.requiresAuth && !to.meta.guestOnly) return true
  if (!supabase) return true

  const { data } = await supabase.auth.getSession()
  const isAuthenticated = Boolean(data.session)

  if (to.meta.requiresAuth && !isAuthenticated) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }

  if (to.meta.requiresAdmin) {
    try {
      const data = await apiRequest<{ is_admin?: boolean }>('/api/me')
      if (data.is_admin !== true) {
        return { name: 'home' }
      }
    } catch {
      return { name: 'home' }
    }
  }

  if (to.meta.guestOnly && isAuthenticated) {
    return { name: 'profile' }
  }

  return true
})
