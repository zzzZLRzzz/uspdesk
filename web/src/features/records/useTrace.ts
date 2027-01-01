import { useCallback, useState } from 'react';
import { usePolling } from '../../shared/hooks/usePolling';
import { fetchTrace } from './api';
import type { TraceEntry } from './types';

export function useTrace(active: boolean, onCountChange: (count: number) => void) {
  const [trace, setTrace] = useState<TraceEntry[]>([]);

  const refreshTrace = useCallback(async () => {
    try {
      const list = (await fetchTrace(2000)).trace || [];
      setTrace(list);
      onCountChange(list.length);
    } catch {
      // ignore transient refresh errors
    }
  }, [onCountChange]);

  usePolling(refreshTrace, 1500, active);

  return { trace, refreshTrace };
}
