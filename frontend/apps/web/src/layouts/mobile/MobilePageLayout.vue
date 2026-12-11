<script setup lang="ts">
defineProps<{
  eyebrow: string;
  title: string;
}>();
</script>

<template>
  <main class="mobile-page-layout">
    <header class="mobile-page-layout__header">
      <router-link class="mobile-page-layout__brand" to="/" aria-label="业务前端首页">
        <slot name="brand" />
        <span>业务前端</span>
      </router-link>
      <router-link class="mobile-page-layout__home" to="/">首页</router-link>
    </header>

    <div class="mobile-page-layout__content">
      <p class="mobile-page-layout__eyebrow">{{ eyebrow }}</p>
      <h1>{{ title }}</h1>
      <slot />
    </div>
  </main>
</template>

<style scoped src="../../styles/mobile/layout.css"></style>
