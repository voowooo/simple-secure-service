<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    variant?: 'error' | 'success' | 'info'
  }>(),
  {
    variant: 'info',
  },
)

const variantClasses = {
  error: 'bg-red-500/15 text-red-200',
  success: 'bg-green-500/15 text-green-200',
  info: 'bg-white/10 text-text-primary',
}

const role = computed(() => (props.variant === 'success' ? 'status' : 'alert'))
</script>

<template>
  <p :class="['rounded-lg px-4 py-3 text-sm', variantClasses[variant]]" :role="role">
    <slot />
  </p>
</template>
