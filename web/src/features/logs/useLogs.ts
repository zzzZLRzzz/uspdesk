import { useCallback, useState } from 'react';
import { usePolling } from '../../shared/hooks/usePolling';
import { fetchLogs } from './api';

export function useLogs(active: boolean) {
  const [logs, setLogs] = useState<string[]>([]);

  const refreshLogs = useCallback(async () => {
    try {
      const data = await fetchLogs(300);
      setLogs(data.lines || []);
    } catch {
      // ignore transient refresh errors
    }
  }, []);

  usePolling(refreshLogs, 2000, active);

  return { logs, refreshLogs };
}
