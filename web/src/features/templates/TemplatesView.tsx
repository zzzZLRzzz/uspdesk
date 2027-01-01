import { useEffect, useState } from 'react';
import { OPS, TEMPLATE_OP_OPTIONS, templateFor } from '../../shared/ops';
import type { Op } from '../../shared/ops';
import type { Msg } from '../../shared/types';
import { createTemplate, deleteTemplate, updateTemplate } from './api';
import type { RequestTemplate } from './types';

export function TemplatesView({
  active,
  templates,
  onRefresh,
}: {
  active: boolean;
  templates: RequestTemplate[];
  onRefresh: () => Promise<void> | void;
}) {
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

  useEffect(() => {
    if (!active) return;
    setTplMsg(null);
    void onRefresh();
  }, [active, onRefresh]);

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
      const payload = { name: tplName, op: tplOp, args: tplArgs };
      const updated = Boolean(editingTplId);
      if (editingTplId) {
        await updateTemplate(editingTplId, payload);
      } else {
        await createTemplate(payload);
      }
      await onRefresh();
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
      await deleteTemplate(tpl.id);
      await onRefresh();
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

  const filteredTemplates = tplTypeFilter === 'all' ? templates : templates.filter((t) => t.op === tplTypeFilter);

  return (
    <div className="workspace templates-page" style={{ display: active ? undefined : 'none' }}>
      {!tplEditorOpen && tplMsg && <div className={`inline-msg ${tplMsg.kind}`}>{tplMsg.text}</div>}

      <section className="card page-card">
        <div className="card-head">
          <div>
            <h3>Request Templates</h3>
          </div>
          <div className="head-actions">
            <div className="segmented" role="tablist" aria-label="Filter templates by type">
              <button
                className={tplTypeFilter === 'all' ? 'active' : ''}
                onClick={() => setTplTypeFilter('all')}
              >
                All({templates.length})
              </button>
              {TEMPLATE_OP_OPTIONS.map((o) => (
                <button
                  key={o.value}
                  className={tplTypeFilter === o.value ? 'active' : ''}
                  onClick={() => setTplTypeFilter(o.value)}
                >
                  {o.label}({templates.filter((t) => t.op === o.value).length})
                </button>
              ))}
            </div>
            <button className="btn ghost small" onClick={() => void onRefresh()}>
              Refresh
            </button>
            <button className="btn primary small" onClick={openNewTemplateEditor}>
              + Add
            </button>
          </div>
        </div>
        {filteredTemplates.length === 0 ? (
          <div className="empty-inline">
            {templates.length === 0 ? 'No request templates yet.' : 'No templates of this type.'}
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
                  {TEMPLATE_OP_OPTIONS.map((o) => (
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
  );
}
