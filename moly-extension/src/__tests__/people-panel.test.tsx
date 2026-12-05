import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { createRoot, Root } from 'react-dom/client';
import { act } from 'react-dom/test-utils';
import fs from 'node:fs';
import path from 'node:path';

const auth = { session: { sessionId: 'tok' } }; // one object: a new one on every render would reload the list for ever
vi.mock('@/hooks/useAuth', () => ({ useAuth: () => auth }));
vi.mock('@/api/backendManager', () => ({ getBackendManager: () => ({ getBackendUrl: () => 'http://x' }) }));

import { PeoplePanel } from '@/sidebar/components/PeoplePanel';

(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

const dana = {
  id: 1, name: 'Dana',
  roles: [{ id: 11, role: 'manager', of: 'you', former: false }],
  traits: [{ id: 21, text: 'strict about deadlines', evidence: 'strict about deadlines' }],
  facts: [{ id: 31, text: 'wants reports on Mondays', evidence: 'reports on Mondays' }],
  matters: [{ conversationId: 'c1', date: '2026-12-04', said: 'I need to ask my manager Dana for Friday off' }],
};

type Call = { method: string; url: string; body?: any; auth?: string };
let calls: Call[];
let people: any[];
let failNext: number | null;
let root: Root;
let host: HTMLElement;

function installFetch() {
  calls = [];
  vi.stubGlobal('fetch', vi.fn(async (url: string, init: any = {}) => {
    calls.push({ method: init.method, url: url.replace('http://x', ''), body: init.body ? JSON.parse(init.body) : undefined, auth: init.headers?.Authorization });
    if (init.method !== 'GET' && failNext) {
      const status = failNext; failNext = null;
      return new Response('{}', { status });
    }
    if (init.method === 'GET') return new Response(JSON.stringify({ people }), { status: 200 });
    return new Response('{}', { status: 200 });
  }));
}

async function render() {
  host = document.createElement('div');
  document.body.appendChild(host);
  root = createRoot(host);
  await act(async () => { root.render(<PeoplePanel />); });
}
const click = async (el: Element | null) => { expect(el).toBeTruthy(); await act(async () => { (el as HTMLElement).click(); }); };
const byLabel = (label: string, within: ParentNode = host) => within.querySelector(`[aria-label="${label}"]`);
const card = () => host.querySelector('section.people-card') as HTMLElement;
async function typeInto(input: HTMLInputElement, value: string) {
  const set = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')!.set!;
  await act(async () => { set.call(input, value); input.dispatchEvent(new Event('input', { bubbles: true })); });
}

beforeEach(() => { people = [structuredClone(dana)]; failNext = null; installFetch(); });
afterEach(() => { act(() => root.unmount()); host.remove(); vi.unstubAllGlobals(); });

describe('People panel', () => {
  it('shows each person with role, traits, facts (with the user\'s words) and earlier matters, and asks with the token', async () => {
    await render();
    expect(calls[0]).toMatchObject({ method: 'GET', url: '/api/people', auth: 'Bearer tok' });
    const text = card().textContent!;
    for (const s of ['Dana', 'Your manager', 'strict about deadlines', 'wants reports on Mondays', 'You said: reports on Mondays', '2026-12-04: you said "I need to ask my manager Dana for Friday off"']) {
      expect(text).toContain(s);
    }
  });

  it('shows an empty state when nobody is remembered', async () => {
    people = [];
    await render();
    expect(host.textContent).toContain('No people yet');
    expect(host.querySelector('section')).toBeNull();
  });

  it('shows an error line when the list cannot be read', async () => {
    installFetch();
    (fetch as any).mockImplementationOnce(async () => new Response('{}', { status: 500 }));
    await render();
    expect(host.querySelector('[role="alert"]')?.textContent).toContain('Could not load the people');
    expect(host.textContent).not.toContain('No people yet'); // a failed read is not an empty memory
  });

  it('deleting a person takes two clicks: the first only asks', async () => {
    await render();
    await click(byLabel('Forget this person'));
    expect(calls.filter((c) => c.method === 'DELETE')).toHaveLength(0);
    expect(byLabel('Confirm delete')).toBeTruthy();
    people = [];
    await click(byLabel('Confirm delete'));
    expect(calls.filter((c) => c.method === 'DELETE')).toEqual([expect.objectContaining({ url: '/api/people/1', auth: 'Bearer tok' })]);
    expect(host.textContent).toContain('No people yet'); // the list was read again
  });

  it('cancel leaves everything as it was', async () => {
    await render();
    await click(byLabel('Forget this person'));
    await click(byLabel('Cancel'));
    expect(calls.filter((c) => c.method === 'DELETE')).toHaveLength(0);
    expect(byLabel('Forget this person')).toBeTruthy();
  });

  it('deletes one entry by its kind and ids, also after two clicks', async () => {
    await render();
    const fact = [...host.querySelectorAll('.people-section')].find((s) => s.textContent!.includes('What I know'))!;
    await click(byLabel('Delete', fact));
    expect(calls.filter((c) => c.method === 'DELETE')).toHaveLength(0);
    await click(byLabel('Confirm delete', fact));
    expect(calls.find((c) => c.method === 'DELETE')!.url).toBe('/api/people/1/fact/31');
  });

  it('renames a person with PUT {name}', async () => {
    await render();
    await click(byLabel('Rename'));
    await typeInto(byLabel('Name') as HTMLInputElement, 'Danae');
    await click(byLabel('Save'));
    expect(calls.find((c) => c.method === 'PUT')).toMatchObject({ url: '/api/people/1', body: { name: 'Danae' } });
  });

  it('edits a trait, a fact and a role with PUT {text}', async () => {
    await render();
    const sections = [...host.querySelectorAll('.people-section')] as HTMLElement[];
    for (const [title, kind, id] of [['What they are like', 'trait', 21], ['What I know', 'fact', 31], ['Who they are', 'role', 11]] as const) {
      const s = sections.find((x) => x.textContent!.includes(title))!;
      await click(byLabel('Edit', s));
      await typeInto(byLabel('Text', s) as HTMLInputElement, 'new ' + kind);
      await click(byLabel('Save', s));
      expect(calls.filter((c) => c.method === 'PUT').pop()).toMatchObject({ url: `/api/people/1/${kind}/${id}`, body: { text: 'new ' + kind } });
    }
  });

  it('does not send an empty text and says so', async () => {
    await render();
    await click(byLabel('Rename'));
    await typeInto(byLabel('Name') as HTMLInputElement, '   ');
    await click(byLabel('Save'));
    expect(calls.filter((c) => c.method === 'PUT')).toHaveLength(0);
    expect(host.querySelector('[role="alert"]')?.textContent).toContain('Write something first');
  });

  it('limits the text length in the box', async () => {
    await render();
    await click(byLabel('Rename'));
    expect((byLabel('Name') as HTMLInputElement).maxLength).toBe(80);
  });

  it('shows the server\'s refusal as an error line and leaves the edit open', async () => {
    await render();
    await click(byLabel('Rename'));
    await typeInto(byLabel('Name') as HTMLInputElement, 'Other');
    failNext = 400;
    await click(byLabel('Save'));
    expect(host.querySelector('[role="alert"]')?.textContent).toContain('already belongs to another person');
    expect(byLabel('Name')).toBeTruthy();
  });

  it('says so when a delete fails and keeps the person', async () => {
    await render();
    await click(byLabel('Forget this person'));
    failNext = 500;
    await click(byLabel('Confirm delete'));
    expect(host.querySelector('[role="alert"]')?.textContent).toContain('Could not delete');
    expect(card().textContent).toContain('Dana');
  });
});

describe('People panel in the chat window', () => {
  const read = (f: string) => fs.readFileSync(path.resolve(__dirname, '../sidebar/components', f), 'utf8');
  it('has a People button beside History and Pending insights, and only one panel at a time', () => {
    const src = read('ChatInterface.tsx');
    expect(src).toContain('aria-label="People"');
    expect(src).toContain('<PeoplePanel />');
    expect(src).toMatch(/setShowPeople\(!showPeople\); setShowHistory\(false\); setShowReflections\(false\)/);
    expect(src).toMatch(/setShowHistory\(!showHistory\); setShowReflections\(false\); setShowPeople\(false\)/);
    expect(src).toMatch(/setShowReflections\(!showReflections\); setShowHistory\(false\); setShowPeople\(false\)/);
  });
  it('uses no inline styles (the phone\'s content policy)', () => {
    expect(read('PeoplePanel.tsx')).not.toMatch(/style=\{|style="/);
  });
});
