<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import type { RouteLocationRaw } from 'vue-router'

const props = withDefaults(
  defineProps<{
    to?: RouteLocationRaw
    type?: 'button' | 'submit' | 'reset'
    variant?: 'primary' | 'outline'
    disabled?: boolean
    block?: boolean
  }>(),
  {
    type: 'button',
    variant: 'primary',
    disabled: false,
    block: true,
  },
)

const variantClasses = {
  primary: 'bg-text-primary text-bg hover:bg-white/90',
  outline: 'border border-white/20 text-text-primary hover:bg-white/10',
}

const isLink = computed(() => props.to !== undefined)
const tag = computed(() => (isLink.value ? RouterLink : 'button'))

const componentProps = computed(() =>
  isLink.value
    ? { to: props.to }
    : { type: props.type, disabled: props.disabled },
)

const classes = computed(() => [
  'inline-flex items-center justify-center rounded-lg px-4 py-3 font-semibold transition',
  props.block ? 'w-full' : '',
  variantClasses[props.variant],
  !isLink.value && props.disabled
    ? 'cursor-not-allowed opacity-50'
    : 'cursor-pointer',
])
</script>

<template>
  <component :is="tag" v-bind="componentProps" :class="classes">
    <slot />
  </component>
</template>
