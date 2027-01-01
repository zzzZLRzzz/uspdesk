import { Fragment, useCallback, useEffect, useMemo, useRef, useState } from 'react';

type Op =
  | 'get'
  | 'get_supported_dm'
  | 'get_instances'
  | 'get_supported_protocol'
  | 'set'
  | 'add'
  | 'delete'
  | 'operate';

type View = 'device' | 'trace' | 'logs' | 'history' | 'templates' | 'settings';

const OPS: { value: Op; label: string }[] = [
  { value: 'get', label: 'Get' },
  { value: 'get_supported_dm', label: 'GetSupportedDM' },
  { value: 'get_instances', label: 'GetInstances' },
  { value: 'get_supported_protocol', label: 'GetSupportedProtocol' },
  { value: 'set', label: 'Set' },
  { value: 'add', label: 'Add' },
  { value: 'delete', label: 'Delete' },
  { value: 'operate', label: 'Operate' },
];

const GET_ARGS_BASE = {
  param_paths: ['Device.DeviceInfo.', 'Device.WiFi.Radio.1.Channel'],
};

const SUPPORTED_DM_ARGS = {
  obj_paths: ['Device.'],
  first_level_only: false,
  return_commands: true,
  return_events: true,
  return_params: true,
  return_unique_key_sets: true,
};

const TEMPLATES: Record<Op, string> = {
  get: JSON.stringify({ ...GET_ARGS_BASE, max_depth: 0 }, null, 2),
  get_supported_dm: JSON.stringify(SUPPORTED_DM_ARGS, null, 2),
  get_instances: JSON.stringify(
    {
      obj_paths: ['Device.WiFi.Radio.', 'Device.WiFi.SSID.'],
      first_level_only: false,
    },
    null,
    2,
  ),
  get_supported_protocol: JSON.stringify({}, null, 2),
  set: JSON.stringify(
    {
      allow_partial: false,
      update_objs: [
        {
          obj_path: 'Device.WiFi.Radio.1.',
          param_settings: [{ param: 'Enable', value: 'false', required: false }],
        },
      ],
    },
    null,
    2,
  ),
  add: JSON.stringify(
    {
      allow_partial: false,
      create_objs: [
        {
          obj_path: 'Device.WiFi.SSID.',
          param_settings: [
            { param: 'SSID', value: 'Guest', required: true },
            { param: 'Enable', value: 'true', required: false },
          ],
        },
      ],
    },
    null,
    2,
  ),
  delete: JSON.stringify(
    {
      allow_partial: false,
      obj_paths: ['Device.WiFi.SSID.3.'],
    },
    null,
    2,
  ),
  operate: JSON.stringify(
    {
      command: 'Device.WiFi.Radio.1.GetStatistics()',
      command_key: 'cmd-1',
      send_resp: true,
      input_args: {},
    },
    null,
    2,
  ),
};

function versionAtLeast(version: string | undefined, major: number, minor: number): boolean {
  if (!version) return true;
  const m = /^(\d+)\.(\d+)$/.exec(version.trim());
  if (!m) return true;
  const vMajor = Number(m[1]);
  const vMinor = Number(m[2]);
  if (vMajor !== major) return vMajor > major;
  return vMinor >= minor;
}

// templateFor returns the request arguments template adapted to features
// introduced after the device's declared USP version.
function templateFor(op: Op, version?: string): string {
  if (op === 'get' && !versionAtLeast(version, 1, 2)) {
    return JSON.stringify(GET_ARGS_BASE, null, 2);
  }
  if (op === 'get_supported_dm' && !versionAtLeast(version, 1, 2)) {
    return JSON.stringify(
      {
        obj_paths: SUPPORTED_DM_ARGS.obj_paths,
        first_level_only: SUPPORTED_DM_ARGS.first_level_only,
        return_commands: SUPPORTED_DM_ARGS.return_commands,
        return_events: SUPPORTED_DM_ARGS.return_events,
        return_params: SUPPORTED_DM_ARGS.return_params,
      },
      null,
      2,
    );
  }
  return TEMPLATES[op];
}

interface Device {
  endpoint_id: string;
  conn_type: string;
  secure?: boolean;
  long_conn_status: boolean;
  mtp_conn_status: boolean;
  remote_addr: string;
  connected_at?: string;
  session_mode: string;
  version?: string;
}

function deviceKey(d: Device): string {
  return `${d.conn_type}:${d.secure ? 'tls' : 'plain'}:${d.endpoint_id}`;
}

function connLabel(connType: string, secure?: boolean): string {
  const base = connType === 'ws' ? 'websocket' : connType;
  return secure ? `${base}(secure)` : base;
}

interface HistoryEntry {
  id: string;
  device_id: string;
  op: string;
  msg_id: string;
  ok: boolean;
  status: string;
  error_code?: number;
  error_msg?: string;
  request_json?: string;
  response_json?: string;
  duration_ms: number;
  created_at: string;
}

interface TraceEntry {
  id: number;
  time: string;
  direction: string;
  conn_id?: string;
  device_id?: string;
  from_id?: string;
  to_id?: string;
  record_type: string;
  message_type?: string;
  size: number;
  content_json?: string;
}

