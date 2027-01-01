export interface WSConfig {
  enabled: boolean;
  listen: string;
  path: string;
  ping_interval_seconds: number;
  pong_timeout_seconds: number;
  single_session_policy: string;
}

export interface MQTTConfig {
  enabled: boolean;
  listen: string;
  keepalive_seconds: number;
}

export interface TLSConfig {
  cert_file: string;
  key_file: string;
  client_ca_file: string;
  require_client_cert: boolean;
  min_version: string;
}

export interface WSSConfig extends WSConfig {
  tls: TLSConfig;
}

export interface MQTTSConfig extends MQTTConfig {
  tls: TLSConfig;
}

export interface AppConfig {
  server: {
    ui: { listen: string };
    transports: {
      ws: WSConfig;
      wss: WSSConfig;
      mqtt: MQTTConfig;
      mqtts: MQTTSConfig;
    };
  };
  log: { level: string };
  mock_agent: { enabled: boolean; endpoint_id: string };
  protocol: { integrity: boolean };
}
