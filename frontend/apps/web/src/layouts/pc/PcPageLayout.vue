<script setup lang="ts">
defineProps<{
  eyebrow: string;
  title: string;
}>();
</script>

<template>
  <main class="pc-page-layout">
    <header class="pc-page-layout__header">
      <router-link class="pc-page-layout__brand" to="/" aria-label="业务前端首页">
        <slot name="brand" />
        <span>业务前端</span>
      </router-link>
      <nav class="pc-page-layout__nav" aria-label="主导航">
        <router-link to="/">工作台</router-link>
      </nav>
    </header>

    <div class="pc-page-layout__content">
      <p class="pc-page-layout__eyebrow">{{ eyebrow }}</p>
      <h1>{{ title }}</h1>
      <slot />
    </div>
  </main>
</template>

<style scoped src="../../styles/pc/layout.css"></style>
