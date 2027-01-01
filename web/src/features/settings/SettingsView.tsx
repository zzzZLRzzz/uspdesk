import { useEffect, useState } from 'react';
import type { Msg } from '../../shared/types';
import type { StatusInfo } from '../devices/types';
import {
  fetchConfig,
  fetchIdentity,
  saveIdentity as saveIdentityRequest,
  saveMQTTConfig,
  saveMQTTSConfig,
  saveWSConfig,
  saveWSSConfig,
} from './api';
import { TLSFields } from './TLSFields';
import type {
  MQTTConfig,
  MQTTSConfig,
  TLSConfig,
  WSConfig,
  WSSConfig,
} from './types';

export function SettingsView({ active, status }: { active: boolean; status: StatusInfo | null }) {
  const [identityInput, setIdentityInput] = useState('');
  const [identityMsg, setIdentityMsg] = useState<Msg | null>(null);
  const [savingIdentity, setSavingIdentity] = useState(false);
  const [wsForm, setWsForm] = useState<WSConfig | null>(null);
  const [wsMsg, setWsMsg] = useState<Msg | null>(null);
  const [savingWS, setSavingWS] = useState(false);
  const [mqttForm, setMqttForm] = useState<MQTTConfig | null>(null);
  const [mqttMsg, setMqttMsg] = useState<Msg | null>(null);
  const [savingMQTT, setSavingMQTT] = useState(false);
  const [wssForm, setWssForm] = useState<WSSConfig | null>(null);
  const [wssMsg, setWssMsg] = useState<Msg | null>(null);
  const [savingWSS, setSavingWSS] = useState(false);
  const [mqttsForm, setMqttsForm] = useState<MQTTSConfig | null>(null);
  const [mqttsMsg, setMqttsMsg] = useState<Msg | null>(null);
  const [savingMQTTS, setSavingMQTTS] = useState(false);

  useEffect(() => {
    if (!active) return;
    setIdentityMsg(null);
    setWsMsg(null);
    setWssMsg(null);
    setMqttMsg(null);
    setMqttsMsg(null);
    void fetchIdentity()
      .then((r) => setIdentityInput(r.endpoint_id))
      .catch((e) => setIdentityMsg({ kind: 'error', text: (e as Error).message }));
    void fetchConfig()
      .then((c) => {
        setWsForm(c.server.transports.ws);
        setWssForm(c.server.transports.wss);
        setMqttForm(c.server.transports.mqtt);
        setMqttsForm(c.server.transports.mqtts);
      })
      .catch((e) => setWsMsg({ kind: 'error', text: (e as Error).message }));
  }, [active]);

  const findTransport = (type: string, secure: boolean) =>
    (status?.transports || []).find((t) => t.type === type && Boolean(t.secure) === secure) ?? null;
  const mqttTransport = findTransport('mqtt', false);
  const mqttsTransport = findTransport('mqtt', true);

  const saveIdentity = async () => {
    setSavingIdentity(true);
    setIdentityMsg(null);
    try {
      const r = await saveIdentityRequest(identityInput);
      setIdentityInput(r.endpoint_id);
      setIdentityMsg({ kind: 'ok', text: 'Saved to config.yaml. Restart uspdesk to apply.' });
    } catch (e) {
      setIdentityMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setSavingIdentity(false);
    }
  };

  const updateWS = (patch: Partial<WSConfig>) => {
    setWsForm((prev) => (prev ? { ...prev, ...patch } : prev));
  };

  const saveWS = async () => {
    if (!wsForm) return;
    setSavingWS(true);
    setWsMsg(null);
    try {
      const r = await saveWSConfig({
        ...wsForm,
        listen: wsForm.listen.trim(),
        path: wsForm.path.trim(),
        ping_interval_seconds: Number(wsForm.ping_interval_seconds),
        pong_timeout_seconds: Number(wsForm.pong_timeout_seconds),
      });
      setWsForm(r.ws);
      setWsMsg({ kind: 'ok', text: 'Saved to config.yaml. Restart uspdesk to apply.' });
    } catch (e) {
      setWsMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setSavingWS(false);
    }
  };

  const updateMQTT = (patch: Partial<MQTTConfig>) => {
    setMqttForm((prev) => (prev ? { ...prev, ...patch } : prev));
  };

  const saveMQTT = async () => {
    if (!mqttForm) return;
    setSavingMQTT(true);
    setMqttMsg(null);
    try {
      const r = await saveMQTTConfig({
        ...mqttForm,
        listen: mqttForm.listen.trim(),
        keepalive_seconds: Number(mqttForm.keepalive_seconds),
      });
      setMqttForm(r.mqtt);
      setMqttMsg({ kind: 'ok', text: 'Saved to config.yaml. Restart uspdesk to apply.' });
    } catch (e) {
      setMqttMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setSavingMQTT(false);
    }
  };

  const updateWSS = (patch: Partial<WSSConfig>) => {
    setWssForm((prev) => (prev ? { ...prev, ...patch } : prev));
  };

  const updateWSSTLS = (patch: Partial<TLSConfig>) => {
    setWssForm((prev) => (prev ? { ...prev, tls: { ...prev.tls, ...patch } } : prev));
  };

  const saveWSS = async () => {
    if (!wssForm) return;
    setSavingWSS(true);
    setWssMsg(null);
    try {
      const r = await saveWSSConfig({
        ...wssForm,
        listen: wssForm.listen.trim(),
        path: wssForm.path.trim(),
        ping_interval_seconds: Number(wssForm.ping_interval_seconds),
        pong_timeout_seconds: Number(wssForm.pong_timeout_seconds),
        tls: {
          ...wssForm.tls,
          cert_file: wssForm.tls.cert_file.trim(),
          key_file: wssForm.tls.key_file.trim(),
          client_ca_file: wssForm.tls.client_ca_file.trim(),
          min_version: wssForm.tls.min_version.trim(),
        },
      });
      setWssForm(r.wss);
      setWssMsg({ kind: 'ok', text: 'Saved to config.yaml. Restart uspdesk to apply.' });
    } catch (e) {
      setWssMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setSavingWSS(false);
    }
  };

  const updateMQTTS = (patch: Partial<MQTTSConfig>) => {
    setMqttsForm((prev) => (prev ? { ...prev, ...patch } : prev));
  };

  const updateMQTTSTLS = (patch: Partial<TLSConfig>) => {
    setMqttsForm((prev) => (prev ? { ...prev, tls: { ...prev.tls, ...patch } } : prev));
  };

  const saveMQTTS = async () => {
    if (!mqttsForm) return;
    setSavingMQTTS(true);
    setMqttsMsg(null);
    try {
      const r = await saveMQTTSConfig({
        ...mqttsForm,
        listen: mqttsForm.listen.trim(),
        keepalive_seconds: Number(mqttsForm.keepalive_seconds),
        tls: {
          ...mqttsForm.tls,
          cert_file: mqttsForm.tls.cert_file.trim(),
          key_file: mqttsForm.tls.key_file.trim(),
          client_ca_file: mqttsForm.tls.client_ca_file.trim(),
          min_version: mqttsForm.tls.min_version.trim(),
        },
      });
      setMqttsForm(r.mqtts);
      setMqttsMsg({ kind: 'ok', text: 'Saved to config.yaml. Restart uspdesk to apply.' });
    } catch (e) {
      setMqttsMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setSavingMQTTS(false);
    }
  };

  return (
    <div className="workspace settings-page" style={{ display: active ? undefined : 'none' }}>
      <div className="page-title">
        <h2>Settings</h2>
        <p>Changes are written to the data directory and take effect after restarting uspdesk.</p>
      </div>

      <section className="card settings-card">
        <h3>Controller Endpoint ID</h3>
        <p className="settings-desc">
          Saved to <code>config.yaml</code> and applied after <strong>restarting uspdesk</strong>. Empty values are
          auto-generated on startup. Must follow TR-369 2.2 (for example <code>uuid::...</code> or{' '}
          <code>self::my-controller</code>).
        </p>
        <div className="inline-form">
          <input
            className="text-input mono"
            value={identityInput}
            onChange={(e) => setIdentityInput(e.target.value)}
            spellCheck={false}
          />
          <button
            className="btn primary"
            disabled={savingIdentity || !identityInput}
            onClick={() => void saveIdentity()}
          >
            {savingIdentity ? 'Saving...' : 'Save'}
          </button>
        </div>
        {identityMsg && <div className={`inline-msg ${identityMsg.kind}`}>{identityMsg.text}</div>}
      </section>

      <section className="card settings-card">
        <h3>WebSocket Transport</h3>
        <p className="settings-desc">
          Saved to <code>config.yaml</code> and applied after <strong>restarting uspdesk</strong>; Agent access URLs
          and ports change after restart.
        </p>
        {wsForm ? (
          <>
            <div className="ws-form-grid">
              <label className="field">
                <span>Enabled</span>
                <span className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={wsForm.enabled}
                    onChange={(e) => updateWS({ enabled: e.target.checked })}
                  />
                  {wsForm.enabled ? 'Enabled' : 'Disabled'}
                </span>
              </label>
              <label className="field">
                <span>Listen address (host:port)</span>
                <input
                  className="text-input mono"
                  value={wsForm.listen}
                  onChange={(e) => updateWS({ listen: e.target.value })}
                  spellCheck={false}
                  placeholder="0.0.0.0:8080"
                />
              </label>
              <label className="field">
                <span>Path</span>
                <input
                  className="text-input mono"
                  value={wsForm.path}
                  onChange={(e) => updateWS({ path: e.target.value })}
                  spellCheck={false}
                  placeholder="/usp"
                />
              </label>
              <label className="field">
                <span>Ping interval (s)</span>
                <input
                  className="text-input mono"
                  type="number"
                  min={1}
                  value={wsForm.ping_interval_seconds}
                  onChange={(e) => updateWS({ ping_interval_seconds: Number(e.target.value) })}
                />
              </label>
              <label className="field">
                <span>Pong timeout (s)</span>
                <input
                  className="text-input mono"
                  type="number"
                  min={1}
                  value={wsForm.pong_timeout_seconds}
                  onChange={(e) => updateWS({ pong_timeout_seconds: Number(e.target.value) })}
                />
              </label>
              <label className="field">
                <span>Single-session policy</span>
                <select
                  className="text-input"
                  value={wsForm.single_session_policy}
                  onChange={(e) => updateWS({ single_session_policy: e.target.value })}
                >
                  <option value="replace">replace - new connection replaces the old one</option>
                  <option value="reject">reject - reject the new connection</option>
                </select>
              </label>
            </div>
            <div className="ws-actions">
              <button className="btn primary" disabled={savingWS} onClick={() => void saveWS()}>
                {savingWS ? 'Saving...' : 'Save websocket config'}
              </button>
            </div>
          </>
        ) : (
          <div className="empty-inline">Loading config.yaml...</div>
        )}
        {wsMsg && <div className={`inline-msg ${wsMsg.kind}`}>{wsMsg.text}</div>}
      </section>

      <section className="card settings-card">
        <h3>WebSocket Transport (secure)</h3>
        <p className="settings-desc">
          WebSocket over TLS with the same USP subprotocol and session policy. Saved to <code>config.yaml</code> and
          applied after <strong>restarting uspdesk</strong>.
        </p>
        {wssForm ? (
          <>
            <div className="ws-form-grid">
              <label className="field">
                <span>Enabled</span>
                <span className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={wssForm.enabled}
                    onChange={(e) => updateWSS({ enabled: e.target.checked })}
                  />
                  {wssForm.enabled ? 'Enabled' : 'Disabled'}
                </span>
              </label>
              <label className="field">
                <span>Listen address (host:port)</span>
                <input
                  className="text-input mono"
                  value={wssForm.listen}
                  onChange={(e) => updateWSS({ listen: e.target.value })}
                  spellCheck={false}
                  placeholder="0.0.0.0:8443"
                />
              </label>
              <label className="field">
                <span>Path</span>
                <input
                  className="text-input mono"
                  value={wssForm.path}
                  onChange={(e) => updateWSS({ path: e.target.value })}
                  spellCheck={false}
                  placeholder="/usp"
                />
              </label>
              <label className="field">
                <span>Ping interval (s)</span>
                <input
                  className="text-input mono"
                  type="number"
                  min={1}
                  value={wssForm.ping_interval_seconds}
                  onChange={(e) => updateWSS({ ping_interval_seconds: Number(e.target.value) })}
                />
              </label>
              <label className="field">
                <span>Pong timeout (s)</span>
                <input
                  className="text-input mono"
                  type="number"
                  min={1}
                  value={wssForm.pong_timeout_seconds}
                  onChange={(e) => updateWSS({ pong_timeout_seconds: Number(e.target.value) })}
                />
              </label>
              <label className="field">
                <span>Single-session policy</span>
                <select
                  className="text-input"
                  value={wssForm.single_session_policy}
                  onChange={(e) => updateWSS({ single_session_policy: e.target.value })}
                >
                  <option value="replace">replace - new connection replaces the old one</option>
                  <option value="reject">reject - reject the new connection</option>
                </select>
              </label>
            </div>
            <div className="ws-form-grid">
              <TLSFields value={wssForm.tls} onChange={updateWSSTLS} />
            </div>
            <div className="ws-actions">
              <button className="btn primary" disabled={savingWSS} onClick={() => void saveWSS()}>
                {savingWSS ? 'Saving...' : 'Save websocket(secure) config'}
              </button>
            </div>
          </>
        ) : (
          <div className="empty-inline">Loading config.yaml...</div>
        )}
        {wssMsg && <div className={`inline-msg ${wssMsg.kind}`}>{wssMsg.text}</div>}
      </section>

      <section className="card settings-card">
        <h3>MQTT 5 Transport</h3>
        <p className="settings-desc">
          Runs the embedded MQTT v5 broker and the controller MQTT client. Saved to <code>config.yaml</code> and
          applied after <strong>restarting uspdesk</strong>; Agent broker endpoints and topics change after restart.
        </p>
        {mqttForm ? (
          <>
            <div className="ws-form-grid">
              <label className="field">
                <span>Enabled</span>
                <span className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={mqttForm.enabled}
                    onChange={(e) => updateMQTT({ enabled: e.target.checked })}
                  />
                  {mqttForm.enabled ? 'Enabled' : 'Disabled'}
                </span>
              </label>
              <label className="field">
                <span>Broker listen address (host:port)</span>
                <input
                  className="text-input mono"
                  value={mqttForm.listen}
                  onChange={(e) => updateMQTT({ listen: e.target.value })}
                  spellCheck={false}
                  placeholder="0.0.0.0:1883"
                />
              </label>
              <label className="field">
                <span>Controller topic</span>
                <input
                  className="text-input mono"
                  value={mqttTransport?.topic ?? ''}
                  disabled
                  spellCheck={false}
                  placeholder="usp/<controller-id>/controller"
                  title="Controller topic is fixed and cannot be modified"
                />
              </label>
              <label className="field">
                <span>Keepalive (s)</span>
                <input
                  className="text-input mono"
                  type="number"
                  min={1}
                  value={mqttForm.keepalive_seconds}
                  onChange={(e) => updateMQTT({ keepalive_seconds: Number(e.target.value) })}
                />
              </label>
            </div>
            <div className="ws-actions">
              <button className="btn primary" disabled={savingMQTT} onClick={() => void saveMQTT()}>
                {savingMQTT ? 'Saving...' : 'Save mqtt config'}
              </button>
            </div>
          </>
        ) : (
          <div className="empty-inline">Loading config.yaml...</div>
        )}
        {mqttMsg && <div className={`inline-msg ${mqttMsg.kind}`}>{mqttMsg.text}</div>}
      </section>

      <section className="card settings-card">
        <h3>MQTT 5 Transport (secure)</h3>
        <p className="settings-desc">
          Embedded MQTT v5 broker listening with TLS. Saved to <code>config.yaml</code> and applied after{' '}
          <strong>restarting uspdesk</strong>; Agent broker endpoints and topics change after restart.
        </p>
        {mqttsForm ? (
          <>
            <div className="ws-form-grid">
              <label className="field">
                <span>Enabled</span>
                <span className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={mqttsForm.enabled}
                    onChange={(e) => updateMQTTS({ enabled: e.target.checked })}
                  />
                  {mqttsForm.enabled ? 'Enabled' : 'Disabled'}
                </span>
              </label>
              <label className="field">
                <span>Broker listen address (host:port)</span>
                <input
                  className="text-input mono"
                  value={mqttsForm.listen}
                  onChange={(e) => updateMQTTS({ listen: e.target.value })}
                  spellCheck={false}
                  placeholder="0.0.0.0:8883"
                />
              </label>
              <label className="field">
                <span>Controller topic</span>
                <input
                  className="text-input mono"
                  value={mqttsTransport?.topic ?? ''}
                  disabled
                  spellCheck={false}
                  placeholder="usp/controller"
                  title="Controller topic is fixed and cannot be modified"
                />
              </label>
              <label className="field">
                <span>Keepalive (s)</span>
                <input
                  className="text-input mono"
                  type="number"
                  min={1}
                  value={mqttsForm.keepalive_seconds}
                  onChange={(e) => updateMQTTS({ keepalive_seconds: Number(e.target.value) })}
                />
              </label>
            </div>
            <div className="ws-form-grid">
              <TLSFields value={mqttsForm.tls} onChange={updateMQTTSTLS} />
            </div>
            <div className="ws-actions">
              <button className="btn primary" disabled={savingMQTTS} onClick={() => void saveMQTTS()}>
                {savingMQTTS ? 'Saving...' : 'Save mqtt(secure) config'}
              </button>
            </div>
          </>
        ) : (
          <div className="empty-inline">Loading config.yaml...</div>
        )}
        {mqttsMsg && <div className={`inline-msg ${mqttsMsg.kind}`}>{mqttsMsg.text}</div>}
      </section>

      <div className="path-hint">
        Config file: <code>{status?.config_path}</code> · Data directory: <code>{status?.data_dir}</code>
      </div>
    </div>
  );
}
