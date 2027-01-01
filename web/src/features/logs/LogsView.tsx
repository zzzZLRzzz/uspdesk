import { useLogs } from './useLogs';

function logLineClass(line: string): string {
  const m = /\s(DEBUG|INFO|WARN|ERROR)\s/.exec(line);
  return m ? `level-${m[1].toLowerCase()}` : '';
}

export function LogsView({ active }: { active: boolean }) {
  const { logs, refreshLogs } = useLogs(active);

  return (
    <section className="card page-card" style={{ display: active ? undefined : 'none' }}>
      <div className="card-head">
        <div>
          <h3>
            Logs <span className="title-count">(last 300 lines)</span>
          </h3>
        </div>
        <button className="btn ghost small" onClick={() => void refreshLogs()}>
          Refresh
        </button>
      </div>
      {logs.length === 0 ? (
        <div className="empty-inline">No logs yet.</div>
      ) : (
        <div className="log-view">
          {logs.map((line, i) => (
            <div key={i} className={`log-line ${logLineClass(line)}`}>
              {line || ' '}
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
