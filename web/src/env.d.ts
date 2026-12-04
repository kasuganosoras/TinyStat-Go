/// <reference types="vite/client" />

declare module 'sortablejs' {
  const Sortable: {
    create(el: HTMLElement, options?: Record<string, unknown>): { destroy(): void }
  }
  export default Sortable
}