interface StatusInfo {
  version: string;
  controller_id: string;
  ui_addr: string;
  mock_agent_enabled: boolean;
  plaintext: boolean;
  data_dir: string;
  config_path: string;
  transports: TransportStatus[];
}

interface TransportEndpoint {
  scope: 'loopback' | 'lan' | 'address' | string;
  url: string;
}

interface TransportStatus {
  type: string;
  secure?: boolean;
  enabled: boolean;
  listening: boolean;
  listen?: string;
  path?: string;
  topic?: string;
  endpoints?: TransportEndpoint[];
}

interface WSConfig {
  enabled: boolean;
  listen: string;
  path: string;
  ping_interval_seconds: number;
  pong_timeout_seconds: number;
  single_session_policy: string;
}

interface MQTTConfig {
  enabled: boolean;
  listen: string;
  keepalive_seconds: number;
}

interface TLSConfig {
  cert_file: string;
  key_file: string;
  client_ca_file: string;
  require_client_cert: boolean;
  min_version: string;
}

interface WSSConfig extends WSConfig {
  tls: TLSConfig;
}

interface MQTTSConfig extends MQTTConfig {
  tls: TLSConfig;
}

interface AppConfig {
  server: {
    ui: { listen: string };
    transports: {
      ws: WSConfig;
      wss: WSSConfig;
      mqtt: MQTTConfig;
      mqtts: MQTTSConfig;
    };
  };
  log: { level: string };
  mock_agent: { enabled: boolean; endpoint_id: string };
  protocol: { integrity: boolean };
}

interface RequestTemplate {
  id: string;
  name: string;
  op: Op;
  args: string;
  created_at?: string;
  updated_at?: string;
}

interface Msg {
  kind: 'ok' | 'error';
  text: string;
}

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

async function api<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    credentials: 'same-origin',
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers || {}),
    },
  });
  const text = await res.text();
  let data: unknown = null;
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = text;
    }
  }
  if (!res.ok) {
    const msg =
      data && typeof data === 'object' && 'error' in data
        ? String((data as { error: unknown }).error)
        : `HTTP ${res.status}`;
    throw new Error(msg);
  }
  return data as T;
}

async function copyToClipboard(value: string): Promise<boolean> {
  if (!value) return false;
  try {
    await navigator.clipboard.writeText(value);
    return true;
  } catch {
    const ta = document.createElement('textarea');
    ta.value = value;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand('copy');
    document.body.removeChild(ta);
    return ok;
  }
}

function CopyIcon({ copied, size = 15 }: { copied: boolean; size?: number }) {
  return (
    <svg
      viewBox="0 0 24 24"
      width={size}
      height={size}
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {copied ? (
        <path d="M20 6 9 17l-5-5" />
      ) : (
        <>
          <rect x="9" y="9" width="12" height="12" rx="2" />
          <path d="M5 15V5a2 2 0 0 1 2-2h10" />
        </>
      )}
    </svg>
  );
}

function isJsonContainer(value: unknown): value is Record<string, unknown> | unknown[] {
  return typeof value === 'object' && value !== null;
}

function collectContainerPaths(value: unknown, path = '$', out: string[] = []): string[] {
  if (Array.isArray(value)) {
    if (value.length) out.push(path);
    value.forEach((item, index) => collectContainerPaths(item, `${path}[${index}]`, out));
  } else if (isJsonContainer(value)) {
    const entries = Object.entries(value);
    if (entries.length) out.push(path);
    for (const [key, item] of entries) collectContainerPaths(item, `${path}.${key}`, out);
  }
  return out;
}

function JsonPrimitive({ value }: { value: unknown }) {
  if (typeof value === 'string') return <span className="jt-string">{JSON.stringify(value)}</span>;
  if (typeof value === 'number') return <span className="jt-number">{String(value)}</span>;
  if (typeof value === 'boolean') return <span className="jt-boolean">{String(value)}</span>;
  if (value === null) return <span className="jt-null">null</span>;
  return <span className="jt-null">{String(value)}</span>;
}

