// ブラウザ拡張のペアリング要求の受け取りと応答。

import { AppService } from '../../bindings/github.com/SousiOmine/Prisma';
import { errorMessage } from './format';
import type { createToast } from './toast.svelte';
import type { WorkspaceState } from './workspaceState.svelte';

export interface PairingDeps {
  toast: ReturnType<typeof createToast>;
}

export function createPairing(s: WorkspaceState, deps: PairingDeps) {
  function addPairRequest(data: unknown) {
    const d = data as { id?: unknown; client?: unknown } | null;
    if (!d || typeof d.id !== 'string' || !d.id) return;
    if (s.pairRequests.some((p) => p.id === d.id)) return;
    const client = typeof d.client === 'string' && d.client ? d.client : 'ブラウザ拡張';
    s.pairRequests = [...s.pairRequests, { id: d.id, client }];
  }

  async function loadPendingPairs() {
    try {
      const pending = (await AppService.PendingPairRequests()) ?? [];
      for (const p of pending) addPairRequest(p);
    } catch {
      // ブラウザ連携が無い環境では何もしない。
    }
  }

  async function answerPair(allow: boolean) {
    const req = s.pairRequests[0];
    if (!req || s.pairBusy) return;
    s.pairBusy = true;
    try {
      await AppService.AnswerPairRequest(req.id, allow);
    } catch (err) {
      deps.toast.show(errorMessage(err));
    } finally {
      s.pairRequests = s.pairRequests.slice(1);
      s.pairBusy = false;
    }
  }

  return {
    addPairRequest,
    loadPendingPairs,
    answerPair,
  };
}
