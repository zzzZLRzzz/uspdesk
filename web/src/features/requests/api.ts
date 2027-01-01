import { http } from '../../shared/http';
import type { Op } from '../../shared/ops';
import type { HistoryEntry } from './types';

export function fetchHistory(limit = 500) {
  return http<{ history: HistoryEntry[] }>(`/api/history?limit=${limit}`);
}

export interface SendRequestInput {
  mtp_type: string;
  op: Op;
  args: unknown;
  timeout_ms: number;
}

export function sendRequest(deviceId: string, body: SendRequestInput) {
  return http<HistoryEntry>(`/api/devices/${encodeURIComponent(deviceId)}/requests`, {
    method: 'POST',
    body: JSON.stringify(body),
  });
}
