import { useEffect, useMemo, useState } from 'react';
import { CopyIcon } from './CopyIcon';
import { useCopyFeedback } from '../hooks/useCopyFeedback';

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
                … {entries.length}{' '}
                {isArray ? (entries.length === 1 ? 'item' : 'items') : entries.length === 1 ? 'key' : 'keys'}{' '}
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

export function CopyablePre({
  text,
  placeholder = '(empty)',
  className = '',
}: {
  text: string;
  placeholder?: string;
  className?: string;
}) {
  const { copied, copy } = useCopyFeedback();
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set());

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
            onClick={() => void copy(text)}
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
