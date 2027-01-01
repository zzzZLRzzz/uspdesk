import { connLabel, deviceKey } from './format';
import type { Device } from './types';

export function DeviceList({
  devices,
  selectedKey,
  selectionActive,
  onSelect,
}: {
  devices: Device[];
  selectedKey: string | null;
  selectionActive: boolean;
  onSelect: (key: string) => void;
}) {
  const onlineCount = devices.filter((d) => d.mtp_conn_status).length;

  return (
    <>
      <div className="section-head">
        <h2>Devices</h2>
        <span className="count">
          MTP {onlineCount}/{devices.length}
        </span>
      </div>
      {devices.length === 0 ? (
        <div className="empty-box">
          <p>No devices connected yet.</p>
          <p>
            Waiting for the built-in Mock Agent to connect over WebSocket or MQTT, or configure the Agent to reach the
            WebSocket URL or MQTT broker (click Controller EID at the top right).
          </p>
        </div>
      ) : (
        <div className="device-list">
          {devices.map((d) => (
            <button
              key={deviceKey(d)}
              className={`device-card ${selectionActive && deviceKey(d) === selectedKey ? 'selected' : ''} ${
                d.mtp_conn_status ? '' : 'offline'
              }`}
              onClick={() => onSelect(deviceKey(d))}
            >
              <div className="device-title">
                <span className={`dot ${d.mtp_conn_status ? 'on' : d.long_conn_status ? 'half' : 'off'}`} />
                <span className="device-name">{d.endpoint_id}</span>
              </div>
              <div className="device-status">
                <span className="status-item">
                  <span className="status-label">{connLabel(d.conn_type, d.secure)}</span>
                  <span className={`pill ${d.long_conn_status ? 'ok' : 'err'}`}>
                    {d.long_conn_status ? 'Connected' : 'Disconnected'}
                  </span>
                </span>
                <span className="status-item">
                  <span className="status-label">MTPConn</span>
                  <span className={`pill ${d.mtp_conn_status ? 'ok' : 'err'}`}>
                    {d.mtp_conn_status ? 'Connected' : 'Disconnected'}
                  </span>
                </span>
              </div>
              {d.remote_addr && (
                <div className="device-meta">
                  <span>{d.remote_addr}</span>
                </div>
              )}
            </button>
          ))}
        </div>
      )}
    </>
  );
}
