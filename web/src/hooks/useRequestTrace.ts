import { useCallback, useState } from 'react';
import type { HttpTraceEntry } from '../api/types';

const MAX_TRACE_ENTRIES = 25;

export function useRequestTrace() {
  const [entries, setEntries] = useState<HttpTraceEntry[]>([]);

  const pushTrace = useCallback((entry: HttpTraceEntry) => {
    setEntries((prev) => [entry, ...prev].slice(0, MAX_TRACE_ENTRIES));
  }, []);

  const clearTrace = useCallback(() => {
    setEntries([]);
  }, []);

  return { entries, pushTrace, clearTrace };
}
