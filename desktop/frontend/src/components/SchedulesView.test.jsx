import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';

// The run-detail opens the full ChatSession; stub it so this suite tests the
// Schedules wiring, not the chat stack (ChatSession has its own tests).
vi.mock('./ChatSession', () => ({
  ChatSession: ({ tab, projectId }) => (
    <div data-testid="chat-session">{`chat:${projectId || 'none'}:${tab?.sessionId ?? ''}`}</div>
  ),
}));

import { LocaleProvider } from '@buildmax/gui';
import { SchedulesView } from './SchedulesView';

afterEach(() => {
  cleanup();
  localStorage.removeItem('buildmax_locale');
});

// checkSchedule stands in for the Go check: the field errors it reports and
// the next runs when cron and zone are valid. Its rules are Go's, tested there.
function checkSchedule(prompt, cronExpr, timezone) {
  const errors = [];
  if (!prompt.trim()) errors.push({ field: 'prompt', code: 'required', message: 'Enter a prompt.' });
  if (!cronExpr.trim()) errors.push({ field: 'cron_expr', code: 'required', message: 'Enter a cron expression.' });
  else if (cronExpr.trim().split(/\s+/).length !== 5) errors.push({ field: 'cron_expr', code: 'invalid_cron', message: 'bad cron' });
  if (!timezone.trim()) errors.push({ field: 'timezone', code: 'required', message: 'Enter a timezone.' });
  else if (!timezone.includes('/') && timezone !== 'UTC') errors.push({ field: 'timezone', code: 'unknown_timezone', message: 'bad zone' });
  const valid = !errors.some((e) => e.field !== 'prompt');
  return Promise.resolve({ errors, next_runs: valid ? ['2026-01-02T01:00:00Z', '2026-01-03T01:00:00Z'] : [] });
}

function baseApp(tasks = [], runs = []) {
  return {
    ListScheduledTasks: vi.fn(() => Promise.resolve(tasks)),
    ListScheduleRuns: vi.fn(() => Promise.resolve(runs)),
    CreateScheduledTask: vi.fn(() => Promise.resolve({})),
    UpdateScheduledTask: vi.fn(() => Promise.resolve({})),
    SetScheduledTaskEnabled: vi.fn(() => Promise.resolve({})),
    DeleteScheduledTask: vi.fn(() => Promise.resolve()),
    CheckScheduledTask: vi.fn(checkSchedule),
    GetSlashModels: vi.fn(() => Promise.resolve({ current: 'Fast', models: [{ name: 'Fast' }, { name: 'Deep' }] })),
    SetAllScheduledTasksEnabled: vi.fn(() => Promise.resolve([])),
  };
}

const sampleTask = {
  id: 't1',
  name: 'Morning',
  working_dir: '/home/me/work',
  prompt: 'summarize',
  model: 'Fast',
  destination: 'local',
  cron_expr: '0 9 * * *',
  timezone: 'UTC',
  enabled: true,
  next_fire_at: '2026-01-02T09:00:00Z',
  last_fire_at: '',
  consecutive_failures: 0,
};

const sampleRun = {
  id: 'r1',
  schedule_id: 't1',
  schedule_name: 'Morning',
  session_id: 'sess1',
  model: 'Fast',
  fired_at: '2026-01-01T09:00:00Z',
  status: 'ok',
};

