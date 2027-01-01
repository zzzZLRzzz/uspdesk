import { http } from '../../shared/http';

export function fetchLogs(limit = 300) {
  return http<{ path: string; lines: string[] }>(`/api/logs?limit=${limit}`);
}
