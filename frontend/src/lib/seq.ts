// 非同期処理の結果を「最後に始めた要求」のときだけ反映するための番号札。
// begin() で番号を取り、invalidate() で今まで取った番号をすべて無効にする。

export interface Seq {
  /** 新しい番号を取る。 */
  begin(): number;
  /** 今まで取った番号をすべて無効にする。 */
  invalidate(): void;
  /** 現在の番号。処理を始めたときの番号を控えるのに使う。 */
  peek(): number;
  /** 取った番号がまだ最新か。 */
  isCurrent(token: number): boolean;
}

export function latest(): Seq {
  let seq = 0;
  return {
    begin: () => ++seq,
    invalidate: () => {
      seq++;
    },
    peek: () => seq,
    isCurrent: (token) => token === seq,
  };
}
