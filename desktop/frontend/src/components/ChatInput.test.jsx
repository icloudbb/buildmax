import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { ChatInput, ContextDonut } from './ChatInput';

afterEach(cleanup);

// ChatInput reaches for the Wails runtime on mount. There is none in a test, and
// the real module already degrades to a no-op — this only keeps that explicit.
vi.mock('../lib/wailsRuntime', () => ({
  EventsOn: () => () => {},
  EventsOff: () => {},
}));

// The project and app bindings ChatInput loads its status bar and palette from.
// Callers override the pieces a given test is about.
function makeApp(overrides = {}) {
  return {
    ListJobs: () => Promise.resolve([]),
    GetSlashModels: () => Promise.resolve({ models: [], current: '' }),
    GetSlashSkills: () => Promise.resolve({ skills: [] }),
    GetGitBranch: () => Promise.resolve(''),
    GetSlashCommands: () => Promise.resolve([]),
    ...overrides,
  };
}

function renderInput(props = {}) {
  const { app: appOverride, ...rest } = props;
  return render(
    <ChatInput
      onSend={() => {}}
      onCancel={() => {}}
      loading={false}
      error={null}
      onDismissError={() => {}}
      currentProject={{ id: 'p1' }}
      app={appOverride ?? makeApp()}
      approvalRequest={null}
      onRespond={() => {}}
      toolActivity=""
      runStatus={null}
      sessionId="s1"
      {...rest}
    />,
  );
}

function composer() {
  return screen.getByLabelText('Message');
}

function pressTab() {
  fireEvent(
    composer(),
    new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }),
  );
}

describe('ChatInput suggestion', () => {
  it('accepts the suggestion into the box rather than sending it', () => {
    const onSend = vi.fn();
    const onAcceptSuggestion = vi.fn();
    renderInput({ suggestion: 'yes, commit it', onSend, onAcceptSuggestion });

    expect(composer().placeholder).toBe('yes, commit it');
    pressTab();

    expect(composer().value).toBe('yes, commit it');
    expect(onAcceptSuggestion).toHaveBeenCalledOnce();
    // Accepting fills the box. Sending is still the user's keystroke.
    expect(onSend).not.toHaveBeenCalled();
  });

  it('sends the accepted suggestion on the next Enter', () => {
    const onSend = vi.fn();
    renderInput({ suggestion: 'yes, commit it', onSend, onAcceptSuggestion: () => {} });

    pressTab();
    fireEvent.keyDown(composer(), { key: 'Enter' });
    expect(onSend).toHaveBeenCalledWith('yes, commit it');
  });

  it('offers nothing when the turn produced no suggestion', () => {
    renderInput({ suggestion: '', onAcceptSuggestion: () => {} });
    pressTab();
    expect(composer().value).toBe('');
  });
});

