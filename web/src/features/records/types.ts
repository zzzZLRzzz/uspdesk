export interface TraceEntry {
  id: number;
  time: string;
  direction: string;
  conn_id?: string;
  device_id?: string;
  from_id?: string;
  to_id?: string;
  record_type: string;
  message_type?: string;
  size: number;
  content_json?: string;
}
