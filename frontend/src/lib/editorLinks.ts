// エディタ内のリンクをクリックしたら、端末の標準ブラウザで開く。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import { errorMessage } from './format';

/**
 * クリックが http/https のリンクならブラウザで開いて true を返す。
 * 文字を選択している最中や Alt+クリックでは開かない。
 */
export async function openClickedLink(
  event: MouseEvent,
  onError: (msg: string) => void,
): Promise<boolean> {
  const target = event.target instanceof Element ? event.target.closest('a[href]') : null;
  if (!(target instanceof HTMLAnchorElement)) return false;
  if (event.button !== 0 || event.altKey) return false;
  const selection = window.getSelection();
  if (selection && !selection.isCollapsed) return false;
  const href = (target.getAttribute('href') ?? '').trim();
  if (!/^https?:\/\//i.test(href)) return false;
  event.preventDefault();
  event.stopPropagation();
  try {
    await AppService.OpenExternalURL(href);
  } catch (err) {
    onError(errorMessage(err));
  }
  return true;
}