describe('SchedulesView', () => {
  it('lists tasks with their working directory, cron, and next run in their zone', async () => {
    render(<SchedulesView app={baseApp([{ ...sampleTask, timezone: 'Asia/Shanghai' }])} />);
    expect(await screen.findByText('Morning')).toBeTruthy();
    expect(screen.getByText('/home/me/work')).toBeTruthy();
    expect(screen.getByText('0 9 * * *')).toBeTruthy();
    expect(screen.getByText('Enabled')).toBeTruthy();
    expect(screen.getByText('Model: Fast on this machine')).toBeTruthy();
    // 09:00 UTC is 5 PM in Shanghai, the zone the schedule runs in.
    expect(screen.getByText(/^Next: Jan 2, 05:00 PM/)).toBeTruthy();
  });

  it('returns focus to New Schedule when its dialog is dismissed', async () => {
    render(<SchedulesView app={baseApp([sampleTask])} />);
    const opener = await screen.findByRole('button', { name: 'New Schedule' });
    opener.focus();
    fireEvent.click(opener);
    await screen.findByRole('dialog');
    fireEvent.keyDown(document, { key: 'Escape' });
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'New Schedule' }));
  });

  it('says Paused instead of a next run for a paused task', async () => {
    render(<SchedulesView app={baseApp([{ ...sampleTask, enabled: false }])} />);
    await screen.findByText('Morning');
    expect(screen.queryByText(/^Next:/)).toBeNull();
    expect(screen.getAllByText('Paused').length).toBe(2);
  });

  it('shows a run status as a translated label', async () => {
    render(<SchedulesView app={baseApp([sampleTask], [sampleRun, { ...sampleRun, id: 'r2', status: 'failed' }])} />);
    expect(await screen.findByText('Succeeded')).toBeTruthy();
    expect(screen.getByText('Failed')).toBeTruthy();
  });

  it('says before the next fire that a local task does not run after sign-in', async () => {
    const task = { ...sampleTask, model: 'Luna', model_problem: 'other_mode', model_server: 'deploy.example.com' };
    render(<SchedulesView app={baseApp([task])} />);
    expect(await screen.findByText('Model: Luna on this machine')).toBeTruthy();
    expect(screen.getByRole('note').textContent).toBe(
      'Saved to run on this machine, but this app now sends prompts to deploy.example.com, so the next run will fail. Edit and save it to run here, or switch back.',
    );
  });

  it('says when the deployment no longer offers the pinned model', async () => {
    const task = {
      ...sampleTask, model: 'Deep', destination: 'deploy.example.com', model_problem: 'not_offered', model_server: 'deploy.example.com',
    };
    render(<SchedulesView app={baseApp([task])} />);
    expect(await screen.findByText('Model: Deep on deploy.example.com')).toBeTruthy();
    expect(screen.getByRole('note').textContent).toMatch(/no longer offers Deep/);
  });

  it('keeps a task saved before pinning paused until it is saved', async () => {
    const task = { ...sampleTask, model: '', destination: '', enabled: false, model_problem: 'unpinned' };
    render(<SchedulesView app={baseApp([task])} />);
    expect(await screen.findByText('Model: none chosen')).toBeTruthy();
    expect(screen.getByRole('note').textContent).toMatch(/so it is paused/);
    expect(screen.getByRole('button', { name: 'Resume' }).disabled).toBe(true);
  });

  it('shows a pinned model the current mode lacks in the edit dialog, not another', async () => {
    const task = { ...sampleTask, model: 'Luna', model_problem: 'other_mode', model_server: 'deploy.example.com' };
    render(<SchedulesView app={baseApp([task])} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Edit' }));
    expect(await screen.findByRole('option', { name: 'Luna (not available here)' })).toBeTruthy();
    expect(screen.getByRole('combobox').value).toBe('Luna');
  });

  it('shows the model each run used in Recent runs', async () => {
    render(<SchedulesView app={baseApp([sampleTask], [sampleRun])} />);
    const run = await screen.findByRole('button', { name: /Morning/ });
    expect(run.textContent).toMatch(/· Fast/);
  });

  it('lists recent runs and opens one in the chat view', async () => {
    const app = baseApp([sampleTask], [sampleRun]);
    render(<SchedulesView app={app} />);
    const run = await screen.findByRole('button', { name: /Morning/ });
    fireEvent.click(run);
    // The run opens the full chat, projectless, bound to the run's session.
    expect(await screen.findByText('chat:none:sess1')).toBeTruthy();
  });

  it('creates a task from the New Schedule modal in the system zone', async () => {
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
    const app = baseApp([]);
    render(<SchedulesView app={app} />);
    await screen.findByText(/No scheduled tasks yet/);

    fireEvent.click(screen.getByRole('button', { name: 'New Schedule' }));
    fireEvent.change(await screen.findByPlaceholderText('What should the agent do each time?'), {
      target: { value: 'do the thing' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Create schedule' }));

    await waitFor(() =>
      expect(app.CreateScheduledTask).toHaveBeenCalledWith('', '', 'do the thing', '0 9 * * *', zone, ''),
    );
  });

  it('starts a new task in the open project', async () => {
    const app = baseApp([]);
    render(<SchedulesView app={app} defaultWorkingDir="/src/buildmax" />);
    fireEvent.click(await screen.findByRole('button', { name: 'New Schedule' }));
    expect(screen.getByPlaceholderText('~ (home)').value).toBe('/src/buildmax');
  });

  it('words every invalid field at once and clears each when it changes', async () => {
    const app = baseApp([]);
    render(<SchedulesView app={app} />);
    fireEvent.click(await screen.findByRole('button', { name: 'New Schedule' }));
    fireEvent.change(screen.getByLabelText('Cron'), { target: { value: 'every 5 minutes' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create schedule' }));

    const prompt = await screen.findByText('Enter a prompt: what the agent should do each time.');
    expect(screen.getByText(/^This is not a cron expression/)).toBeTruthy();
    expect(screen.getByLabelText('Prompt').getAttribute('aria-describedby')).toBe(prompt.id);
    expect(app.CreateScheduledTask).not.toHaveBeenCalled();

    fireEvent.change(screen.getByLabelText('Prompt'), { target: { value: 'nightly' } });
    expect(screen.queryByText(/^Enter a prompt/)).toBeNull();
    expect(screen.getByText(/^This is not a cron expression/)).toBeTruthy();

    fireEvent.change(screen.getByLabelText('Cron'), { target: { value: '*/5 * * * *' } });
    expect(screen.queryByText(/^This is not a cron expression/)).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Create schedule' }));
    await waitFor(() => expect(app.CreateScheduledTask).toHaveBeenCalled());
  });

  it('does not open a new form with a prompt error', async () => {
    const app = baseApp([]);
    render(<SchedulesView app={app} />);
    fireEvent.click(await screen.findByRole('button', { name: 'New Schedule' }));
    await waitFor(() => expect(app.CheckScheduledTask).toHaveBeenCalled());
    expect(await screen.findByText(/^Next runs/)).toBeTruthy();
    expect(screen.queryByText(/^Enter a prompt/)).toBeNull();
  });

  it('creates a task with a chosen model', async () => {
    const app = baseApp([]);
    render(<SchedulesView app={app} />);
    fireEvent.click(await screen.findByRole('button', { name: 'New Schedule' }));
    await screen.findByPlaceholderText('What should the agent do each time?');
    await waitFor(() => expect(app.GetSlashModels).toHaveBeenCalled());
    fireEvent.change(screen.getByPlaceholderText('What should the agent do each time?'), {
      target: { value: 'nightly' },
    });
    // Pick a specific model rather than the default.
    fireEvent.change(screen.getByRole('combobox'), { target: { value: 'Deep' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create schedule' }));
    await waitFor(() =>
      expect(app.CreateScheduledTask).toHaveBeenCalledWith('', '', 'nightly', '0 9 * * *', expect.any(String), 'Deep'),
    );
  });

  it('previews the cron cadence in the zone typed in the form', async () => {
    const app = baseApp([]);
    render(<SchedulesView app={app} />);
    fireEvent.click(await screen.findByRole('button', { name: 'New Schedule' }));
    fireEvent.change(screen.getByLabelText('Timezone'), { target: { value: 'Asia/Shanghai' } });
    await waitFor(() => expect(app.CheckScheduledTask).toHaveBeenCalledWith('', '0 9 * * *', 'Asia/Shanghai'));
    expect(await screen.findByText('Next runs (Asia/Shanghai)')).toBeTruthy();
    // 01:00 UTC is 09:00 in Shanghai.
    expect(screen.getAllByText(/09:00/).length).toBe(2);
  });

  it('pauses every task with one click when any is enabled', async () => {
    const app = baseApp([sampleTask]);
    render(<SchedulesView app={app} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Pause all' }));
    await waitFor(() => expect(app.SetAllScheduledTasksEnabled).toHaveBeenCalledWith(false));
  });

  it('enables every task with one click when none is enabled', async () => {
    const app = baseApp([{ ...sampleTask, enabled: false }]);
    render(<SchedulesView app={app} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Enable all' }));
    await waitFor(() => expect(app.SetAllScheduledTasksEnabled).toHaveBeenCalledWith(true));
  });

  it('pauses a task without resaving its fields or model', async () => {
    const app = baseApp([sampleTask]);
    render(<SchedulesView app={app} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Pause' }));
    await waitFor(() => expect(app.SetScheduledTaskEnabled).toHaveBeenCalledWith('t1', false));
    expect(app.UpdateScheduledTask).not.toHaveBeenCalled();
  });

  it('deletes a task only after confirming in the in-app dialog', async () => {
    const app = baseApp([sampleTask]);
    render(<SchedulesView app={app} />);
    // Opening the confirm dialog does not delete on its own.
    fireEvent.click(await screen.findByRole('button', { name: 'Delete' }));
    expect(app.DeleteScheduledTask).not.toHaveBeenCalled();
    // Confirming does — no reliance on window.confirm, which the webview drops.
    fireEvent.click(await screen.findByRole('button', { name: 'Delete task' }));
    await waitFor(() => expect(app.DeleteScheduledTask).toHaveBeenCalledWith('t1'));
  });

  it('cancels a delete without calling the backend', async () => {
    const app = baseApp([sampleTask]);
    render(<SchedulesView app={app} />);
    fireEvent.click(await screen.findByRole('button', { name: 'Delete' }));
    fireEvent.click(await screen.findByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Delete task' })).toBeNull());
    expect(app.DeleteScheduledTask).not.toHaveBeenCalled();
  });
});

describe('SchedulesView in Chinese', () => {
  function inChinese(ui) {
    localStorage.setItem('buildmax_locale', 'zh-CN');
    return render(<LocaleProvider>{ui}</LocaleProvider>);
  }

  it('renders the list, its runs, and a task card in the chosen locale', async () => {
    inChinese(<SchedulesView app={baseApp([{ ...sampleTask, consecutive_failures: 2 }], [sampleRun])} />);
    expect(await screen.findByText('已启用')).toBeTruthy();
    expect(screen.getByRole('heading', { name: '定时任务' })).toBeTruthy();
    expect(screen.getByText('定时任务仅在本应用打开时运行。')).toBeTruthy();
    expect(screen.getByRole('region', { name: '最近运行' })).toBeTruthy();
    expect(screen.getByRole('heading', { name: '任务（1）' })).toBeTruthy();
    expect(screen.getByText('2 次失败')).toBeTruthy();
    expect(await screen.findByText('成功')).toBeTruthy();
    expect(screen.getByRole('button', { name: '暂停' })).toBeTruthy();
    expect(screen.getByText('模型：Fast（本机）')).toBeTruthy();
  });

  it('renders the form and the delete confirmation in the chosen locale', async () => {
    inChinese(<SchedulesView app={baseApp([sampleTask])} />);
    fireEvent.click(await screen.findByRole('button', { name: '新建定时任务' }));
    expect(screen.getByRole('dialog', { name: '新建定时任务' })).toBeTruthy();
    expect(screen.getByPlaceholderText('晨间摘要')).toBeTruthy();
    expect(await screen.findByRole('option', { name: '默认（Fast）' })).toBeTruthy();
    expect(screen.getByRole('button', { name: '创建定时任务' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: '取消' }));

    fireEvent.click(screen.getByRole('button', { name: '删除' }));
    expect(await screen.findByRole('button', { name: '删除任务' })).toBeTruthy();
    expect(screen.getByText((_, el) => el?.tagName === 'P' && el.textContent === '要删除 Morning 吗？')).toBeTruthy();
  });
});
