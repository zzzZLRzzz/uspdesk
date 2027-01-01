import { http } from '../../shared/http';
import type { Device, StatusInfo } from './types';

export function fetchStatus() {
  return http<StatusInfo>('/api/status');
}

export function fetchDevices() {
  return http<{ devices: Device[] }>('/api/devices');
}
