import { useEffect, useRef, useState } from 'react';
import { CopyablePre } from '../../shared/components/CopyablePre';
import { fullTime } from '../../shared/format';
import { OPS, templateFor } from '../../shared/ops';
import type { Op } from '../../shared/ops';
import type { Msg } from '../../shared/types';
import { connLabel, deviceKey } from '../devices/format';
import type { Device } from '../devices/types';
import { createTemplate } from '../templates/api';
import type { RequestTemplate } from '../templates/types';
import { sendRequest } from './api';
import { statusLabel, statusPillClass } from './format';
import type { HistoryEntry } from './types';

export function DeviceDebugView({
  active,
  selected,
  templates,
  onRefreshTemplates,
  onRefreshHistory,
  onRefreshDevices,
}: {
  active: boolean;
  selected: Device | null;
  templates: RequestTemplate[];
  onRefreshTemplates: () => Promise<void> | void;
  onRefreshHistory: () => Promise<void> | void;
  onRefreshDevices: () => Promise<void> | void;
}) {
  const [op, setOp] = useState<Op>('get');
  const [argsText, setArgsText] = useState<string>(templateFor('get'));
  const [sending, setSending] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [result, setResult] = useState<HistoryEntry | null>(null);
  const [resultTab, setResultTab] = useState<'response' | 'request'>('response');
  const [templateMenuOpen, setTemplateMenuOpen] = useState(false);
  const [saveTplStep, setSaveTplStep] = useState(false);
  const [saveTplName, setSaveTplName] = useState('');
  const [saveTplMsg, setSaveTplMsg] = useState<Msg | null>(null);
  const [savingSendTpl, setSavingSendTpl] = useState(false);
  const [templateNotice, setTemplateNotice] = useState('');
  const templateMenuRef = useRef<HTMLDivElement | null>(null);
  const templateKeyRef = useRef<string>('');
  const argsDraftRef = useRef<Partial<Record<Op, string>>>({});

  const selectedKey = selected ? deviceKey(selected) : '';
  const selectedVersion = selected?.version ?? '';

  useEffect(() => {
    const key = `${selectedKey}|${selectedVersion}`;
    if (templateKeyRef.current === key) return;
    templateKeyRef.current = key;
    argsDraftRef.current = {};
    setArgsText(templateFor(op, selectedVersion));
    // op is read only when the device or its declared version changes;
    // chooseOp applies the version-aware template directly.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedKey, selectedVersion]);

  useEffect(() => {
    if (!templateMenuOpen) return;
    const onPointerDown = (e: PointerEvent) => {
      if (templateMenuRef.current && !templateMenuRef.current.contains(e.target as Node)) {
        setTemplateMenuOpen(false);
        setSaveTplStep(false);
        setSaveTplMsg(null);
      }
    };
    document.addEventListener('pointerdown', onPointerDown);
    return () => document.removeEventListener('pointerdown', onPointerDown);
  }, [templateMenuOpen]);

  useEffect(() => {
    if (!templateNotice) return;
    const timer = window.setTimeout(() => setTemplateNotice(''), 2500);
    return () => window.clearTimeout(timer);
  }, [templateNotice]);

  const chooseOp = (next: Op) => {
    if (next === op) return;
    argsDraftRef.current[op] = argsText;
    setOp(next);
    setArgsText(argsDraftRef.current[next] ?? templateFor(next, selectedVersion));
    setFormError(null);
  };

  const send = async () => {
    if (!selected) return;
    let args: unknown;
    try {
      args = JSON.parse(argsText.trim() || '{}');
    } catch (e) {
      setFormError(`Invalid arguments JSON: ${(e as Error).message}`);
      return;
    }
    setSending(true);
    setFormError(null);
    try {
      const entry = await sendRequest(selected.endpoint_id, {
        mtp_type: selected.conn_type,
        op,
        args,
        timeout_ms: 10000,
      });
      setResult(entry);
      setResultTab('response');
      void onRefreshHistory();
      void onRefreshDevices();
    } catch (e) {
      setFormError((e as Error).message);
    } finally {
      setSending(false);
    }
  };

  const applyRequestTemplate = (id: string) => {
    const tpl = templates.find((t) => t.id === id);
    if (!tpl) return;
    setOp(tpl.op);
    argsDraftRef.current[tpl.op] = tpl.args;
    setArgsText(tpl.args);
    setFormError(null);
  };

  const closeSendTemplateMenu = () => {
    setTemplateMenuOpen(false);
    setSaveTplStep(false);
    setSaveTplMsg(null);
  };

  const saveCurrentToTemplate = async () => {
    const name = saveTplName.trim();
    if (!name) {
      setSaveTplMsg({ kind: 'error', text: 'Template name must not be empty.' });
      return;
    }
    let parsed: unknown;
    try {
      parsed = JSON.parse(argsText);
    } catch (e) {
      setSaveTplMsg({ kind: 'error', text: `Arguments must be valid JSON: ${(e as Error).message}` });
      return;
    }
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
      setSaveTplMsg({ kind: 'error', text: 'Arguments must be a JSON object.' });
      return;
    }
    setSavingSendTpl(true);
    setSaveTplMsg(null);
    try {
      const r = await createTemplate({ name, op, args: argsText });
      await onRefreshTemplates();
      closeSendTemplateMenu();
      setTemplateNotice(`Saved template "${r.template.name}"`);
    } catch (e) {
      setSaveTplMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setSavingSendTpl(false);
    }
  };

  const templatesForOp = templates.filter((t) => t.op === op);
  const responseBody =
    result?.response_json && result.response_json.trim() !== ''
      ? result.response_json
      : result
        ? result.error_msg || '(no response body)'
        : '';

  if (!selected) {
    return (
      <div className="card placeholder" style={{ display: active ? undefined : 'none' }}>
        <h2>Waiting for a device</h2>
        <p>Once a device connects, select an operation, fill in the arguments and send a USP request.</p>
      </div>
    );
  }

  return (
    <div className="workspace" style={{ display: active ? undefined : 'none' }}>
      <div className="device-header">
        <div>
          <h2>{selected.endpoint_id}</h2>
          <span className="meta-item">Session: {selected.session_mode}</span>
        </div>
        <div className="device-header-meta">
          <span className="status-item">
            <span className="status-label">{connLabel(selected.conn_type, selected.secure)}</span>
            <span className={`pill ${selected.long_conn_status ? 'ok' : 'err'}`}>
              {selected.long_conn_status ? 'Connected' : 'Disconnected'}
            </span>
          </span>
          <span className="status-item">
            <span className="status-label">MTPConn</span>
            <span className={`pill ${selected.mtp_conn_status ? 'ok' : 'err'}`}>
              {selected.mtp_conn_status ? 'Connected' : 'Disconnected'}
            </span>
          </span>
          <span className="meta-item">USP: {selected.version || '-'}</span>
          <span className="meta-item">Remote: {selected.remote_addr || '-'}</span>
        </div>
      </div>

      <section className="card composer">
        <div className="op-tabs">
          {OPS.map((o) => (
            <button
              key={o.value}
              className={`op-tab ${op === o.value ? 'active' : ''}`}
              onClick={() => chooseOp(o.value)}
            >
              {o.label}
            </button>
          ))}
        </div>
        <div className="args-head">
          <label htmlFor="args">Request arguments (JSON)</label>
          {op !== 'get_supported_protocol' && (
            <div className="args-head-actions">
              <button
                className="btn ghost small"
                onClick={() => {
                  delete argsDraftRef.current[op];
                  setArgsText(templateFor(op, selectedVersion));
                }}
              >
                Reset template
              </button>
              <select
                className="template-picker"
                value=""
                disabled={templatesForOp.length === 0}
                title="Load a saved Request Template"
                aria-label="Select Request Template"
                onChange={(e) => {
                  applyRequestTemplate(e.target.value);
                  e.target.value = '';
                }}
              >
                <option value="">
                  {templatesForOp.length === 0 ? 'No saved templates' : 'Select template...'}
                </option>
                {templatesForOp.map((tpl) => (
                  <option key={tpl.id} value={tpl.id}>
                    {tpl.name}
                  </option>
                ))}
              </select>
            </div>
          )}
        </div>
        <textarea
          id="args"
          className="code-input"
          value={argsText}
          onChange={(e) => setArgsText(e.target.value)}
          spellCheck={false}
          rows={14}
        />
        <div className="send-row">
          <span className="send-hint">
            Sent over <code>no_session_context</code> via <code>{connLabel(selected.conn_type, selected.secure)}</code>{' '}
            to <code>{selected.endpoint_id}</code>
          </span>
          <div className="send-actions">
            {templateNotice && <span className="form-ok">{templateNotice}</span>}
            {formError && <span className="form-error">{formError}</span>}
            <div className="send-more-wrap" ref={templateMenuRef}>
              <button
                className="btn primary"
                disabled={sending || !selected.long_conn_status || !selected.mtp_conn_status}
                onClick={() => void send()}
              >
                {sending ? 'Waiting for response...' : 'Send'}
              </button>
              {op !== 'get_supported_protocol' && (
                <>
                  <button
                    className="btn primary send-more-btn"
                    aria-label="More send actions"
                    aria-haspopup="menu"
                    aria-expanded={templateMenuOpen}
                    title="More actions"
                    onClick={() => {
                      if (templateMenuOpen) {
                        closeSendTemplateMenu();
                      } else {
                        setTemplateMenuOpen(true);
                      }
                    }}
                  >
                    <svg
                      viewBox="0 0 24 24"
                      width="16"
                      height="16"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="2"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      aria-hidden="true"
                    >
                      <line x1="12" y1="5" x2="12" y2="19" />
                      <polyline points="19 12 12 19 5 12" />
                    </svg>
                  </button>
                  {templateMenuOpen && (
                    <div className="send-more-menu" role="menu">
                      {!saveTplStep ? (
                        <button
                          className="send-menu-item"
                          role="menuitem"
                          onClick={() => {
                            setSaveTplName(`${op} template`);
                            setSaveTplMsg(null);
                            setSaveTplStep(true);
                          }}
                        >
                          Save to Request Template
                        </button>
                      ) : (
                        <div className="save-template-form">
                          <label htmlFor="save-tpl-name">Template name</label>
                          <input
                            id="save-tpl-name"
                            className="text-input mono"
                            autoFocus
                            value={saveTplName}
                            onChange={(e) => setSaveTplName(e.target.value)}
                            onKeyDown={(e) => {
                              if (e.key === 'Enter') void saveCurrentToTemplate();
                              if (e.key === 'Escape') closeSendTemplateMenu();
                            }}
                            placeholder="My request template"
                            spellCheck={false}
                          />
                          {saveTplMsg && (
                            <div className={`inline-msg ${saveTplMsg.kind}`}>{saveTplMsg.text}</div>
                          )}
                          <div className="save-template-actions">
                            <button className="btn ghost small" onClick={closeSendTemplateMenu}>
                              Cancel
                            </button>
                            <button
                              className="btn primary small"
                              disabled={savingSendTpl || !saveTplName.trim()}
                              onClick={() => void saveCurrentToTemplate()}
                            >
                              {savingSendTpl ? 'Saving...' : 'Save'}
                            </button>
                          </div>
                        </div>
                      )}
                    </div>
                  )}
                </>
              )}
            </div>
          </div>
        </div>
      </section>

      <section className="card result-card">
        <div className="card-head">
          <h3>Result</h3>
          {result && (
            <span className={`pill ${statusPillClass(result)}`}>
              {statusLabel(result)}
              {result.error_code ? ` · ${result.error_code}` : ''}
            </span>
          )}
        </div>
        {!result ? (
          <div className="empty-inline">Send a request to see the response here.</div>
        ) : (
          <>
            <div className="result-meta">
              <span>
                op <code>{result.op}</code>
              </span>
              <span>
                msg_id <code>{result.msg_id}</code>
              </span>
              <span>Duration {result.duration_ms} ms</span>
              <span>{fullTime(result.created_at)}</span>
            </div>
            {!result.ok && result.error_msg && (
              <div className="error-banner">
                <strong>{statusLabel(result)}</strong>
                <span>{result.error_msg}</span>
              </div>
            )}
            <div className="result-tabs">
              <button
                className={resultTab === 'response' ? 'active' : ''}
                onClick={() => setResultTab('response')}
              >
                Response
              </button>
              <button
                className={resultTab === 'request' ? 'active' : ''}
                onClick={() => setResultTab('request')}
              >
                Request
              </button>
            </div>
            {resultTab === 'response' && (
              <CopyablePre
                text={result.response_json && result.response_json.trim() !== '' ? result.response_json : ''}
                placeholder={responseBody || '(empty)'}
              />
            )}
            {resultTab === 'request' && <CopyablePre text={result.request_json || ''} />}
          </>
        )}
      </section>
    </div>
  );
}
