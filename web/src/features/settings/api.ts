import { http } from '../../shared/http';
import type { AppConfig, MQTTSConfig, MQTTConfig, WSSConfig, WSConfig } from './types';

export function fetchIdentity() {
  return http<{ endpoint_id: string }>('/api/identity');
}

export function saveIdentity(endpoint_id: string) {
  return http<{ ok: boolean; endpoint_id: string; restart_required: boolean }>('/api/identity', {
    method: 'PUT',
    body: JSON.stringify({ endpoint_id }),
  });
}

export function fetchConfig() {
  return http<AppConfig>('/api/config');
}

export function saveWSConfig(body: WSConfig) {
  return http<{ ok: boolean; restart_required: boolean; ws: WSConfig }>('/api/config/transports/ws', {
    method: 'PUT',
    body: JSON.stringify(body),
  });
}

export function saveWSSConfig(body: WSSConfig) {
  return http<{ ok: boolean; restart_required: boolean; wss: WSSConfig }>('/api/config/transports/wss', {
    method: 'PUT',
    body: JSON.stringify(body),
  });
}

export function saveMQTTConfig(body: MQTTConfig) {
  return http<{ ok: boolean; restart_required: boolean; mqtt: MQTTConfig }>('/api/config/transports/mqtt', {
    method: 'PUT',
    body: JSON.stringify(body),
  });
}

export function saveMQTTSConfig(body: MQTTSConfig) {
  return http<{ ok: boolean; restart_required: boolean; mqtts: MQTTSConfig }>('/api/config/transports/mqtts', {
    method: 'PUT',
    body: JSON.stringify(body),
  });
}
