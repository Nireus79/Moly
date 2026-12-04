import React, { useCallback, useEffect, useState } from 'react';
import { useAuth } from '@/hooks/useAuth';
import { getBackendManager } from '@/api/backendManager';
import { Icon } from '@/components/Icon';
import './people-panel.css';

// What Moly remembers about the people the user named: to see, correct and forget. The server holds the truth; after every change the list is read again.

interface Role { id: number; role: string; of: string; former: boolean }
interface Entry { id: number; text: string; evidence?: string }
interface Matter { conversationId: string; date: string; said: string }
interface Person { id: number; name: string; roles: Role[]; traits: Entry[]; facts: Entry[]; matters: Matter[] }

type Kind = 'trait' | 'fact' | 'role';

const MAX_TEXT = 300;
const MAX_NAME = 80;

// "Your manager", "Your former colleague", "Mira's father".
const roleText = (r: Role) => `${r.of === 'you' ? 'Your' : r.of + "'s"} ${r.former ? 'former ' : ''}${r.role}`;

export const PeoplePanel: React.FC = () => {
  const { session } = useAuth();
  const [people, setPeople] = useState<Person[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [confirmKey, setConfirmKey] = useState<string | null>(null); // the delete that waits for its second click
  const [editKey, setEditKey] = useState<string | null>(null);
  const [draft, setDraft] = useState('');

  const call = useCallback(async (method: string, path: string, body?: unknown): Promise<Response> => {
    const apiBase = getBackendManager().getBackendUrl();
    return fetch(`${apiBase}${path}`, {
      method,
      headers: {
        Authorization: `Bearer ${session?.sessionId}`,
        ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
  }, [session]);

  const load = useCallback(async () => {
    if (!session) return;
    try {
      const res = await call('GET', '/api/people');
      if (res.status === 401) { setError('Session expired'); return; }
      if (!res.ok) throw new Error('Could not load the people');
      const data = await res.json();
      setPeople(Array.isArray(data.people) ? data.people : []);
      setError(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not load the people');
    } finally {
      setLoading(false);
    }
  }, [session, call]);

  useEffect(() => { load(); }, [load]);

  const change = async (method: string, path: string, body: unknown, failure: string, refused = 'That text cannot be saved') => {
    setBusy(true);
    try {
      const res = await call(method, path, body);
      if (res.status === 400) throw new Error(refused);
      if (res.status === 404) throw new Error('That is already gone');
      if (!res.ok) throw new Error(failure);
      setEditKey(null);
      setConfirmKey(null);
      await load();
    } catch (err) {
      setError(err instanceof Error ? err.message : failure);
      setConfirmKey(null);
    } finally {
      setBusy(false);
    }
  };

  const pathOf = (p: Person, kind?: Kind, id?: number) => (kind ? `/api/people/${p.id}/${kind}/${id}` : `/api/people/${p.id}`);

  // Delete asks twice: the first click arms it, the second does it.
  const onDelete = (key: string, path: string, failure: string) => {
    if (confirmKey !== key) { setConfirmKey(key); return; }
    change('DELETE', path, undefined, failure);
  };

  const startEdit = (key: string, text: string) => { setEditKey(key); setDraft(text); setConfirmKey(null); };
  const save = (path: string, field: 'name' | 'text') => {
    const text = draft.trim();
    if (!text) { setError('Write something first'); return; }
    change('PUT', path, { [field]: text }, 'Could not save',
      field === 'name' ? 'That name is empty, too long, or already belongs to another person' : 'That text cannot be saved');
  };

  const deleteControl = (key: string, path: string, label: string) =>
    confirmKey === key ? (
      <>
        <button className="people-btn people-btn-danger" disabled={busy} onClick={() => onDelete(key, path, 'Could not delete')} title="Confirm delete" aria-label="Confirm delete">
          <Icon name="check" />
        </button>
        <button className="people-btn" disabled={busy} onClick={() => setConfirmKey(null)} title="Cancel" aria-label="Cancel">
          <Icon name="close" />
        </button>
      </>
    ) : (
      <button className="people-btn" disabled={busy} onClick={() => onDelete(key, path, 'Could not delete')} title={label} aria-label={label}>
        <Icon name="trash" />
      </button>
    );

  const editor = (path: string, field: 'name' | 'text') => (
    <div className="people-edit">
      <input
        className="people-input"
        value={draft}
        maxLength={field === 'name' ? MAX_NAME : MAX_TEXT}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={(e) => { if (e.key === 'Enter') save(path, field); if (e.key === 'Escape') setEditKey(null); }}
        aria-label={field === 'name' ? 'Name' : 'Text'}
        autoFocus
      />
      <button className="people-btn" disabled={busy} onClick={() => save(path, field)} title="Save" aria-label="Save"><Icon name="check" /></button>
      <button className="people-btn" disabled={busy} onClick={() => setEditKey(null)} title="Cancel edit" aria-label="Cancel edit"><Icon name="close" /></button>
    </div>
  );

  const row = (p: Person, kind: Kind, id: number, text: string, shown: React.ReactNode, evidence?: string) => {
    const key = `${kind}:${p.id}:${id}`;
    return (
      <li key={key} className="people-row">
        {editKey === key ? editor(pathOf(p, kind, id), 'text') : (
          <>
            <div className="people-row-text">
              <span>{shown}</span>
              {evidence ? <span className="people-evidence">You said: {evidence}</span> : null}
            </div>
            <div className="people-row-actions">
              <button className="people-btn" disabled={busy} onClick={() => startEdit(key, text)} title="Edit" aria-label="Edit"><Icon name="edit" /></button>
              {deleteControl(key, pathOf(p, kind, id), 'Delete')}
            </div>
          </>
        )}
      </li>
    );
  };

  if (loading) {
    return (
      <div className="people-panel">
        <div className="people-loading"><Icon name="spinner" className="spin" /><p>Loading the people...</p></div>
      </div>
    );
  }

  return (
    <div className="people-panel">
      <div className="people-header">
        <h3>People</h3>
        <p className="people-subtitle">What I remember about the people you told me about. Correct it or make me forget.</p>
      </div>

      {error && (
        <div className="people-error" role="alert">
          <Icon name="alert" />
          <p>{error}</p>
        </div>
      )}

      {people.length === 0 ? (error ? null : (
        <div className="people-empty">
          <Icon name="users" className="empty-icon" />
          <p>No people yet</p>
          <p className="empty-subtitle">When you tell me about someone by name, they will appear here.</p>
        </div>
      )) : (
        <div className="people-list">
          {people.map((p) => {
            const nameKey = `name:${p.id}`;
            return (
              <section key={p.id} className="people-card" aria-label={p.name}>
                <div className="people-card-head">
                  {editKey === nameKey ? editor(pathOf(p), 'name') : (
                    <>
                      <h4>{p.name}</h4>
                      <div className="people-row-actions">
                        <button className="people-btn" disabled={busy} onClick={() => startEdit(nameKey, p.name)} title="Rename" aria-label="Rename"><Icon name="edit" /></button>
                        {deleteControl(`person:${p.id}`, pathOf(p), 'Forget this person')}
                      </div>
                    </>
                  )}
                </div>

                {p.roles.length > 0 && (
                  <div className="people-section">
                    <label>Who they are</label>
                    <ul>
                      {p.roles.map((r) =>
                        row(p, 'role', r.id, r.role, roleText(r)))}
                    </ul>
                  </div>
                )}
                {p.traits.length > 0 && (
                  <div className="people-section">
                    <label>What they are like</label>
                    <ul>{p.traits.map((t) => row(p, 'trait', t.id, t.text, t.text, t.evidence))}</ul>
                  </div>
                )}
                {p.facts.length > 0 && (
                  <div className="people-section">
                    <label>What I know</label>
                    <ul>{p.facts.map((f) => row(p, 'fact', f.id, f.text, f.text, f.evidence))}</ul>
                  </div>
                )}
                {p.matters.length > 0 && (
                  <div className="people-section">
                    <label>Earlier, in your words</label>
                    <ul>
                      {p.matters.map((m, i) => (
                        <li key={`${m.conversationId}:${i}`} className="people-row">
                          <div className="people-row-text"><span>{m.date}: you said {`"${m.said}"`}</span></div>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
              </section>
            );
          })}
        </div>
      )}
    </div>
  );
};
