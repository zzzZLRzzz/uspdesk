import { useCallback, useEffect, useRef, useState } from 'react';
import { usePolling } from '../../shared/hooks/usePolling';
import { fetchDevices, fetchStatus } from './api';
import { deviceKey } from './format';
import type { Device, StatusInfo } from './types';

export function useDevices() {
  const [status, setStatus] = useState<StatusInfo | null>(null);
  const [devices, setDevices] = useState<Device[]>([]);
  const [selectedKey, setSelectedKey] = useState<string | null>(null);
  const selectedKeyRef = useRef<string | null>(null);

  selectedKeyRef.current = selectedKey;

  const refreshStatus = useCallback(async () => {
    try {
      setStatus(await fetchStatus());
    } catch {
      // ignore transient refresh errors
    }
  }, []);

  const refreshDevices = useCallback(async () => {
    try {
      const data = await fetchDevices();
      const list = data.devices || [];
      setDevices(list);
      const current = selectedKeyRef.current;
      if (!current || !list.some((d) => deviceKey(d) === current)) {
        const firstOnline =
          list.find((d) => d.mtp_conn_status) ??
          list.find((d) => d.long_conn_status) ??
          list[0];
        setSelectedKey(firstOnline ? deviceKey(firstOnline) : null);
      }
    } catch {
      // ignore transient refresh errors
    }
  }, []);

  useEffect(() => {
    void refreshStatus();
  }, [refreshStatus]);

  usePolling(refreshDevices, 2000);

  const selected = devices.find((d) => deviceKey(d) === selectedKey) ?? null;

  return { status, devices, selectedKey, setSelectedKey, selected, refreshStatus, refreshDevices };
}
