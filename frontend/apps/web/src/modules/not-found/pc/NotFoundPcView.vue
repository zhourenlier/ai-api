<script setup lang="ts">
import PcPageLayout from '../../../layouts/pc/PcPageLayout.vue';
import pcBrandMark from '../../../assets/pc/brand-mark.svg';
</script>

<template>
  <PcPageLayout eyebrow="页面状态" title="未找到页面">
    <template #brand>
      <img :src="pcBrandMark" width="28" height="28" alt="" />
    </template>

    <section class="pc-not-found" aria-labelledby="not-found-title">
      <p class="pc-not-found__code">404</p>
      <h2 id="not-found-title">当前地址没有对应的业务页面</h2>
      <router-link class="pc-not-found__back" to="/">返回工作台</router-link>
    </section>
  </PcPageLayout>
</template>

<style scoped src="../../../styles/pc/not-found.css"></style>
