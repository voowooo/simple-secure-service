<script setup lang="ts">
import AlertMessage from './AlertMessage.vue'
import { isSupabaseConfigured } from '../lib/supabase'
</script>

<template>
  <AlertMessage v-if="!isSupabaseConfigured" variant="info">
    Supabase не настроен. Скопируйте <code>frontend/.env.example</code> в
    <code>frontend/.env</code> и укажите publishable key проекта.
  </AlertMessage>
</template>
