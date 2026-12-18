<script setup lang="ts">
import { useProductSwitcher } from '../../shared/product/useProductSwitcher';

defineProps<{
  eyebrow: string;
  title: string;
}>();

const {
  productStore,
  draftKey,
  switchError,
  runtimeMode,
  defaultProductKey,
  applySwitch,
  resetDefault,
} = useProductSwitcher();
</script>

<template>
  <main class="pc-page-layout">
    <header class="pc-page-layout__header">
      <div class="pc-page-layout__left">
        <router-link class="pc-page-layout__brand" to="/" aria-label="开发联调沙盒首页">
          <slot name="brand" />
          <span>多子产品联调沙盒</span>
        </router-link>
        <span class="pc-page-layout__env-badge">DEV/TEST · {{ runtimeMode }}</span>
      </div>

      <div class="pc-page-layout__switcher">
        <span class="pc-page-layout__active-key" data-testid="active-product-key">
          product_key: <strong>{{ productStore.productKey }}</strong>
        </span>
        <form class="pc-page-layout__switch-form" @submit.prevent="applySwitch()">
          <input
            v-model="draftKey"
            type="text"
            placeholder="切换 product_key"
            aria-label="输入子产品 product_key"
          />
          <button type="submit">切换</button>
          <button
            v-if="!productStore.isDefaultProduct"
            type="button"
            class="pc-page-layout__reset"
            @click="resetDefault"
          >
            重置({{ defaultProductKey }})
          </button>
        </form>
      </div>
    </header>

    <div
      v-if="
        productStore.recentProductKeys.length > 1 || switchError || productStore.invalidQueryKey
      "
      class="pc-page-layout__subbar"
    >
      <div class="pc-page-layout__recent">
        <span>最近子产品：</span>
        <button
          v-for="item in productStore.recentProductKeys"
          :key="item"
          type="button"
          class="pc-page-layout__pill"
          :data-active="item === productStore.productKey"
          @click="applySwitch(item)"
        >
          {{ item }}
        </button>
      </div>
      <p v-if="switchError" class="pc-page-layout__error">{{ switchError }}</p>
      <p v-else-if="productStore.invalidQueryKey" class="pc-page-layout__error">
        URL 中的 product_key（{{ productStore.invalidQueryKey }}）格式非法，当前继续使用
        {{ productStore.productKey }}。
      </p>
    </div>

    <div class="pc-page-layout__content">
      <p class="pc-page-layout__eyebrow">{{ eyebrow }}</p>
      <h1>{{ title }}</h1>
      <slot />
    </div>
  </main>
</template>

<style scoped src="../../styles/pc/layout.css"></style>
