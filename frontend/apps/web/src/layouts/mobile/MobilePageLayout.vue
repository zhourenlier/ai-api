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
  <main class="mobile-page-layout">
    <header class="mobile-page-layout__header">
      <router-link class="mobile-page-layout__brand" to="/" aria-label="开发联调沙盒首页">
        <slot name="brand" />
        <span>联调沙盒</span>
      </router-link>
      <span class="mobile-page-layout__env-badge">{{ runtimeMode }}</span>
    </header>

    <section class="mobile-page-layout__switcher" aria-label="子产品切换">
      <div class="mobile-page-layout__active-row">
        <span data-testid="active-product-key">
          当前子产品：<strong>{{ productStore.productKey }}</strong>
        </span>
        <button
          v-if="!productStore.isDefaultProduct"
          type="button"
          class="mobile-page-layout__reset"
          @click="resetDefault"
        >
          回 {{ defaultProductKey }}
        </button>
      </div>
      <form class="mobile-page-layout__switch-form" @submit.prevent="applySwitch()">
        <input
          v-model="draftKey"
          type="text"
          placeholder="输入 product_key（如 app_a）"
          aria-label="输入子产品 product_key"
        />
        <button type="submit">切换</button>
      </form>
      <div v-if="productStore.recentProductKeys.length > 1" class="mobile-page-layout__recent">
        <button
          v-for="item in productStore.recentProductKeys"
          :key="item"
          type="button"
          class="mobile-page-layout__pill"
          :data-active="item === productStore.productKey"
          @click="applySwitch(item)"
        >
          {{ item }}
        </button>
      </div>
      <p v-if="switchError" class="mobile-page-layout__error">{{ switchError }}</p>
      <p v-else-if="productStore.invalidQueryKey" class="mobile-page-layout__error">
        URL 参数 product_key（{{ productStore.invalidQueryKey }}）格式非法，已沿用
        {{ productStore.productKey }}。
      </p>
    </section>

    <div class="mobile-page-layout__content">
      <p class="mobile-page-layout__eyebrow">{{ eyebrow }}</p>
      <h1>{{ title }}</h1>
      <slot />
    </div>
  </main>
</template>

<style scoped src="../../styles/mobile/layout.css"></style>
