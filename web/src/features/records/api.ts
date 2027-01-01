import { http } from '../../shared/http';
import type { TraceEntry } from './types';

export function fetchTrace(limit = 2000) {
  return http<{ trace: TraceEntry[] }>(`/api/trace?limit=${limit}`);
}
