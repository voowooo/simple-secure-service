<script setup lang="ts">
const model = defineModel<string>({ required: true })

withDefaults(
  defineProps<{
    id: string
    label: string
    type?: string
    name?: string
    autocomplete?: string
    placeholder?: string
    required?: boolean
    minlength?: number
  }>(),
  {
    type: 'text',
    required: false,
  },
)
</script>

<template>
  <div class="space-y-1">
    <label :for="id" class="text-sm font-medium text-secondary">{{ label }}</label>
    <input
      :id="id"
      v-model="model"
      :type="type"
      :name="name ?? id"
      :autocomplete="autocomplete"
      :placeholder="placeholder"
      :required="required"
      :minlength="minlength"
      class="w-full rounded-lg border border-white/10 bg-bg px-4 py-3 text-text-primary placeholder:text-white/30 outline-none transition focus:border-white/30 focus:ring-2 focus:ring-white/10"
    />
  </div>
</template>
