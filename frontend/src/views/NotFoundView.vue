<script setup lang="ts">
import AppButton from '../components/AppButton.vue'
</script>

<template>
  <section class="mx-auto max-w-center-content py-24 text-center text-text-primary">
    <p class="text-7xl font-bold">404</p>
    <h2 class="mt-4 text-2xl font-bold">Страница не найдена</h2>
    <p class="mt-2 text-secondary">Похоже, такой страницы не существует.</p>
    <AppButton :to="{ name: 'home' }" :block="false" class="mt-8">
      На главную
    </AppButton>
  </section>
</template>
