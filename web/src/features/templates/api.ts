import { http } from '../../shared/http';
import type { Op } from '../../shared/ops';
import type { RequestTemplate } from './types';

export interface TemplateInput {
  name: string;
  op: Op;
  args: string;
}

export function fetchTemplates() {
  return http<{ templates: RequestTemplate[] }>('/api/request-templates');
}

export function createTemplate(payload: TemplateInput) {
  return http<{ template: RequestTemplate }>('/api/request-templates', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function updateTemplate(id: string, payload: TemplateInput) {
  return http<{ template: RequestTemplate }>(`/api/request-templates/${encodeURIComponent(id)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function deleteTemplate(id: string) {
  return http<{ ok: boolean }>(`/api/request-templates/${encodeURIComponent(id)}`, { method: 'DELETE' });
}
