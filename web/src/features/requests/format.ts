import type { HistoryEntry } from './types';

export function statusLabel(entry: HistoryEntry): string {
  if (entry.ok) return 'ok';
  if (entry.status === 'timeout') return 'timeout';
  if (entry.status === 'canceled') return 'canceled';
  if (entry.status === 'send_failed') return 'send failed';
  if (entry.status === 'disconnected') return 'disconnected';
  if (entry.status === 'error' && entry.error_code) {
    return `error ${entry.error_code}`;
  }
  return entry.status || 'failed';
}

export function statusPillClass(entry: HistoryEntry): string {
  if (entry.ok) return 'ok';
  if (entry.status === 'timeout' || entry.status === 'canceled') return 'warn';
  return 'err';
}
