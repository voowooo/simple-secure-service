<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    text?: string
    subtitle?: string
    size?: 'sm' | 'md' | 'lg'
    color?: 'primary' | 'secondary' | 'inherit'
    spin?: boolean
  }>(),
  {
    text: 'ЭТОСТЬ',
    size: 'md',
    color: 'primary',
    spin: false,
  },
)

const sizeClasses = {
  sm: 'text-xl',
  md: 'text-3xl',
  lg: 'text-6xl',
}

const colorClasses = {
  primary: 'text-text-primary',
  secondary: 'text-secondary',
  inherit: '',
}

const subtitleColorClasses = {
  primary: 'text-secondary',
  secondary: 'text-white/40',
  inherit: '',
}

const mainClasses = computed(() => [
  'font-bold tracking-tight',
  sizeClasses[props.size],
  colorClasses[props.color],
  props.spin ? 'animate-spin-3d inline-block' : 'block',
])
</script>

<template>
  <div :class="spin ? 'perspective-[600px]' : ''">
    <span :class="mainClasses">{{ text }}</span>
    <span
      v-if="subtitle"
      :class="[
        'mt-1 block text-[10px] font-semibold uppercase tracking-[0.3em]',
        subtitleColorClasses[color],
      ]"
    >
    </span>
  </div>
</template>
