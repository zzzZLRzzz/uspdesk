export interface HistoryEntry {
  id: string;
  device_id: string;
  op: string;
  msg_id: string;
  ok: boolean;
  status: string;
  error_code?: number;
  error_msg?: string;
  request_json?: string;
  response_json?: string;
  duration_ms: number;
  created_at: string;
}