function JsonNode({
  value,
  label,
  path,
  comma,
  depth,
  collapsed,
  onToggle,
}: {
  value: unknown;
  label?: string;
  path: string;
  comma: boolean;
  depth: number;
  collapsed: Set<string>;
  onToggle: (path: string) => void;
}) {
  const labelEl = label !== undefined && (
    <>
      <span className="jt-key">{JSON.stringify(label)}</span>
      <span className="jt-punct">: </span>
    </>
  );

  if (!isJsonContainer(value)) {
    return (
      <div className="jt-line" style={{ paddingLeft: depth * 14 }}>
        <span className="jt-content">
          {labelEl}
          <JsonPrimitive value={value} />
          {comma && <span className="jt-punct">,</span>}
        </span>
      </div>
    );
  }

  const isArray = Array.isArray(value);
  const entries: [string, unknown][] = isArray
    ? value.map((item, index) => [String(index), item])
    : Object.entries(value);
  const open = isArray ? '[' : '{';
  const close = isArray ? ']' : '}';

  if (entries.length === 0) {
    return (
      <div className="jt-line" style={{ paddingLeft: depth * 14 }}>
        <span className="jt-content">
          {labelEl}
          <span className="jt-punct">
            {open}
            {close}
            {comma ? ',' : ''}
          </span>
        </span>
      </div>
    );
  }

  const isCollapsed = collapsed.has(path);
  return (
    <>
      <div className="jt-line" style={{ paddingLeft: depth * 14 }}>
        <button
          type="button"
          className="jt-toggle"
          onClick={() => onToggle(path)}
          aria-label={isCollapsed ? 'Expand' : 'Collapse'}
        >
          {isCollapsed ? '▸' : '▾'}
        </button>
        <span className="jt-content">
          {labelEl}
          <span className="jt-punct">{open}</span>
          {isCollapsed && (
            <>
              <span className="jt-summary">
                {' '}
                … {entries.length} {isArray ? (entries.length === 1 ? 'item' : 'items') : entries.length === 1 ? 'key' : 'keys'}{' '}
              </span>
              <span className="jt-punct">
                {close}
                {comma ? ',' : ''}
              </span>
            </>
          )}
        </span>
      </div>
      {!isCollapsed && (
        <>
          {entries.map(([entryKey, entryValue], index) => (
            <JsonNode
              key={entryKey}
              value={entryValue}
              label={isArray ? undefined : entryKey}
              path={isArray ? `${path}[${entryKey}]` : `${path}.${entryKey}`}
              comma={index < entries.length - 1}
              depth={depth + 1}
              collapsed={collapsed}
              onToggle={onToggle}
            />
          ))}
          <div className="jt-line" style={{ paddingLeft: depth * 14 + 14 }}>
            <span className="jt-content">
              <span className="jt-punct">
                {close}
                {comma ? ',' : ''}
              </span>
            </span>
          </div>
        </>
      )}
    </>
  );
}

function CopyablePre({
  text,
  placeholder = '(empty)',
  className = '',
}: {
  text: string;
  placeholder?: string;
  className?: string;
}) {
  const [copied, setCopied] = useState(false);
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set());
  const timer = useRef<number | null>(null);

  const parsed = useMemo(() => {
    if (!text) return { ok: false as const, value: null };
    try {
      return { ok: true as const, value: JSON.parse(text) as unknown };
    } catch {
      return { ok: false as const, value: null };
    }
  }, [text]);

  useEffect(() => {
    setCollapsed(new Set());
  }, [text]);

  useEffect(
    () => () => {
      if (timer.current) window.clearTimeout(timer.current);
    },
    [],
  );

  const treeValue = parsed.ok && isJsonContainer(parsed.value) ? parsed.value : null;
  const foldable = treeValue ? collectContainerPaths(treeValue).filter((path) => path !== '$') : [];
  const allCollapsed = foldable.length > 0 && foldable.every((path) => collapsed.has(path));

  const toggle = (path: string) => {
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  };

  const toggleAll = () => {
    setCollapsed(allCollapsed ? new Set() : new Set(foldable));
  };

  const handleCopy = async () => {
    if (!text) return;
    const ok = await copyToClipboard(text);
    if (!ok) return;
    setCopied(true);
    if (timer.current) window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setCopied(false), 1500);
  };

  return (
    <div className="copyable-pre">
      {text ? (
        treeValue ? (
          <div className={`json-view json-tree ${className}`.trim()}>
            <JsonNode
              value={treeValue}
              path="$"
              comma={false}
              depth={0}
              collapsed={collapsed}
              onToggle={toggle}
            />
          </div>
        ) : (
          <pre className={`json-view ${className}`.trim()}>{text}</pre>
        )
      ) : (
        <pre className={`json-view ${className}`.trim()}>{placeholder}</pre>
      )}
      <div className="pre-actions">
        {foldable.length > 0 && (
          <button
            type="button"
            className="copy-pre-btn"
            onClick={toggleAll}
            title={allCollapsed ? 'Expand all' : 'Collapse all'}
            aria-label={allCollapsed ? 'Expand all' : 'Collapse all'}
          >
            <svg
              viewBox="0 0 24 24"
              width="14"
              height="14"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
              strokeLinecap="round"
              strokeLinejoin="round"
              aria-hidden="true"
            >
              {allCollapsed ? (
                <>
                  <path d="m7 15 5 5 5-5" />
                  <path d="m7 9 5-5 5 5" />
                </>
              ) : (
                <>
                  <path d="m7 20 5-5 5 5" />
                  <path d="m7 4 5 5 5-5" />
                </>
              )}
            </svg>
          </button>
        )}
        {text && (
          <button
            type="button"
            className={`copy-pre-btn ${copied ? 'copied' : ''}`}
            onClick={() => void handleCopy()}
            title={copied ? 'Copied' : 'Copy'}
            aria-label={copied ? 'Copied' : 'Copy'}
          >
            <CopyIcon copied={copied} size={14} />
          </button>
        )}
      </div>
    </div>
  );
}

function fullTime(iso?: string): string {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const base = d.toLocaleString('en-GB', { hour12: false });
  return `${base}.${String(d.getMilliseconds()).padStart(3, '0')}`;
}

function statusLabel(entry: HistoryEntry): string {
  if (entry.ok) return 'ok';
  if (entry.status === 'timeout') return 'timeout';
  if (entry.status === 'canceled') return 'canceled';
  if (entry.status === 'send_failed') return 'send failed';
  if (entry.status === 'disconnected') return 'disconnected';
  if (entry.status === 'error' && entry.error_code) {
    return `error ${entry.error_code}`;
  }
  return entry.status || 'failed';
}

