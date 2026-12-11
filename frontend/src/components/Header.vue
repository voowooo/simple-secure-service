<script setup lang="ts">
import { RouterLink } from 'vue-router';

</script>

<template>
    <header class="w-full h-30 bg-dark-red/50 backdrop-blur-sm sticky top-0 z-50">
        <div class="max-w-main mx-auto h-full py-2 grid grid-cols-3 justify-center items-center">
            <nav class="w-full flex justify-center items-center">
                <RouterLink to="/">home</RouterLink>
                <RouterLink to="/signup">signup</RouterLink>
            </nav>
            <div class="w-full flex justify-center items-center">
                <div class="perspective-[600px]">
                    <h1 class="animate-spin-3d inline-block text-6xl font-bold text-dark-red">
                        ЭТОСТЬ
                    </h1>
                </div>
            </div>
            <div class="w-full flex justify-center items-center">

            </div>
        </div>
    </header>
</template>
