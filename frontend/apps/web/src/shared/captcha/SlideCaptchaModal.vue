<script setup lang="ts">
import { reactive, ref, watch } from 'vue';
import { ApiError, type WebSdk } from '@project/api-client';
import { Slide } from 'go-captcha-vue';
import 'go-captcha-vue/dist/style.css';
import { webSdk } from '../../app/api';

const props = withDefaults(
  defineProps<{
    open: boolean;
    sdk?: WebSdk;
  }>(),
  {
    sdk: () => webSdk,
  },
);

const emit = defineEmits<{
  close: [];
  verified: [ticket: string];
}>();

const loading = ref(false);
const errorText = ref('');
const captchaId = ref('');

const slideConfig = reactive({
  width: 300,
  height: 220,
  title: '拖动滑块完成拼图验证',
  scope: true,
});

const slideData = reactive({
  thumbX: 0,
  thumbY: 0,
  thumbWidth: 50,
  thumbHeight: 50,
  image: '',
  thumb: '',
});

/** 拉取新的滑动拼图底图与滑块图，刷新挑战 ID 与初始坐标。 */
async function loadChallenge(): Promise<void> {
  loading.value = true;
  errorText.value = '';
  try {
    const res = await props.sdk.captcha.createSlide();
    captchaId.value = res.captchaId;
    slideConfig.width = res.masterWidth;
    slideConfig.height = res.masterHeight;
    slideData.thumbX = res.tileX;
    slideData.thumbY = res.tileY;
    slideData.thumbWidth = res.tileWidth;
    slideData.thumbHeight = res.tileHeight;
    slideData.image = res.imageBase64;
    slideData.thumb = res.thumbBase64;
  } catch (cause) {
    errorText.value =
      cause instanceof ApiError ? `${cause.code}: ${cause.message}` : '拼图加载失败，请点击刷新。';
  } finally {
    loading.value = false;
  }
}

/** 提交拖动落点坐标核验；通过后派发一次性 captchaTicket，失败时重置并刷新拼图。 */
async function handleConfirm(point: { x: number; y: number }, reset: () => void): Promise<void> {
  if (!captchaId.value) return;
  errorText.value = '';
  try {
    const verified = await props.sdk.captcha.verifySlide({
      captchaId: captchaId.value,
      x: Math.round(point.x),
      y: Math.round(point.y),
    });
    emit('verified', verified.captchaTicket);
  } catch (cause) {
    errorText.value =
      cause instanceof ApiError ? `${cause.message}，请重试` : '拼图未对齐，请重新拖动';
    reset();
    await loadChallenge();
  }
}

const slideEvents = {
  refresh: () => {
    void loadChallenge();
  },
  close: () => {
    emit('close');
  },
  confirm: (point: { x: number; y: number }, reset: () => void) => {
    void handleConfirm(point, reset);
  },
};

watch(
  () => props.open,
  (visible) => {
    if (visible) {
      void loadChallenge();
    }
  },
);
</script>

<template>
  <div
    v-if="open"
    class="slide-captcha-mask"
    role="dialog"
    aria-modal="true"
    aria-label="滑动拼图验证"
  >
    <div class="slide-captcha-dialog">
      <p v-if="loading && !slideData.image" class="slide-captcha-tip">正在加载滑动拼图...</p>
      <Slide v-else :config="slideConfig" :data="slideData" :events="slideEvents" />
      <p v-if="errorText" class="slide-captcha-err">{{ errorText }}</p>
    </div>
  </div>
</template>

<style scoped>
.slide-captcha-mask {
  position: fixed;
  inset: 0;
  z-index: 1200;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgba(15, 23, 42, 0.52);
  padding: 16px;
}

.slide-captcha-dialog {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  background: #ffffff;
  border-radius: 12px;
  padding: 14px;
  box-shadow: 0 20px 48px rgba(15, 23, 42, 0.24);
}

.slide-captcha-tip {
  margin: 24px 36px;
  font-size: 14px;
  color: #475569;
}

.slide-captcha-err {
  margin: 0;
  font-size: 13px;
  color: #dc2626;
}
</style>