function statusPillClass(entry: HistoryEntry): string {
  if (entry.ok) return 'ok';
  if (entry.status === 'timeout' || entry.status === 'canceled') return 'warn';
  return 'err';
}

function logLineClass(line: string): string {
  const m = /\s(DEBUG|INFO|WARN|ERROR)\s/.exec(line);
  return m ? `level-${m[1].toLowerCase()}` : '';
}


function TLSFields({
  value,
  onChange,
}: {
  value: TLSConfig;
  onChange: (patch: Partial<TLSConfig>) => void;
}) {
  return (
    <>
      <label className="field">
        <span>Certificate file</span>
        <input
          className="text-input mono"
          value={value.cert_file}
          onChange={(e) => onChange({ cert_file: e.target.value })}
          placeholder="certs/server.crt"
          spellCheck={false}
        />
      </label>
      <label className="field">
        <span>Private key file</span>
        <input
          className="text-input mono"
          value={value.key_file}
          onChange={(e) => onChange({ key_file: e.target.value })}
          placeholder="certs/server.key"
          spellCheck={false}
        />
      </label>
      <label className="field">
        <span>Client CA file (mTLS)</span>
        <input
          className="text-input mono"
          value={value.client_ca_file}
          onChange={(e) => onChange({ client_ca_file: e.target.value })}
          placeholder="certs/client-ca.crt"
          spellCheck={false}
        />
      </label>
      <label className="field">
        <span>Require client certificate</span>
        <span className="checkbox-row">
          <input
            type="checkbox"
            checked={value.require_client_cert}
            onChange={(e) => onChange({ require_client_cert: e.target.checked })}
          />
          {value.require_client_cert ? 'mTLS enabled' : 'Server certificate only'}
        </span>
      </label>
      <label className="field">
        <span>Minimum TLS version</span>
        <select
          className="text-input"
          value={value.min_version || '1.2'}
          onChange={(e) => onChange({ min_version: e.target.value })}
        >
          <option value="1.2">TLS 1.2</option>
          <option value="1.3">TLS 1.3</option>
        </select>
      </label>
    </>
  );
}

