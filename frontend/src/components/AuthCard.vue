<script setup lang="ts">
import PageCard from './PageCard.vue'

defineProps<{
  title: string
  subtitle?: string
}>()

defineEmits<{
  submit: []
}>()
</script>

<template>
  <PageCard>
    <form class="space-y-5" @submit.prevent="$emit('submit')">
      <div>
        <h2 class="text-2xl font-bold text-text-primary">{{ title }}</h2>
        <p v-if="subtitle" class="mt-1 text-sm text-secondary">{{ subtitle }}</p>
      </div>

      <slot />
      <slot name="footer" />
    </form>
  </PageCard>
</template>
