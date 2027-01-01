export interface Device {
  endpoint_id: string;
  conn_type: string;
  secure?: boolean;
  long_conn_status: boolean;
  mtp_conn_status: boolean;
  remote_addr: string;
  connected_at?: string;
  session_mode: string;
  version?: string;
}

export interface TransportEndpoint {
  scope: 'loopback' | 'lan' | 'address' | string;
  url: string;
}

export interface TransportStatus {
  type: string;
  secure?: boolean;
  enabled: boolean;
  listening: boolean;
  listen?: string;
  path?: string;
  topic?: string;
  endpoints?: TransportEndpoint[];
}

export interface StatusInfo {
  version: string;
  controller_id: string;
  ui_addr: string;
  mock_agent_enabled: boolean;
  plaintext: boolean;
  data_dir: string;
  config_path: string;
  transports: TransportStatus[];
}
