<script setup lang="ts">
import mobileBrandMark from '../../../assets/mobile/brand-mark.svg';
import MobilePageLayout from '../../../layouts/mobile/MobilePageLayout.vue';
import HomeSandboxPanel from '../shared/HomeSandboxPanel.vue';
</script>

<template>
  <MobilePageLayout eyebrow="DEV / TEST SANDBOX" title="多子产品联调">
    <template #brand>
      <img :src="mobileBrandMark" width="24" height="24" alt="" />
    </template>
    <HomeSandboxPanel variant="mobile" />
  </MobilePageLayout>
</template>

<style src="../../../styles/mobile/home.css"></style>
