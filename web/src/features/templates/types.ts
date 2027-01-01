import type { Op } from '../../shared/ops';

export interface RequestTemplate {
  id: string;
  name: string;
  op: Op;
  args: string;
  created_at?: string;
  updated_at?: string;
}
