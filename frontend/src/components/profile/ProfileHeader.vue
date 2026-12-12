<script setup lang="ts">
import AppButton from '../AppButton.vue'

defineProps<{
  displayName: string
  email?: string
  userId: string
  memberSince: string
  initials: string
  avatar?: string
  isSigningOut: boolean
}>()

defineEmits<{
  signOut: []
}>()
</script>

<template>
  <section class="rounded-2xl bg-block p-6 shadow-sm">
    <div class="flex flex-wrap items-start justify-between gap-4">
      <div class="flex min-w-0 items-start gap-4">
        <div
          class="flex size-14 shrink-0 items-center justify-center rounded-full bg-bg text-text-primary"
          :class="avatar ? 'text-3xl leading-none' : 'text-xl font-bold'"
          aria-hidden="true"
        >
          {{ avatar || initials }}
        </div>

        <div class="min-w-0">
          <h1 class="truncate text-2xl font-bold text-text-primary">{{ displayName }}</h1>
          <p class="mt-1 break-all text-sm text-secondary">{{ email }}</p>
          <p class="mt-2 text-xs text-secondary">На сайте с {{ memberSince }}</p>
        </div>
      </div>

      <AppButton
        variant="outline"
        :block="false"
        :disabled="isSigningOut"
        @click="$emit('signOut')"
      >
        {{ isSigningOut ? 'Выходим…' : 'Выйти' }}
      </AppButton>
    </div>

    <dl class="mt-6 grid gap-3 text-sm sm:grid-cols-2">
      <div class="rounded-xl bg-bg p-4">
        <dt class="text-secondary">ID пользователя</dt>
        <dd class="mt-1 break-all font-mono text-xs text-text-primary">{{ userId }}</dd>
      </div>
      <div class="rounded-xl bg-bg p-4">
        <dt class="text-secondary">Email</dt>
        <dd class="mt-1 break-all font-medium text-text-primary">{{ email }}</dd>
      </div>
    </dl>
  </section>
</template>