export default function App() {
  const [status, setStatus] = useState<StatusInfo | null>(null);
  const [view, setView] = useState<View>('device');
  const [infoOpen, setInfoOpen] = useState(false);
  const [controllerCopied, setControllerCopied] = useState(false);
  const [devices, setDevices] = useState<Device[]>([]);
  const [selectedKey, setSelectedKey] = useState<string | null>(null);
  const [history, setHistory] = useState<HistoryEntry[]>([]);
  const [trace, setTrace] = useState<TraceEntry[]>([]);
  const [recordDir, setRecordDir] = useState<'all' | 'in' | 'out'>('all');
  const [recordTypeFilter, setRecordTypeFilter] = useState('all');
  const [messageTypeFilter, setMessageTypeFilter] = useState('all');
  const [logs, setLogs] = useState<string[]>([]);
  const [logPath, setLogPath] = useState('');
  const [expandedHistoryId, setExpandedHistoryId] = useState<string | null>(null);
  const [expandedTraceId, setExpandedTraceId] = useState<number | null>(null);
  const [op, setOp] = useState<Op>('get');
  const [argsText, setArgsText] = useState<string>(TEMPLATES.get);
  const [sending, setSending] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [result, setResult] = useState<HistoryEntry | null>(null);
  const [resultTab, setResultTab] = useState<'response' | 'request'>('response');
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
  const [requestTemplates, setRequestTemplates] = useState<RequestTemplate[]>([]);
  const [tplName, setTplName] = useState('');
  const [tplOp, setTplOp] = useState<Op>('get');
  const [tplArgs, setTplArgs] = useState(templateFor('get'));
  const [editingTplId, setEditingTplId] = useState<string | null>(null);
  const [tplEditorOpen, setTplEditorOpen] = useState(false);
  const [tplTypeFilter, setTplTypeFilter] = useState<'all' | Op>('all');
  const [deletingTpl, setDeletingTpl] = useState<RequestTemplate | null>(null);
  const [deletingTplBusy, setDeletingTplBusy] = useState(false);
  const [tplMsg, setTplMsg] = useState<Msg | null>(null);
  const [savingTpl, setSavingTpl] = useState(false);
  const [templateMenuOpen, setTemplateMenuOpen] = useState(false);
  const [saveTplStep, setSaveTplStep] = useState(false);
  const [saveTplName, setSaveTplName] = useState('');
  const [saveTplMsg, setSaveTplMsg] = useState<Msg | null>(null);
  const [savingSendTpl, setSavingSendTpl] = useState(false);
  const [templateNotice, setTemplateNotice] = useState('');
  const templateMenuRef = useRef<HTMLDivElement | null>(null);
  const selectedKeyRef = useRef<string | null>(null);
  const templateKeyRef = useRef<string>('');
  const argsDraftRef = useRef<Partial<Record<Op, string>>>({});

  selectedKeyRef.current = selectedKey;

  const refreshStatus = useCallback(async () => {
    try {
      const s = await api<StatusInfo>('/api/status');
      setStatus(s);
      setIdentityInput((prev) => prev || s.controller_id);
    } catch (e) {
      setFormError((e as Error).message);
    }
  }, []);

  const refreshDevices = useCallback(async () => {
    try {
      const data = await api<{ devices: Device[] }>('/api/devices');
      const list = data.devices || [];
      setDevices(list);
      const current = selectedKeyRef.current;
      if (!current || !list.some((d) => deviceKey(d) === current)) {
        const firstOnline =
          list.find((d) => d.mtp_conn_status) ??
          list.find((d) => d.long_conn_status) ??
          list[0];
        setSelectedKey(firstOnline ? deviceKey(firstOnline) : null);
      }
    } catch (e) {
      setFormError((e as Error).message);
    }
  }, []);

  const refreshHistory = useCallback(async () => {
    try {
      const data = await api<{ history: HistoryEntry[] }>('/api/history?limit=500');
      setHistory(data.history || []);
    } catch {
      // ignore transient refresh errors
    }
  }, []);

  const refreshTrace = useCallback(async () => {
    try {
      const data = await api<{ trace: TraceEntry[] }>('/api/trace?limit=2000');
      setTrace(data.trace || []);
    } catch {
      // ignore transient refresh errors
    }
  }, []);

  const refreshLogs = useCallback(async () => {
    try {
      const data = await api<{ path: string; lines: string[] }>('/api/logs?limit=300');
      setLogs(data.lines || []);
      setLogPath(data.path || '');
    } catch {
      // ignore transient refresh errors
    }
  }, []);

  const refreshTemplates = useCallback(async () => {
    try {
      const data = await api<{ templates: RequestTemplate[] }>('/api/request-templates');
      setRequestTemplates(data.templates || []);
    } catch {
      // ignore transient refresh errors
    }
  }, []);

  useEffect(() => {
    void refreshStatus();
    void refreshDevices();
    void refreshHistory();
    void refreshTemplates();
    const timer = window.setInterval(() => {
      void refreshDevices();
      void refreshHistory();
    }, 2000);
    return () => window.clearInterval(timer);
  }, [refreshDevices, refreshHistory, refreshStatus, refreshTemplates]);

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

  useEffect(() => {
    if (!tplEditorOpen && !deletingTpl) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      if (tplEditorOpen) setTplEditorOpen(false);
      if (deletingTpl && !deletingTplBusy) setDeletingTpl(null);
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, [tplEditorOpen, deletingTpl, deletingTplBusy]);

  useEffect(() => {
    if (view !== 'trace') return;
    void refreshTrace();
    const timer = window.setInterval(() => void refreshTrace(), 1500);
    return () => window.clearInterval(timer);
  }, [view, refreshTrace]);

  useEffect(() => {
    if (view !== 'logs') return;
    void refreshLogs();
    const timer = window.setInterval(() => void refreshLogs(), 2000);
    return () => window.clearInterval(timer);
  }, [view, refreshLogs]);

  useEffect(() => {
    if (view !== 'templates') return;
    setTplMsg(null);
    void refreshTemplates();
  }, [view, refreshTemplates]);

  useEffect(() => {
    if (view !== 'settings') return;
    setIdentityMsg(null);
    setWsMsg(null);
    setWssMsg(null);
    setMqttMsg(null);
    setMqttsMsg(null);
    void api<{ endpoint_id: string }>('/api/identity')
      .then((r) => setIdentityInput(r.endpoint_id))
      .catch((e) => setIdentityMsg({ kind: 'error', text: (e as Error).message }));
    void api<AppConfig>('/api/config')
      .then((c) => {
        setWsForm(c.server.transports.ws);
        setWssForm(c.server.transports.wss);
        setMqttForm(c.server.transports.mqtt);
        setMqttsForm(c.server.transports.mqtts);
      })
      .catch((e) => setWsMsg({ kind: 'error', text: (e as Error).message }));
  }, [view]);

  const selected = devices.find((d) => deviceKey(d) === selectedKey) ?? null;
  const selectedVersion = selected?.version ?? '';

  useEffect(() => {
    const key = `${selectedKey ?? ''}|${selectedVersion}`;
    if (templateKeyRef.current === key) return;
    templateKeyRef.current = key;
    argsDraftRef.current = {};
    setArgsText(templateFor(op, selectedVersion));
    // op is read only when the device or its declared version changes;
    // chooseOp applies the version-aware template directly.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedKey, selectedVersion]);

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
      const entry = await api<HistoryEntry>(`/api/devices/${encodeURIComponent(selected.endpoint_id)}/requests`, {
        method: 'POST',
        body: JSON.stringify({ mtp_type: selected.conn_type, op, args, timeout_ms: 10000 }),
      });
      setResult(entry);
      setResultTab('response');
      void refreshHistory();
      void refreshDevices();
      void refreshTrace();
    } catch (e) {
      setFormError((e as Error).message);
    } finally {
      setSending(false);
    }
  };

  const saveIdentity = async () => {
    setSavingIdentity(true);
    setIdentityMsg(null);
    try {
      const r = await api<{ ok: boolean; endpoint_id: string; restart_required: boolean }>('/api/identity', {
        method: 'PUT',
        body: JSON.stringify({ endpoint_id: identityInput }),
      });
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
      const r = await api<{ ok: boolean; restart_required: boolean; ws: WSConfig }>('/api/config/transports/ws', {
        method: 'PUT',
        body: JSON.stringify({
          ...wsForm,
          listen: wsForm.listen.trim(),
          path: wsForm.path.trim(),
          ping_interval_seconds: Number(wsForm.ping_interval_seconds),
          pong_timeout_seconds: Number(wsForm.pong_timeout_seconds),
        }),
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
      const r = await api<{ ok: boolean; restart_required: boolean; mqtt: MQTTConfig }>('/api/config/transports/mqtt', {
        method: 'PUT',
        body: JSON.stringify({
          ...mqttForm,
          listen: mqttForm.listen.trim(),
          keepalive_seconds: Number(mqttForm.keepalive_seconds),
        }),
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
      const r = await api<{ ok: boolean; restart_required: boolean; wss: WSSConfig }>('/api/config/transports/wss', {
        method: 'PUT',
        body: JSON.stringify({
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
        }),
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
      const r = await api<{ ok: boolean; restart_required: boolean; mqtts: MQTTSConfig }>('/api/config/transports/mqtts', {
        method: 'PUT',
        body: JSON.stringify({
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
        }),
      });
      setMqttsForm(r.mqtts);
      setMqttsMsg({ kind: 'ok', text: 'Saved to config.yaml. Restart uspdesk to apply.' });
    } catch (e) {
      setMqttsMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setSavingMQTTS(false);
    }
  };

  const applyRequestTemplate = (id: string) => {
    const tpl = requestTemplates.find((t) => t.id === id);
    if (!tpl) return;
    setOp(tpl.op);
    argsDraftRef.current[tpl.op] = tpl.args;
    setArgsText(tpl.args);
    setFormError(null);
  };

  const resetTemplateEditor = () => {
    setEditingTplId(null);
    setTplName('');
    setTplOp('get');
    setTplArgs(templateFor('get'));
  };

  const closeTemplateEditor = () => {
    setTplEditorOpen(false);
    resetTemplateEditor();
  };

  const openNewTemplateEditor = () => {
    resetTemplateEditor();
    setTplMsg(null);
    setTplEditorOpen(true);
  };

  const editRequestTemplate = (tpl: RequestTemplate) => {
    setEditingTplId(tpl.id);
    setTplName(tpl.name);
    setTplOp(tpl.op);
    setTplArgs(tpl.args);
    setTplMsg(null);
    setTplEditorOpen(true);
  };

  const changeTemplateOp = (next: Op) => {
    setTplOp(next);
    if (!editingTplId) setTplArgs(templateFor(next));
  };

  const saveTemplateEditor = async () => {
    setSavingTpl(true);
    setTplMsg(null);
    try {
      const payload = JSON.stringify({ name: tplName, op: tplOp, args: tplArgs });
      const updated = Boolean(editingTplId);
      if (editingTplId) {
        await api<{ template: RequestTemplate }>(`/api/request-templates/${encodeURIComponent(editingTplId)}`, {
          method: 'PUT',
          body: payload,
        });
      } else {
        await api<{ template: RequestTemplate }>('/api/request-templates', {
          method: 'POST',
          body: payload,
        });
      }
      await refreshTemplates();
      closeTemplateEditor();
      setTplMsg({ kind: 'ok', text: updated ? 'Template updated.' : 'Template saved.' });
    } catch (e) {
      setTplMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setSavingTpl(false);
    }
  };

  const deleteRequestTemplate = async (tpl: RequestTemplate) => {
    setDeletingTplBusy(true);
    setTplMsg(null);
    try {
      await api<{ ok: boolean }>(`/api/request-templates/${encodeURIComponent(tpl.id)}`, { method: 'DELETE' });
      await refreshTemplates();
      if (editingTplId === tpl.id) closeTemplateEditor();
      setDeletingTpl(null);
      setTplMsg({ kind: 'ok', text: 'Template deleted.' });
    } catch (e) {
      setDeletingTpl(null);
      setTplMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setDeletingTplBusy(false);
    }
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
      const r = await api<{ template: RequestTemplate }>('/api/request-templates', {
        method: 'POST',
        body: JSON.stringify({ name, op, args: argsText }),
      });
      setRequestTemplates((prev) => [...prev, r.template]);
      closeSendTemplateMenu();
      setTemplateNotice(`Saved template "${r.template.name}"`);
    } catch (e) {
      setSaveTplMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setSavingSendTpl(false);
    }
  };

  const templatesForOp = requestTemplates.filter((t) => t.op === op);
  const templateOpOptions = OPS.filter((o) => o.value !== 'get_supported_protocol');
  const filteredTemplates =
    tplTypeFilter === 'all' ? requestTemplates : requestTemplates.filter((t) => t.op === tplTypeFilter);
  const onlineCount = devices.filter((d) => d.mtp_conn_status).length;
  const findTransport = (type: string, secure: boolean) =>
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
  const responseBody =
    result?.response_json && result.response_json.trim() !== ''
      ? result.response_json
      : result
        ? result.error_msg || '(no response body)'
        : '';

  const navItems: { key: View; label: string; meta?: string }[] = [
    { key: 'device', label: 'Device Debug', meta: `${onlineCount}/${devices.length}` },
    { key: 'history', label: 'Requests', meta: history.length ? String(history.length) : undefined },
    { key: 'templates', label: 'Request Templates', meta: requestTemplates.length ? String(requestTemplates.length) : undefined },
    { key: 'trace', label: 'Records', meta: trace.length ? String(trace.length) : undefined },
    { key: 'logs', label: 'Logs' },
    { key: 'settings', label: 'Settings' },
  ];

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

  const copyControllerID = async () => {
    const value = status?.controller_id;
    if (!value) return;
    if (!(await copyToClipboard(value))) return;
    setControllerCopied(true);
    window.setTimeout(() => setControllerCopied(false), 1500);
  };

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
                className={`controller-copy ${controllerCopied ? 'copied' : ''}`}
                onClick={copyControllerID}
                disabled={!status?.controller_id}
                title={controllerCopied ? 'Copied' : 'Copy Controller EID'}
                aria-label="Copy Controller EID"
              >
                <CopyIcon copied={controllerCopied} />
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
                Waiting for the built-in Mock Agent to connect over WebSocket or MQTT, or configure the Agent to reach
                the WebSocket URL or MQTT broker (click Controller EID at the top right).
              </p>
            </div>
          ) : (
            <div className="device-list">
              {devices.map((d) => (
                <button
                  key={deviceKey(d)}
                  className={`device-card ${view === 'device' && deviceKey(d) === selectedKey ? 'selected' : ''} ${
                    d.mtp_conn_status ? '' : 'offline'
                  }`}
                  onClick={() => {
                    setSelectedKey(deviceKey(d));
                    setView('device');
                  }}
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

          <div className="sidebar-footer">uspdesk {status?.version ?? ''}</div>
        </aside>

        <main className="main">
          {view === 'device' &&
            (!selected ? (
              <div className="card placeholder">
                <h2>Waiting for a device</h2>
                <p>Once a device connects, select an operation, fill in the arguments and send a USP request.</p>
              </div>
            ) : (
              <div className="workspace">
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
                      Sent over <code>no_session_context</code> via <code>{connLabel(selected.conn_type, selected.secure)}</code> to{' '}
                      <code>{selected.endpoint_id}</code>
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
            ))}

          {view === 'trace' && (
            <section className="card page-card">
              <div className="card-head">
                <div>
                  <h3>Records</h3>
                  <span className="muted-note">
                    All inbound and outbound USP Records (including invalid or ignored records), last 2000 in memory;
                    click a row to expand the full content
                  </span>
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
          )}

          {view === 'logs' && (
            <section className="card page-card">
              <div className="card-head">
                <div>
                  <h3>Logs</h3>
                  <span className="muted-note">
                    {logPath ? (
                      <>
                        Reading <code>{logPath}</code>
                      </>
                    ) : (
                      'Reading logs/uspdesk.log'
                    )}
                    , last 300 lines, auto-refresh about every 2 seconds
                  </span>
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
          )}

          {view === 'history' && (
            <section className="card page-card">
              <div className="card-head">
                <div>
                  <h3>Request History</h3>
                  <span className="muted-note">
                    Requests sent from the page or Curl and their results, last 500 in memory; click an entry to expand
                    the request and result
                  </span>
                </div>
                <button className="btn ghost small" onClick={() => void refreshHistory()}>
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
          )}

          {view === 'templates' && (
            <div className="workspace templates-page">
              {!tplEditorOpen && tplMsg && <div className={`inline-msg ${tplMsg.kind}`}>{tplMsg.text}</div>}

              <section className="card page-card">
                <div className="card-head">
                  <div>
                    <h3>Request Templates</h3>
                    <span className="muted-note">
                      Saved request operations and argument JSON in <code>request_templates.json</code>; load them from
                      Device Debug
                    </span>
                  </div>
                  <div className="head-actions">
                    <div className="segmented" role="tablist" aria-label="Filter templates by type">
                      <button
                        className={tplTypeFilter === 'all' ? 'active' : ''}
                        onClick={() => setTplTypeFilter('all')}
                      >
                        All({requestTemplates.length})
                      </button>
                      {templateOpOptions.map((o) => (
                        <button
                          key={o.value}
                          className={tplTypeFilter === o.value ? 'active' : ''}
                          onClick={() => setTplTypeFilter(o.value)}
                        >
                          {o.label}({requestTemplates.filter((t) => t.op === o.value).length})
                        </button>
                      ))}
                    </div>
                    <button className="btn ghost small" onClick={() => void refreshTemplates()}>
                      Refresh
                    </button>
                    <button className="btn primary small" onClick={openNewTemplateEditor}>
                      + Add
                    </button>
                  </div>
                </div>
                {filteredTemplates.length === 0 ? (
                  <div className="empty-inline">
                    {requestTemplates.length === 0 ? 'No request templates yet.' : 'No templates of this type.'}
                  </div>
                ) : (
                  <div className="table-wrap">
                    <table className="data-table">
                      <thead>
                        <tr>
                          <th>Template Name</th>
                          <th>Type</th>
                          <th className="num">Actions</th>
                        </tr>
                      </thead>
                      <tbody>
                        {filteredTemplates.map((tpl) => (
                          <tr key={tpl.id}>
                            <td>{tpl.name}</td>
                            <td>
                              <code className="template-op">
                                {OPS.find((o) => o.value === tpl.op)?.label ?? tpl.op}
                              </code>
                            </td>
                            <td>
                              <div className="template-item-actions">
                                <button className="btn ghost small" onClick={() => editRequestTemplate(tpl)}>
                                  Edit
                                </button>
                                <button className="btn ghost small danger" onClick={() => setDeletingTpl(tpl)}>
                                  Delete
                                </button>
                              </div>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}
              </section>

              {tplEditorOpen && (
                <div
                  className="modal-backdrop"
                  onMouseDown={(e) => {
                    if (e.target === e.currentTarget && !savingTpl) closeTemplateEditor();
                  }}
                >
                  <div className="modal-card" role="dialog" aria-modal="true" aria-label="Request Template">
                    <div className="modal-head">
                      <h3>{editingTplId ? 'Edit Request Template' : 'New Request Template'}</h3>
                      <button
                        className="btn ghost small"
                        aria-label="Close"
                        onClick={closeTemplateEditor}
                        disabled={savingTpl}
                      >
                        ✕
                      </button>
                    </div>
                    <div className="template-editor-grid">
                      <label className="field">
                        <span>Template name</span>
                        <input
                          className="text-input"
                          autoFocus
                          value={tplName}
                          onChange={(e) => setTplName(e.target.value)}
                          placeholder="e.g. Read WiFi radio channels"
                          spellCheck={false}
                        />
                      </label>
                      <label className="field">
                        <span>Request type (op)</span>
                        <select
                          className="text-input"
                          value={tplOp}
                          onChange={(e) => changeTemplateOp(e.target.value as Op)}
                        >
                          {templateOpOptions.map((o) => (
                            <option key={o.value} value={o.value}>
                              {o.label}
                            </option>
                          ))}
                        </select>
                      </label>
                    </div>
                    <div className="template-args-head">
                      <span>Request arguments (JSON)</span>
                      <button
                        className="btn ghost small"
                        onClick={() => setTplArgs(templateFor(tplOp))}
                        disabled={savingTpl}
                      >
                        Reset template
                      </button>
                    </div>
                    <label className="field template-args-field">
                      <textarea
                        className="code-input"
                        value={tplArgs}
                        onChange={(e) => setTplArgs(e.target.value)}
                        spellCheck={false}
                        rows={12}
                      />
                    </label>
                    {tplMsg && <div className={`inline-msg ${tplMsg.kind}`}>{tplMsg.text}</div>}
                    <div className="ws-actions modal-actions">
                      <button className="btn ghost" onClick={closeTemplateEditor} disabled={savingTpl}>
                        Cancel
                      </button>
                      <button
                        className="btn primary"
                        disabled={savingTpl || !tplName.trim()}
                        onClick={() => void saveTemplateEditor()}
                      >
                        {savingTpl ? 'Saving...' : editingTplId ? 'Update Template' : 'Add Template'}
                      </button>
                    </div>
                  </div>
                </div>
              )}

              {deletingTpl && (
                <div
                  className="modal-backdrop"
                  onMouseDown={(e) => {
                    if (e.target === e.currentTarget && !deletingTplBusy) setDeletingTpl(null);
                  }}
                >
                  <div
                    className="modal-card modal-confirm"
                    role="alertdialog"
                    aria-modal="true"
                    aria-label="Delete Request Template"
                  >
                    <div className="modal-head">
                      <h3>Delete Request Template</h3>
                    </div>
                    <p className="confirm-text">
                      Delete template <strong>{deletingTpl.name}</strong>? This cannot be undone.
                    </p>
                    <div className="ws-actions modal-actions">
                      <button
                        className="btn ghost"
                        onClick={() => setDeletingTpl(null)}
                        disabled={deletingTplBusy}
                      >
                        Cancel
                      </button>
                      <button
                        className="btn danger-solid"
                        onClick={() => void deleteRequestTemplate(deletingTpl)}
                        disabled={deletingTplBusy}
                      >
                        {deletingTplBusy ? 'Deleting...' : 'Delete'}
                      </button>
                    </div>
                  </div>
                </div>
              )}
            </div>
          )}

          {view === 'settings' && (
            <div className="workspace settings-page">
              <div className="page-title">
                <h2>Settings</h2>
                <p>Changes are written to the data directory and take effect after restarting uspdesk.</p>
              </div>

              <section className="card settings-card">
                <h3>Controller Endpoint ID</h3>
                <p className="settings-desc">
                  Saved to <code>config.yaml</code> and applied after <strong>restarting uspdesk</strong>. Empty values
                  are auto-generated on startup. Must follow TR-369 2.2 (for example <code>uuid::...</code> or{' '}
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
                  Saved to <code>config.yaml</code> and applied after <strong>restarting uspdesk</strong>; Agent
                  access URLs and ports change after restart.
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
                  WebSocket over TLS with the same USP subprotocol and session policy. Saved to <code>config.yaml</code>{' '}
                  and applied after <strong>restarting uspdesk</strong>.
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
                  Runs the embedded MQTT v5 broker and the controller MQTT client. Saved to <code>config.yaml</code>{' '}
                  and applied after <strong>restarting uspdesk</strong>; Agent broker endpoints and topics change
                  after restart.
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
          )}
        </main>
      </div>
    </div>
  );
}
