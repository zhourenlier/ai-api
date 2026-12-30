<script setup lang="ts">
import pcBrandMark from '../../../assets/pc/brand-mark.svg';
import PcPageLayout from '../../../layouts/pc/PcPageLayout.vue';
import HomeSandboxPanel from '../shared/HomeSandboxPanel.vue';
</script>

<template>
  <PcPageLayout eyebrow="DEV / TEST SANDBOX" title="多子产品联调工作台">
    <template #brand>
      <img :src="pcBrandMark" width="28" height="28" alt="" />
    </template>
    <HomeSandboxPanel variant="pc" />
  </PcPageLayout>
</template>

<style src="../../../styles/pc/home.css"></style>
