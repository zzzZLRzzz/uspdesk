export function fullTime(iso?: string): string {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const base = d.toLocaleString('en-GB', { hour12: false });
  return `${base}.${String(d.getMilliseconds()).padStart(3, '0')}`;
}
