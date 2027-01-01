import { Fragment, useState } from 'react';
import { CopyablePre } from '../../shared/components/CopyablePre';
import { fullTime } from '../../shared/format';
import { useTrace } from './useTrace';

export function TraceView({
  active,
  onCountChange,
}: {
  active: boolean;
  onCountChange: (count: number) => void;
}) {
  const { trace, refreshTrace } = useTrace(active, onCountChange);
  const [recordDir, setRecordDir] = useState<'all' | 'in' | 'out'>('all');
  const [recordTypeFilter, setRecordTypeFilter] = useState('all');
  const [messageTypeFilter, setMessageTypeFilter] = useState('all');
  const [expandedTraceId, setExpandedTraceId] = useState<number | null>(null);

  const recordTypeOptions = Array.from(new Set(trace.map((t) => t.record_type).filter(Boolean))).sort();
  if (recordTypeFilter !== 'all' && !recordTypeOptions.includes(recordTypeFilter)) {
    recordTypeOptions.push(recordTypeFilter);
    recordTypeOptions.sort();
  }
  const messageTypeOptions = Array.from(
    new Set(trace.map((t) => t.message_type).filter((v): v is string => Boolean(v))),
  ).sort();
  if (messageTypeFilter !== 'all' && !messageTypeOptions.includes(messageTypeFilter)) {
    messageTypeOptions.push(messageTypeFilter);
    messageTypeOptions.sort();
  }
  const filteredTrace = trace.filter(
    (t) =>
      (recordDir === 'all' || t.direction === recordDir) &&
      (recordTypeFilter === 'all' || t.record_type === recordTypeFilter) &&
      (messageTypeFilter === 'all' || t.message_type === messageTypeFilter),
  );

  return (
    <section className="card page-card" style={{ display: active ? undefined : 'none' }}>
      <div className="card-head">
        <div>
          <h3>
            Records <span className="title-count">(last 2000)</span>
          </h3>
        </div>
        <div className="head-actions">
          <div className="segmented">
            {(
              [
                ['all', 'All'],
                ['in', 'In'],
                ['out', 'Out'],
              ] as const
            ).map(([dir, label]) => (
              <button
                key={dir}
                className={recordDir === dir ? 'active' : ''}
                onClick={() => setRecordDir(dir)}
              >
                {label}
              </button>
            ))}
          </div>
          <select
            className="trace-select"
            aria-label="Filter by record type"
            value={recordTypeFilter}
            onChange={(e) => setRecordTypeFilter(e.target.value)}
          >
            <option value="all">All Record Types</option>
            {recordTypeOptions.map((type) => (
              <option key={type} value={type}>
                {type}
              </option>
            ))}
          </select>
          <select
            className="trace-select"
            aria-label="Filter by message type"
            value={messageTypeFilter}
            onChange={(e) => setMessageTypeFilter(e.target.value)}
          >
            <option value="all">All Message Types</option>
            {messageTypeOptions.map((type) => (
              <option key={type} value={type}>
                {type}
              </option>
            ))}
          </select>
          <button className="btn ghost small" onClick={() => void refreshTrace()}>
            Refresh
          </button>
        </div>
      </div>
      {filteredTrace.length === 0 ? (
        <div className="empty-inline">{trace.length === 0 ? 'No records yet.' : 'No records match the current filters.'}</div>
      ) : (
        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Time</th>
                <th>Dir</th>
                <th>Device</th>
                <th>Record Type</th>
                <th>Message Type</th>
                <th className="num">Size</th>
              </tr>
            </thead>
            <tbody>
              {filteredTrace.map((t) => {
                const open = expandedTraceId === t.id;
                return (
                  <Fragment key={t.id}>
                    <tr
                      className={`trace-row ${open ? 'open' : ''}`}
                      onClick={() => setExpandedTraceId(open ? null : t.id)}
                    >
                      <td className="mono-cell">
                        <span className="hist-caret">{open ? '▾' : '▸'}</span>
                        {fullTime(t.time)}
                      </td>
                      <td>
                        <span className={`dir-pill ${t.direction}`}>
                          {t.direction === 'in' ? 'In' : t.direction === 'out' ? 'Out' : t.direction}
                        </span>
                      </td>
                      <td className="mono-cell ellipsis" title={t.device_id || ''}>
                        {t.device_id || '-'}
                      </td>
                      <td className="mono-cell">{t.record_type}</td>
                      <td className="mono-cell">{t.message_type || '-'}</td>
                      <td className="mono-cell num">{t.size} B</td>
                    </tr>
                    {open && (
                      <tr className="trace-detail-row">
                        <td colSpan={6}>
                          <CopyablePre
                            text={t.content_json || ''}
                            placeholder="(no content)"
                            className="small"
                          />
                        </td>
                      </tr>
                    )}
                  </Fragment>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
