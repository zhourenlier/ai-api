/**
 * 模块说明：Web 联调沙盒 PC 与 Mobile 共享的服务健康检查视图状态 Composable。
 */
import { computed, onMounted } from 'vue';
import { useHealthStore } from './health';

/** 封装健康检查首屏加载、状态标题/描述计算属性与手动重试动作。 */
export function useHealthStatusView(variant: 'pc' | 'mobile' = 'pc') {
  const health = useHealthStore();

  onMounted(() => {
    void health.ensureLoaded();
  });

  const stateTitle = computed(() => {
    if (variant === 'mobile') {
      if (health.isLoading) return '正在检查服务';
      if (health.isReady) return '服务可用';
      if (health.status === 'error') return '连接暂不可用';
      return '等待检查';
    }
    if (health.isLoading) return '正在连接用户服务';
    if (health.isReady) return '用户服务连接正常';
    if (health.status === 'error') return '暂时无法连接用户服务';
    return '等待健康检查';
  });

  const stateDescription = computed(() => {
    if (health.isReady) {
      const service = health.service ?? '用户 API';
      return variant === 'mobile' ? `已连接 ${service}。` : `已连接到 ${service}。`;
    }
    if (health.status === 'error') return health.error?.message ?? '请稍后重试。';
    return '正在确认用户 API 是否可用。';
  });

  /** 手动触发健康检查刷新。 */
  function retry(): void {
    void health.refresh({ force: true });
  }

  return {
    health,
    stateTitle,
    stateDescription,
    retry,
  };
}
