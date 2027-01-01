import { useState } from 'react';
import { ControllerBar } from './features/devices/ControllerBar';
import { DeviceList } from './features/devices/DeviceList';
import { useDevices } from './features/devices/useDevices';
import { LogsView } from './features/logs/LogsView';
import { TraceView } from './features/records/TraceView';
import { DeviceDebugView } from './features/requests/DeviceDebugView';
import { HistoryView } from './features/requests/HistoryView';
import { useHistory } from './features/requests/useHistory';
import { SettingsView } from './features/settings/SettingsView';
import { TemplatesView } from './features/templates/TemplatesView';
import { useTemplates } from './features/templates/useTemplates';

type View = 'device' | 'trace' | 'logs' | 'history' | 'templates' | 'settings';

export default function App() {
  const [view, setView] = useState<View>('device');
  const [traceCount, setTraceCount] = useState(0);

  const { status, devices, selectedKey, setSelectedKey, selected, refreshDevices } = useDevices();
  const { history, refreshHistory } = useHistory();
  const { templates, refreshTemplates } = useTemplates();

  const onlineCount = devices.filter((d) => d.mtp_conn_status).length;

  const navItems: { key: View; label: string; meta?: string }[] = [
    { key: 'device', label: 'Device Debug', meta: `${onlineCount}/${devices.length}` },
    { key: 'history', label: 'Requests', meta: history.length ? String(history.length) : undefined },
    { key: 'templates', label: 'Request Templates', meta: templates.length ? String(templates.length) : undefined },
    { key: 'trace', label: 'Records', meta: traceCount ? String(traceCount) : undefined },
    { key: 'logs', label: 'Logs' },
    { key: 'settings', label: 'Settings' },
  ];

  return (
    <div className="app">
      <header className="topbar">
        <div className="brand">
          <div className="logo">U</div>
          <div>
            <h1>uspdesk</h1>
            <p>TR-369 USP Controller · Local Debug Console</p>
          </div>
        </div>
        <div className="topbar-right">
          <ControllerBar status={status} />
        </div>
      </header>

      <div className="layout">
        <aside className="sidebar">
          <nav className="side-nav">
            {navItems.map((item) => (
              <button
                key={item.key}
                className={`side-nav-item ${view === item.key ? 'active' : ''}`}
                onClick={() => setView(item.key)}
              >
                <span>{item.label}</span>
                {item.meta && <span className="nav-meta">{item.meta}</span>}
              </button>
            ))}
          </nav>

          <DeviceList
            devices={devices}
            selectedKey={selectedKey}
            selectionActive={view === 'device'}
            onSelect={(key) => {
              setSelectedKey(key);
              setView('device');
            }}
          />

          <div className="sidebar-footer">uspdesk {status?.version ?? ''}</div>
        </aside>

        <main className="main">
          <DeviceDebugView
            active={view === 'device'}
            selected={selected}
            templates={templates}
            onRefreshTemplates={refreshTemplates}
            onRefreshHistory={refreshHistory}
            onRefreshDevices={refreshDevices}
          />
          <TraceView active={view === 'trace'} onCountChange={setTraceCount} />
          <LogsView active={view === 'logs'} />
          <HistoryView active={view === 'history'} history={history} onRefresh={() => void refreshHistory()} />
          <TemplatesView active={view === 'templates'} templates={templates} onRefresh={refreshTemplates} />
          <SettingsView active={view === 'settings'} status={status} />
        </main>
      </div>
    </div>
  );
}