describe('ChatInput command palette', () => {
  const commands = [
    { name: 'mcp', description: 'MCP servers', requires_session: false },
    { name: 'info', description: 'Session info', requires_session: true },
  ];

  it('gives the slash-command hint once, in the status bar', () => {
    const { container } = renderInput();
    const text = `${composer().placeholder}\n${container.textContent}`;
    expect(text.match(/\/ for commands/g)).toHaveLength(1);
    expect(composer().placeholder).toBe('Type a message… (Enter to send)');
  });

  it('lists commands and skills when "/" is typed', async () => {
    const app = makeApp({
      GetSlashCommands: () => Promise.resolve(commands),
      GetSlashSkills: () => Promise.resolve({ skills: [{ name: 'review', description: 'Review code' }] }),
    });
    renderInput({ app });
    fireEvent.change(composer(), { target: { value: '/' } });

    expect(await screen.findByText('/mcp')).toBeTruthy();
    expect(screen.getByText('/info')).toBeTruthy();
    // The skill is listed too, tagged so it is not mistaken for a command.
    expect(screen.getByText('/review')).toBeTruthy();
    expect(screen.getByText('skill')).toBeTruthy();
  });

  it('disables a session-scoped command until there is a session', async () => {
    const app = makeApp({ GetSlashCommands: () => Promise.resolve(commands) });
    renderInput({ app, sessionId: '' });
    fireEvent.change(composer(), { target: { value: '/info' } });

    const info = await screen.findByRole('option', { name: /info/ });
    expect(info.disabled).toBe(true);
  });

  it('dispatches a command on Enter instead of sending it', async () => {
    const onSend = vi.fn();
    const onCompacted = vi.fn();
    const CompactProjectSession = vi.fn(() => Promise.resolve({ summarized: 3, kept: 2 }));
    const app = makeApp({
      GetSlashCommands: () => Promise.resolve([
        { name: 'compact', description: 'Compact', requires_session: true },
      ]),
      CompactProjectSession,
    });
    renderInput({ app, onSend, onCompacted });

    fireEvent.change(composer(), { target: { value: '/compact' } });
    await screen.findByText('/compact');
    fireEvent.keyDown(composer(), { key: 'Enter' });

    await waitFor(() => expect(CompactProjectSession).toHaveBeenCalledWith('p1', 's1'));
    await waitFor(() => expect(onCompacted).toHaveBeenCalled());
    // A command is not a message.
    expect(onSend).not.toHaveBeenCalled();
  });

  it('still loads the model picker when the commands binding is absent', async () => {
    // A running app that has not regenerated its Wails bindings has no
    // GetSlashCommands; calling it must not take the model load down with it.
    const app = makeApp({
      GetSlashModels: () => Promise.resolve({ models: [{ name: 'gpt-4o' }], current: 'gpt-4o' }),
    });
    delete app.GetSlashCommands;
    renderInput({ app });

    expect(await screen.findByText('gpt-4o')).toBeTruthy();
  });

  it('sends a "/name" that is not a command as a normal message', async () => {
    const onSend = vi.fn();
    const app = makeApp({ GetSlashCommands: () => Promise.resolve(commands) });
    renderInput({ app, onSend });

    // A trailing space closes the palette, so Enter submits rather than picking.
    fireEvent.change(composer(), { target: { value: '/review ' } });
    fireEvent.keyDown(composer(), { key: 'Enter' });
    expect(onSend).toHaveBeenCalledWith('/review');
  });

  it('marks the switched-to model as active on the next open', async () => {
    // Regression: the picker used to read a per-entry is_current computed once at
    // load, so after a switch it still checked the originally-current model.
    const SetProjectModel = vi.fn(() => Promise.resolve());
    const app = makeApp({
      GetSlashModels: () => Promise.resolve({
        models: [{ name: 'gpt-4o' }, { name: 'claude' }],
        current: 'gpt-4o',
      }),
      SetProjectModel,
      GetRunStatus: () => Promise.resolve(null),
    });
    renderInput({ app });

    // Open the picker and switch to the second model.
    fireEvent.click(await screen.findByTitle('gpt-4o'));
    fireEvent.click(await screen.findByRole('menuitemradio', { name: /claude/ }));
    await waitFor(() => expect(SetProjectModel).toHaveBeenCalledWith('p1', 's1', 'claude'));

    // Reopen: the newly selected model is the checked one, not the first.
    fireEvent.click(await screen.findByTitle('claude'));
    const active = await screen.findByRole('menuitemradio', { name: /claude/ });
    expect(active.getAttribute('aria-checked')).toBe('true');
    expect(screen.getByRole('menuitemradio', { name: /gpt-4o/ }).getAttribute('aria-checked')).toBe('false');
  });

  it('opens the model menu from /model and returns focus to its button on Escape', async () => {
    const app = makeApp({
      GetSlashCommands: () => Promise.resolve([{ name: 'model', description: 'Switch model' }]),
      GetSlashModels: () => Promise.resolve({ models: [{ name: 'gpt-4o' }], current: 'gpt-4o' }),
    });
    renderInput({ app });
    await screen.findByTitle('gpt-4o');

    fireEvent.change(composer(), { target: { value: '/model' } });
    // The palette lists it (the status bar's hint names it too).
    await screen.findByRole('listbox', { name: /commands/i });
    fireEvent.keyDown(composer(), { key: 'Enter' });

    const menu = await screen.findByRole('menu', { name: 'Select model' });
    expect(document.activeElement).toBe(screen.getByRole('menuitemradio', { name: /gpt-4o/ }));
    fireEvent.keyDown(menu, { key: 'Escape' });
    expect(screen.queryByRole('menu')).toBeNull();
    expect(document.activeElement).toBe(screen.getByTitle('gpt-4o'));
  });
});

describe('ContextDonut', () => {
  it('opens the exact counts in a panel and closes it on Escape', () => {
    render(<ContextDonut status={{ context_tokens: 45000, context_window: 100000 }} />);
    const ring = screen.getByRole('button', { name: 'Context: 45% used' });
    fireEvent.click(ring);
    const panel = screen.getByRole('dialog', { name: 'Context window' });
    expect(panel.textContent).toContain('45%');
    expect(document.activeElement).toBe(panel);
    fireEvent.keyDown(panel, { key: 'Escape' });
    expect(screen.queryByRole('dialog')).toBeNull();
    expect(document.activeElement).toBe(ring);
  });
});

describe('ChatInput draft', () => {
  it('fills the composer from a handed-in draft once, without sending it', async () => {
    const onSend = vi.fn();
    const onDraftConsumed = vi.fn();
    renderInput({ onSend, draft: { text: 'Work on this issue', seq: 1 }, onDraftConsumed });
    await waitFor(() => expect(composer().value).toBe('Work on this issue'));
    expect(onDraftConsumed).toHaveBeenCalledTimes(1);
    expect(onSend).not.toHaveBeenCalled();
  });
});

describe('ChatInput approval shortcuts', () => {
  const request = { approval_id: '7', session_id: 's1', tool_name: 'Write', args: { file_path: 'a.txt', content: 'a' } };

  // Text typed in the composer is never an answer: Enter or a letter that is
  // also a shortcut (y, a, n) must not grant or deny the pending tool call.
  it('does not answer an approval from keys typed in the composer', () => {
    const onRespond = vi.fn();
    renderInput({ approvalRequest: request, onRespond });
    const box = composer();
    box.focus();
    expect(document.activeElement).toBe(box);
    for (const key of ['y', 'a', 'n', 'Escape', 'Enter']) {
      fireEvent.keyDown(box, { key });
    }
    expect(onRespond).not.toHaveBeenCalled();
    // The prompt did not take focus from the composer either.
    expect(document.activeElement).toBe(box);
  });

  it('answers from keys pressed with focus on nothing in particular', () => {
    const onRespond = vi.fn();
    renderInput({ approvalRequest: request, onRespond });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(onRespond).toHaveBeenCalledWith('once');
  });
});
