export type ToastKind = 'ok' | 'error' | 'info';
/** Show a short message at the bottom of the screen (rendered by components/common/Toaster). */
export const toast = (text: string, kind: ToastKind = 'info') =>
  window.dispatchEvent(new CustomEvent('ipolagao:toast', { detail: { text, kind } }));
