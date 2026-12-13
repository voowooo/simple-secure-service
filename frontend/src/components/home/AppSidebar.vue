<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { RouteLocationRaw } from 'vue-router'
import AppLogo from '../AppLogo.vue'
import { useAuth } from '../../composables/useAuth'

const { user, isAdmin } = useAuth()

const menuItems = computed<{ label: string; to: RouteLocationRaw }[]>(() => {
  const items: { label: string; to: RouteLocationRaw }[] = [
    { label: 'Лента', to: { name: 'home' } },
  ]

  if (user.value) {
    items.push({ label: 'Профиль', to: { name: 'profile' } })
    if (isAdmin.value) {
      items.push({ label: 'Заявки', to: { name: 'admin-verification' } })
    }
  } else {
    items.push({ label: 'Вход', to: { name: 'login' } })
    items.push({ label: 'Регистрация', to: { name: 'signup' } })
  }

  return items
})
</script>

<template>
  <aside class="flex flex-col gap-6 rounded-2xl p-6 shadow-sm min-[900px]:sticky min-[900px]:top-6 min-[900px]:min-h-[calc(100vh-3rem)]">
    <RouterLink :to="{ name: 'home' }" class="w-full flex justify-center" aria-label="ЭТОСТЬ — на главную">
      <AppLogo size="md" subtitle="ETOST" spin />
    </RouterLink>

    <nav class="flex flex-row flex-wrap gap-1 min-[900px]:flex-col" aria-label="Главное меню">
      <RouterLink
        v-for="item in menuItems"
        :key="item.label"
        :to="item.to"
        class="rounded-lg px-3 py-3 text-md font-medium text-secondary transition hover:bg-white/5 hover:text-text-primary"
        exact-active-class="bg-white/10 text-text-primary hover:bg-white/10 hover:text-text-primary"
      >
        {{ item.label }}
      </RouterLink>
    </nav>

    <div class="mt-auto hidden border-t border-white/10 pt-4 min-[900px]:block">
      <template v-if="user">
        <p class="text-xs uppercase tracking-wide text-secondary">Вы вошли как</p>
        <RouterLink
          :to="{ name: 'profile' }"
          class="mt-1 block truncate text-sm font-semibold text-text-primary hover:underline"
          :title="user.email"
        >
          {{ user.email }}
        </RouterLink>
      </template>
      <p v-else class="text-sm leading-relaxed text-secondary">
        Войдите или создайте аккаунт, чтобы открыть профиль.
      </p>
    </div>
  </aside>
</template>
