// @types/bun を devDependencies に足せない環境でも tests を型チェックできるよう、
// ここで使っている bun:test の API だけを最小限に宣言する。
declare module 'bun:test' {
  export function describe(label: string, fn: () => void): void;
  export function test(label: string, fn: () => void | Promise<void>): void;

  export interface Matchers<T> {
    toBe(expected: T): void;
    toEqual(expected: unknown): void;
    toContain(expected: unknown): void;
    toBeGreaterThan(expected: number): void;
  }

  export function expect<T>(actual: T): Matchers<T>;
}
