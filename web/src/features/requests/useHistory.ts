import { useCallback, useState } from 'react';
import { usePolling } from '../../shared/hooks/usePolling';
import { fetchHistory } from './api';
import type { HistoryEntry } from './types';

export function useHistory() {
  const [history, setHistory] = useState<HistoryEntry[]>([]);

  const refreshHistory = useCallback(async () => {
    try {
      const data = await fetchHistory(500);
      setHistory(data.history || []);
    } catch {
      // ignore transient refresh errors
    }
  }, []);

  usePolling(refreshHistory, 2000);

  return { history, refreshHistory };
}
