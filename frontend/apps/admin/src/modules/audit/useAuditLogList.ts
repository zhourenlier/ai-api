import { computed, ref } from 'vue';
import type { AdminClient, LoginLog, OperationLog } from '@project/api-client';
import { useAdminApi } from '../../app/services';

interface LogRow {
  account: string;
  action: string;
  createdAt: string;
  id: number;
  ip: string;
  requestId: string;
  result: 'failure' | 'success';
}

export function useAuditLogList(
  props: { readonly kind: 'login' | 'operation' },
  api: AdminClient = useAdminApi(),
) {
  const rows = ref<LogRow[]>([]);
  const loading = ref(false);
  const error = ref<unknown>(null);
  const detailError = ref<unknown>(null);
  const detail = ref<OperationLog | null>(null);
  const detailVisible = ref(false);
  const keyword = ref('');
  const result = ref<'' | 'failure' | 'success'>('');
  const page = ref(1);
  const pageSize = 20;
  const total = ref(0);
  const title = computed(() => (props.kind === 'operation' ? '操作日志' : '登录日志'));
  const keywordPlaceholder = computed(() =>
    props.kind === 'operation' ? '按操作筛选' : '按账号筛选',
  );

  function toOperationRow(log: OperationLog): LogRow {
    return {
      id: log.id,
      account: log.actor_username,
      action: log.action,
      createdAt: log.created_at,
      ip: log.ip,
      requestId: log.request_id,
      result: log.result,
    };
  }

  function toLoginRow(log: LoginLog): LogRow {
    return {
      id: log.id,
      account: log.username,
      action: log.event,
      createdAt: log.created_at,
      ip: log.ip,
      requestId: log.request_id,
      result: log.result,
    };
  }

  async function load() {
    loading.value = true;
    error.value = null;
    try {
      if (props.kind === 'operation') {
        const response = await api.listOperationLogs({
          page: page.value,
          pageSize,
          action: keyword.value.trim() || undefined,
          result: result.value || undefined,
        });
        rows.value = response.items.map(toOperationRow);
        total.value = response.total;
      } else {
        const response = await api.listLoginLogs({
          page: page.value,
          pageSize,
          username: keyword.value.trim() || undefined,
          result: result.value || undefined,
        });
        rows.value = response.items.map(toLoginRow);
        total.value = response.total;
      }
    } catch (cause) {
      error.value = cause;
    } finally {
      loading.value = false;
    }
  }

  async function search() {
    page.value = 1;
    await load();
  }

  async function showDetail(row: LogRow) {
    if (props.kind !== 'operation') return;
    detailVisible.value = true;
    detail.value = null;
    detailError.value = null;
    try {
      detail.value = await api.getOperationLog(row.id);
    } catch (cause) {
      detailError.value = cause;
    }
  }

  return {
    rows,
    loading,
    error,
    detailError,
    detail,
    detailVisible,
    keyword,
    result,
    page,
    pageSize,
    total,
    title,
    keywordPlaceholder,
    toOperationRow,
    toLoginRow,
    load,
    search,
    showDetail,
  };
}
