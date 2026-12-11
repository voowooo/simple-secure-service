<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { useAuth } from '../../composables/useAuth'

const { user } = useAuth()
</script>

<template>
  <footer class="rounded-2xl text-secondary">
    <nav class="mt-5 flex flex-col gap-2 text-sm" aria-label="Меню в футере">
      <RouterLink
        :to="{ name: 'home' }"
        class="text-secondary transition hover:text-text-primary hover:underline"
      >
        Лента
      </RouterLink>
      <RouterLink
        v-if="user"
        :to="{ name: 'profile' }"
        class="text-secondary transition hover:text-text-primary hover:underline"
      >
        Профиль
      </RouterLink>
      <template v-else>
        <RouterLink
          :to="{ name: 'login' }"
          class="text-secondary transition hover:text-text-primary hover:underline"
        >
          Вход
        </RouterLink>
        <RouterLink
          :to="{ name: 'signup' }"
          class="text-secondary transition hover:text-text-primary hover:underline"
        >
          Регистрация
        </RouterLink>
      </template>
    </nav>

    <p class="mt-6 pt-4 text-xs text-white/40">
      © 2026 «ETOST»
    </p>
  </footer>
</template>
