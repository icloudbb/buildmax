import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { LocaleProvider } from '@buildmax/gui';
import { HomeDashboard } from './HomeDashboard';
import { NeedsMeSection } from './NeedsMeSection';

afterEach(() => {
  cleanup();
  localStorage.removeItem('buildmax_locale');
});

const issue = { id: 'i_1', space_id: 's_a', space_name: 'Alpha', title: 'Release notes', status: 'in_progress', version: 3, updated_at: '2026-09-20T00:00:00Z' };

function needs(overrides = {}) {
  return {
    issues: { items: [{ issue, reason: 'run_failed' }], total: 1 },
    awaiting: {
      items: [{ space_id: 's_b', space_name: 'Beta', id: 't_3', title: 'Pick a region', origin_kind: 'workflow', origin_name: 'Deploy', origin_step: 2, at: '2026-09-21T00:00:00Z', portal_path: '#/spaces/s_b/tasks/t_3' }],
      total: 1,
    },
    requests: {
      items: [{ space_id: 's_a', space_name: 'Alpha', id: 'r_1', kind: 'input', node_id: 'approve', summary: '', created_at: '2026-09-18T00:00:00Z', portal_path: '#/spaces/s_a/workflow-runs/wr_1' }],
      total: 1,
    },
    failed: {
      items: [{ space_id: 's_a', space_name: 'Alpha', id: 't_1', title: 'Draft notes', origin_kind: 'conversation', origin_name: 'Chat', at: '2026-09-19T01:00:00Z', error: 'model refused', portal_path: '#/spaces/s_a/tasks/t_1' }],
      total: 12,
    },
    warnings: [],
    ...overrides,
  };
}

function app(result = needs()) {
  return {
    ListNeedsMe: vi.fn(() => Promise.resolve(result)),
    OpenInPortal: vi.fn(() => Promise.resolve()),
  };
}

describe('NeedsMeSection', () => {
  it('lists each group with its total, named the way Portal names it', async () => {
    render(<NeedsMeSection app={app()} onOpenIssue={vi.fn()} />);
    expect(await screen.findByText('15 waiting')).toBeTruthy();
    const issues = screen.getByRole('group', { name: /Your Issues that need attention/ });
    expect(within(issues).getByText('Release notes')).toBeTruthy();
    expect(within(issues).getByText(/Alpha · Its latest run failed/)).toBeTruthy();
    // A Workflow step's run reads by its Workflow and step.
    expect(screen.getByText('Deploy · Step 2')).toBeTruthy();
    // A request with no prompt says which step waits.
    expect(screen.getByText('Step approve needs input')).toBeTruthy();
    // A run a Conversation started keeps its own title; its error is a hint.
    expect(screen.getByText('Draft notes')).toBeTruthy();
    expect(screen.getByText(/Alpha · The run failed/)).toBeTruthy();
    expect(screen.getByRole('button', { name: /Draft notes/ }).title).toBe('model refused');
    expect(screen.getByText('Showing 1 of 12')).toBeTruthy();
  });

  it('opens an Issue in the Issues view and a run or request in Portal', async () => {
    const onOpenIssue = vi.fn();
    const a = app();
    render(<NeedsMeSection app={a} onOpenIssue={onOpenIssue} />);
    fireEvent.click(await screen.findByRole('button', { name: /Release notes/ }));
    expect(onOpenIssue).toHaveBeenCalledWith(issue);
    fireEvent.click(screen.getByRole('button', { name: /Deploy · Step 2.*Answer in Portal/ }));
    fireEvent.click(screen.getByRole('button', { name: /Respond in Portal/ }));
    expect(a.OpenInPortal.mock.calls).toEqual([['#/spaces/s_b/tasks/t_3'], ['#/spaces/s_a/workflow-runs/wr_1']]);
  });

  it('names the Spaces it could not read and still lists the others', async () => {
    render(<NeedsMeSection app={app(needs({ warnings: ['space Gamma: boom'] }))} onOpenIssue={vi.fn()} />);
    expect((await screen.findByRole('status')).textContent).toMatch(/may be incomplete: space Gamma: boom/);
    expect(screen.getByText('Release notes')).toBeTruthy();
  });

  it('says when nothing is waiting, and offers a retry when the read fails', async () => {
    const empty = { items: [], total: 0 };
    render(<NeedsMeSection app={app(needs({ issues: empty, awaiting: empty, requests: empty, failed: empty }))} onOpenIssue={vi.fn()} />);
    expect(await screen.findByText('Nothing in your Spaces is waiting on you.')).toBeTruthy();
    cleanup();

    const failing = { ListNeedsMe: vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValue(needs()) };
    render(<NeedsMeSection app={failing} onOpenIssue={vi.fn()} />);
    expect((await screen.findByRole('alert')).textContent).toMatch(/offline/);
    fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(await screen.findByText('Release notes')).toBeTruthy();
  });

  it('renders in Chinese', async () => {
    localStorage.setItem('buildmax_locale', 'zh-CN');
    render(<LocaleProvider><NeedsMeSection app={app()} onOpenIssue={vi.fn()} /></LocaleProvider>);
    expect(await screen.findByRole('heading', { name: '等待你处理' })).toBeTruthy();
    expect(screen.getByText('Deploy · 第 2 步')).toBeTruthy();
    expect(screen.getAllByText('在 Portal 中打开运行').length).toBe(1);
  });
});

describe('HomeDashboard', () => {
  const props = {
    recentSessions: [],
    recentProjects: [],
    projectById: new Map(),
    onSelectSession: vi.fn(),
    onOpenProject: vi.fn(),
    onCreateProject: vi.fn(),
  };

  it('shows what is waiting only while signed in', async () => {
    const a = app();
    const { rerender } = render(<HomeDashboard {...props} />);
    expect(screen.queryByRole('heading', { name: 'Waiting on you' })).toBeNull();
    rerender(<HomeDashboard {...props} app={a} onOpenIssue={vi.fn()} />);
    expect(await screen.findByRole('heading', { name: 'Waiting on you' })).toBeTruthy();
    expect(a.ListNeedsMe).toHaveBeenCalled();
  });
});
