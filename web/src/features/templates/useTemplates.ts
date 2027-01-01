import { useCallback, useEffect, useState } from 'react';
import { fetchTemplates } from './api';
import type { RequestTemplate } from './types';

export function useTemplates() {
  const [templates, setTemplates] = useState<RequestTemplate[]>([]);

  const refreshTemplates = useCallback(async () => {
    try {
      const data = await fetchTemplates();
      setTemplates(data.templates || []);
    } catch {
      // ignore transient refresh errors
    }
  }, []);

  useEffect(() => {
    void refreshTemplates();
  }, [refreshTemplates]);

  return { templates, refreshTemplates };
}
