<script setup lang="ts">
import mobileBrandMark from '../../../assets/mobile/brand-mark.svg';
import MobilePageLayout from '../../../layouts/mobile/MobilePageLayout.vue';
</script>

<template>
  <MobilePageLayout eyebrow="页面状态" title="未找到页面">
    <template #brand>
      <img :src="mobileBrandMark" width="24" height="24" alt="" />
    </template>

    <section class="mobile-not-found" aria-labelledby="mobile-not-found-title">
      <p class="mobile-not-found__code">404</p>
      <h2 id="mobile-not-found-title">当前地址不可用</h2>
      <p>请返回首页继续操作。</p>
      <router-link class="mobile-not-found__back" to="/">返回首页</router-link>
    </section>
  </MobilePageLayout>
</template>

<style scoped src="../../../styles/mobile/not-found.css"></style>
