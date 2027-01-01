import { useEffect, useRef } from 'react';

// usePolling calls run immediately and then on an interval while active.
// The latest run callback is kept in a ref so callers do not need to memoize it.
export function usePolling(run: () => void | Promise<void>, intervalMs: number, active = true) {
  const latest = useRef(run);
  useEffect(() => {
    latest.current = run;
  });

  useEffect(() => {
    if (!active) return;
    void latest.current();
    const timer = window.setInterval(() => void latest.current(), intervalMs);
    return () => window.clearInterval(timer);
  }, [active, intervalMs]);
}
