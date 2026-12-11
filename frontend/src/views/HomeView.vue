<script setup lang="ts">
import { onMounted } from 'vue'
import PostFeed from '../components/posts/PostFeed.vue'
import { useAuth } from '../composables/useAuth'
import { usePosts } from '../composables/usePosts'

const { user } = useAuth()
const {
  posts,
  isLoading,
  isSubmitting,
  errorMessage,
  loadPosts,
  createPost,
  updatePost,
  deletePost,
} = usePosts()

onMounted(() => {
  void loadPosts()
})
</script>

<template>
  <PostFeed
    title="Лента"
    subtitle="Последние записи сообщества."
    :posts="posts"
    :current-user-id="user?.id"
    :loading="isLoading"
    :submitting="isSubmitting"
    :error="errorMessage"
    :can-publish="Boolean(user)"
    empty-text="Пока нет постов. Станьте первым, кто опубликует запись."
    composer-placeholder="Поделитесь новостью или заметкой…"
    :on-create="createPost"
    :on-save="updatePost"
    :on-delete="deletePost"
    @retry="loadPosts()"
  />
</template>
