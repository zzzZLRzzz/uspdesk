import type { Device } from './types';

export function deviceKey(d: Device): string {
  return `${d.conn_type}:${d.secure ? 'tls' : 'plain'}:${d.endpoint_id}`;
}

export function connLabel(connType: string, secure?: boolean): string {
  const base = connType === 'ws' ? 'websocket' : connType;
  return secure ? `${base}(secure)` : base;
}
