import { useState } from 'react';
import { CopyablePre } from '../../shared/components/CopyablePre';
import { fullTime } from '../../shared/format';
import { statusLabel, statusPillClass } from './format';
import type { HistoryEntry } from './types';

export function HistoryView({
  active,
  history,
  onRefresh,
}: {
  active: boolean;
  history: HistoryEntry[];
  onRefresh: () => void;
}) {
  const [expandedHistoryId, setExpandedHistoryId] = useState<string | null>(null);

  return (
    <section className="card page-card" style={{ display: active ? undefined : 'none' }}>
      <div className="card-head">
        <div>
          <h3>
            Request History <span className="title-count">(last 500)</span>
          </h3>
        </div>
        <button className="btn ghost small" onClick={onRefresh}>
          Refresh
        </button>
      </div>
      {history.length === 0 ? (
        <div className="empty-inline">No requests yet.</div>
      ) : (
        <div className="history-accordion">
          {history.map((h) => {
            const open = expandedHistoryId === h.id;
            return (
              <div key={h.id} className={`hist-item ${open ? 'open' : ''}`}>
                <button
                  className="hist-head"
                  onClick={() => setExpandedHistoryId(open ? null : h.id)}
                >
                  <span className="hist-caret">{open ? '▾' : '▸'}</span>
                  <span className="h-time">{fullTime(h.created_at)}</span>
                  <span className={`pill ${statusPillClass(h)}`}>{statusLabel(h)}</span>
                  <code className="h-op">{h.op}</code>
                  <span className="hist-device">{h.device_id}</span>
                  <span className="h-dur">{h.duration_ms} ms</span>
                </button>
                {open && (
                  <div className="hist-body">
                    <div className="result-meta">
                      <span>
                        msg_id <code>{h.msg_id}</code>
                      </span>
                      <span>
                        Device <code>{h.device_id}</code>
                      </span>
                      <span>Duration {h.duration_ms} ms</span>
                    </div>
                    {!h.ok && h.error_msg && (
                      <div className="error-banner">
                        <strong>{statusLabel(h)}</strong>
                        <span>{h.error_msg}</span>
                      </div>
                    )}
                    <div className="hist-json-grid">
                      <div>
                        <h4>Request</h4>
                        <CopyablePre text={h.request_json || ''} className="small" />
                      </div>
                      <div>
                        <h4>Result</h4>
                        <CopyablePre
                          text={h.response_json && h.response_json.trim() !== '' ? h.response_json : ''}
                          placeholder={h.error_msg || '(no response)'}
                          className="small"
                        />
                      </div>
                    </div>
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}
