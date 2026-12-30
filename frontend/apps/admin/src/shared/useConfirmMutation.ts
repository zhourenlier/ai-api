/**
 * 模块说明：管理后台二次确认（confirm / prompt）写操作统一执行器，静默忽略取消动作并收敛异常与提示。
 */
import type { Ref } from 'vue';
import { ElMessage, ElMessageBox } from 'element-plus';

export interface ConfirmMutationOptions {
  /** 弹窗正文提示语。 */
  message: string;
  /** 弹窗标题。 */
  title: string;
  /** Element Plus 图标类型，默认 warning。 */
  type?: 'warning' | 'info' | 'success' | 'error';
  /** 确认按钮文案。 */
  confirmButtonText?: string;
  /** 实际执行的异步写操作。 */
  action: () => Promise<void>;
  /** 成功后的 Toast 提示语（留空则不弹）。 */
  successMessage?: string;
  /** 成功后触发的刷新回调。 */
  onSuccess?: () => Promise<void> | void;
  /** 捕获 API 异常后写入的页面级错误 Ref。 */
  errorRef?: Ref<unknown>;
}

export interface PromptMutationOptions extends Omit<ConfirmMutationOptions, 'action'> {
  /** 输入框占位提示文本。 */
  inputPlaceholder?: string;
  /** 实际执行的异步写操作，接收用户输入内容。 */
  action: (inputValue: string) => Promise<void>;
}

/** 判断异常是否为用户主动取消或关闭 Element Plus 确认框。 */
export function isMessageBoxCancel(err: unknown): boolean {
  return err === 'cancel' || err === 'close';
}

/** 弹出二次确认框并执行异步写操作，自动静默忽略取消事件并统一记录接口异常。 */
export async function runWithConfirm(options: ConfirmMutationOptions): Promise<boolean> {
  try {
    await ElMessageBox.confirm(options.message, options.title, {
      type: options.type ?? 'warning',
      confirmButtonText: options.confirmButtonText,
    });
    if (options.errorRef) options.errorRef.value = null;
    await options.action();
    if (options.successMessage) ElMessage.success(options.successMessage);
    if (options.onSuccess) await options.onSuccess();
    return true;
  } catch (err) {
    if (isMessageBoxCancel(err)) return false;
    if (options.errorRef) {
      options.errorRef.value = err;
    } else {
      ElMessage.error(err instanceof Error ? err.message : '操作失败，请稍后重试');
    }
    return false;
  }
}

/** 弹出带输入框的确认框并执行异步写操作，自动静默忽略取消事件并统一记录接口异常。 */
export async function runWithPrompt(options: PromptMutationOptions): Promise<boolean> {
  try {
    const result = await ElMessageBox.prompt(options.message, options.title, {
      inputPlaceholder: options.inputPlaceholder,
      confirmButtonText: options.confirmButtonText,
    });
    if (options.errorRef) options.errorRef.value = null;
    await options.action(result.value ?? '');
    if (options.successMessage) ElMessage.success(options.successMessage);
    if (options.onSuccess) await options.onSuccess();
    return true;
  } catch (err) {
    if (isMessageBoxCancel(err)) return false;
    if (options.errorRef) {
      options.errorRef.value = err;
    } else {
      ElMessage.error(err instanceof Error ? err.message : '操作失败，请稍后重试');
    }
    return false;
  }
}
