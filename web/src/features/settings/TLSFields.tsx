import type { TLSConfig } from './types';

export function TLSFields({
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
