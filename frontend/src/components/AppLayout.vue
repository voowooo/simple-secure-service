<script setup lang="ts">
import AppAside from './home/AppAside.vue'
import AppSidebar from './home/AppSidebar.vue'
</script>

<template>
  <div class="mx-auto max-w-main px-4 py-6">
    <div class="grid grid-cols-1 gap-6 min-[900px]:grid-cols-[200px_minmax(0,1fr)_220px] min-[900px]:items-start xl:grid-cols-[240px_minmax(0,1fr)_260px]">
      <AppSidebar />

      <main class="min-w-0">
        <slot />
      </main>

      <AppAside />
    </div>
  </div>
</template>
