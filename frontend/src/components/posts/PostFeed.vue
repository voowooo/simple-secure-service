<script setup lang="ts">
import { computed } from 'vue'
import AlertMessage from '../AlertMessage.vue'
import PostCard from './PostCard.vue'
import PostComposer from './PostComposer.vue'
import { formatPostCount } from '../../lib/post-time'
import type { Post } from '../../types/post'

const props = withDefaults(
  defineProps<{
    title: string
    posts: Post[]
    subtitle?: string
    currentUserId?: string
    currentUserAvatar?: string
    loading?: boolean
    submitting?: boolean
    error?: string
    canPublish?: boolean
    emptyText?: string
    composerPlaceholder?: string
    onCreate?: (content: string, image?: File) => Promise<boolean>
    onSave?: (id: string, content: string) => Promise<boolean>
    onDelete?: (id: string) => Promise<boolean>
    onReplaceImage?: (id: string, image: File) => Promise<boolean>
    onRemoveImage?: (id: string) => Promise<boolean>
  }>(),
  {
    subtitle: '',
    currentUserId: '',
    currentUserAvatar: '',
    loading: false,
    submitting: false,
    error: '',
    canPublish: false,
    emptyText: 'Пока нет постов.',
    composerPlaceholder: 'Что нового?',
  },
)

const emit = defineEmits<{
  retry: []
}>()

const countLabel = computed(() => formatPostCount(props.posts.length))
</script>

<template>
  <section class="min-w-0 mx-auto w-full max-w-center-content space-y-4" :aria-label="title">
    <header class="rounded-2xl bg-block p-6 shadow-sm">
      <div class="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 class="text-2xl font-bold text-text-primary">{{ title }}</h1>
          <p v-if="subtitle" class="mt-1 text-sm text-secondary">{{ subtitle }}</p>
        </div>
        <span class="rounded-full bg-white/10 px-3 py-1 text-xs font-semibold text-text-primary">
          {{ countLabel }}
        </span>
      </div>
    </header>

    <PostComposer
      v-if="canPublish"
      :is-submitting="submitting"
      :placeholder="composerPlaceholder"
      :on-publish="onCreate"
    />

    <AlertMessage v-if="error" variant="error">
      <span>{{ error }}</span>
      <button
        type="button"
        class="ml-2 cursor-pointer font-semibold underline"
        @click="emit('retry')"
      >
        Повторить
      </button>
    </AlertMessage>

    <p v-if="loading" class="rounded-2xl bg-block p-6 text-sm text-secondary">
      Загружаем посты…
    </p>

    <template v-else>
      <p v-if="!posts.length && !error" class="rounded-2xl bg-block p-6 text-sm text-secondary">
        {{ emptyText }}
      </p>

      <PostCard
        v-for="post in posts"
        :key="post.id"
        :post="post"
        :current-user-id="currentUserId"
        :current-user-avatar="currentUserAvatar"
        :on-save="onSave"
        :on-delete="onDelete"
        :on-replace-image="onReplaceImage"
        :on-remove-image="onRemoveImage"
      />
    </template>
  </section>
</template>
