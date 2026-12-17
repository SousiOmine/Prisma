/// <reference types="svelte" />
/// <reference types="vite/client" />

interface Window {
  /** Android の戻る操作で MainActivity から呼ばれる。 */
  __prismaAndroidBack?: () => "handled" | "unhandled";
}
