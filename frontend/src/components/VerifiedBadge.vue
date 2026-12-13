<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    size?: 'sm' | 'md'
  }>(),
  {
    size: 'sm',
  },
)

const sizeClass = computed(() => (props.size === 'md' ? 'size-5' : 'size-4'))
</script>

<template>
  <span
    class="inline-flex shrink-0 items-center text-sky-400"
    role="img"
    aria-label="Подтверждённый аккаунт"
    title="Подтверждённый аккаунт"
  >
    <svg
      :class="sizeClass"
      viewBox="0 0 20 20"
      fill="currentColor"
      aria-hidden="true"
    >
      <path
        fill-rule="evenodd"
        d="M10 18a8 8 0 1 0 0-16 8 8 0 0 0 0 16Zm3.857-9.809a.75.75 0 0 0-1.214-.882l-3.483 4.79-1.88-1.88a.75.75 0 1 0-1.06 1.061l2.5 2.5a.75.75 0 0 0 1.137-.089l4-5.5Z"
        clip-rule="evenodd"
      />
    </svg>
  </span>
</template>
