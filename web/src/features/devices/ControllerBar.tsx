import { useState } from 'react';
import { CopyIcon } from '../../shared/components/CopyIcon';
import { useCopyFeedback } from '../../shared/hooks/useCopyFeedback';
import type { StatusInfo, TransportStatus } from './types';

const SCOPE_LABELS: Record<string, string> = {
  loopback: 'Loopback',
  lan: 'LAN',
  address: 'Address',
};

const SCOPE_HINTS: Record<string, string> = {
  loopback: 'Same host only (used by the built-in Mock Agent)',
  lan: 'Reachable by devices on the same LAN',
  address: 'Transport is bound to this explicit address',
};

export function ControllerBar({ status }: { status: StatusInfo | null }) {
  const [infoOpen, setInfoOpen] = useState(false);
  const { copied, copy } = useCopyFeedback();

  const findTransport = (type: string, secure: boolean): TransportStatus | null =>
    (status?.transports || []).find((t) => t.type === type && Boolean(t.secure) === secure) ?? null;
  const wsTransport = findTransport('ws', false);
  const wssTransport = findTransport('ws', true);
  const mqttTransport = findTransport('mqtt', false);
  const mqttsTransport = findTransport('mqtt', true);
  const wsDisabled = !wsTransport || !wsTransport.enabled;
  const wssDisabled = !wssTransport || !wssTransport.enabled;
  const mqttDisabled = !mqttTransport || !mqttTransport.enabled;
  const mqttsDisabled = !mqttsTransport || !mqttsTransport.enabled;
  const transportSections = [
    { key: 'ws', title: 'websocket', transport: wsTransport, disabled: wsDisabled },
    { key: 'wss', title: 'websocket(secure)', transport: wssTransport, disabled: wssDisabled },
    { key: 'mqtt', title: 'mqtt', transport: mqttTransport, disabled: mqttDisabled },
    { key: 'mqtts', title: 'mqtt(secure)', transport: mqttsTransport, disabled: mqttsDisabled },
  ];

  const copyControllerID = () => {
    if (status?.controller_id) void copy(status.controller_id);
  };

  return (
    <div className="controller-info">
      <div className="controller-bar">
        <button
          className={`controller-trigger ${infoOpen ? 'open' : ''}`}
          onClick={() => setInfoOpen((v) => !v)}
          aria-expanded={infoOpen}
          aria-haspopup="true"
        >
          <span className="controller-trigger-label">Controller EID</span>
          <code>{status?.controller_id ?? 'Loading...'}</code>
          <span className="controller-caret">{infoOpen ? '▴' : '▾'}</span>
        </button>
        <button
          className={`controller-copy ${copied ? 'copied' : ''}`}
          onClick={copyControllerID}
          disabled={!status?.controller_id}
          title={copied ? 'Copied' : 'Copy Controller EID'}
          aria-label="Copy Controller EID"
        >
          <CopyIcon copied={copied} />
        </button>
      </div>
      {infoOpen && (
        <div className="controller-popover">
          <div className="popover-head">
            <h3>Controller Info</h3>
            <div className="popover-pills">
              <span className={`pill ${wsDisabled ? 'warn' : 'ok'}`}>
                websocket {wsDisabled ? 'disabled' : 'listening'}
              </span>
              <span className={`pill ${wssDisabled ? 'warn' : 'ok'}`}>
                websocket(secure) {wssDisabled ? 'disabled' : 'listening'}
              </span>
              <span className={`pill ${mqttDisabled ? 'warn' : 'ok'}`}>
                mqtt {mqttDisabled ? 'disabled' : 'listening'}
              </span>
              <span className={`pill ${mqttsDisabled ? 'warn' : 'ok'}`}>
                mqtt(secure) {mqttsDisabled ? 'disabled' : 'listening'}
              </span>
            </div>
          </div>
          {transportSections.map((sec) => (
            <div className="popover-section" key={sec.key}>
              <div className="popover-row">
                <span>{sec.title}</span>
                {sec.disabled ? (
                  <span className="popover-muted">Disabled (enable in Settings; restart required)</span>
                ) : (
                  <code>
                    {sec.transport?.listen}
                    {sec.transport?.path}
                  </code>
                )}
              </div>
              {!sec.disabled && sec.transport?.topic && (
                <div className="popover-row">
                  <span>Controller topic</span>
                  <code>{sec.transport.topic}</code>
                </div>
              )}
              {(sec.transport?.endpoints || []).map((ep) => (
                <div className="popover-endpoint" key={ep.url}>
                  <div className="popover-endpoint-head">
                    <span className="endpoint-label">{SCOPE_LABELS[ep.scope] ?? ep.scope}</span>
                    <code>{ep.url}</code>
                  </div>
                  <small>{SCOPE_HINTS[ep.scope] ?? ''}</small>
                </div>
              ))}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
