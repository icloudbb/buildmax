import { test, expect } from '@playwright/test'

import { expectAccessible, ORIGIN, serve, settle } from './harness.js'

// What the Desktop app looks like along its golden path: the home a fresh
// install opens on, the same home with work in it, the New Project dialog, and
// the server sign-in page in each of its layouts and both languages, in both
// themes. A difference from the committed
// baseline fails until it is accepted with `./make e2e visual --update` and
// reviewed with the change that caused it.

// A fresh BUILDMAX_HOME: nobody signed in, nothing opened yet. This is the
// state the desktop-ui suite's golden path also starts from.
const fresh = {
  GetAuthStatus: { logged_in: false },
  ListProjects: [],
  ListSessions: [],
  ListLaunchpadEntries: [],
}

const worked = {
  ...fresh,
  ListProjects: [
    { id: 'prj_engine', name: 'analytical-engine', kind: 'git', locator: '/home/ada/src/analytical-engine', default_workspace: '/home/ada/src/analytical-engine', last_used_at: '2026-03-04T14:10:00Z' },
    { id: 'prj_notes', name: 'notes', kind: 'directory', locator: '/home/ada/notes', default_workspace: '/home/ada/notes', last_used_at: '2026-03-01T09:00:00Z' },
  ],
  ListSessions: [
    { id: 'ses_1', project_id: 'prj_engine', kind: 'user', title: 'Tighten the retry policy', workspace: '/home/ada/src/analytical-engine', created_at: '2026-03-04T13:00:00Z', updated_at: '2026-03-04T14:10:00Z' },
    { id: 'ses_2', project_id: 'prj_engine', kind: 'user', title: 'Explain the scheduler lease', workspace: '/home/ada/src/analytical-engine', created_at: '2026-03-03T10:00:00Z', updated_at: '2026-03-03T11:00:00Z' },
    { id: 'ses_3', project_id: 'prj_notes', kind: 'user', title: 'Outline the 0.3 release note', workspace: '/home/ada/notes', created_at: '2026-03-01T09:00:00Z', updated_at: '2026-03-01T09:30:00Z' },
  ],
}

// The worked machine with an Agent's uncommitted change to one file, for the
// diff tab: hunks with +/− markers and their tints, in both themes.
const changed = {
  ...worked,
  // Opening the project starts a new chat behind the diff tab, and the
  // Explorer's Changes mode lists history beside the change.
  ProjectNotices: [],
  ListJobs: [],
  GetRunStatus: null,
  QueuedMessages: [],
  GetSlashModels: { models: [], current: '' },
  GetSlashSkills: { skills: [] },
  GetSlashCommands: [],
  GetGitBranch: 'main',
  ListCommits: { commits: [], has_more: false, branch: 'main' },
  ListWorkspaceDir: [{ name: 'src', path: 'src', is_dir: true }],
  GetWorkspaceDiff: {
    files: [{
      path: 'src/main.go',
      status: 'modified',
      additions: 3,
      deletions: 1,
      patch: [
        'diff --git a/src/main.go b/src/main.go',
        'index 3b18e51..a9c2f07 100644',
        '--- a/src/main.go',
        '+++ b/src/main.go',
        '@@ -1,7 +1,9 @@',
        ' package main',
        ' ',
        ' import "fmt"',
        ' ',
        ' func main() {',
        '-\tfmt.Println("hello")',
        '+\tfor _, word := range []string{"hello", "goodbye"} {',
        '+\t\tfmt.Println(word)',
        '+\t}',
        ' }',
        '',
      ].join('\n'),
    }],
  },
}

// Signed in to a server, with work across two Spaces waiting on the person.
const waiting = {
  ...worked,
  GetAuthStatus: { logged_in: true, server_url: 'https://buildmax.example.com', email: 'ada@example.com', user_id: 'usr_ada' },
  ListNeedsMe: {
    issues: {
      items: [{ issue: { id: 'iss_1', space_id: 'spc_eng', space_name: 'Engine', title: 'Unblock the release report', status: 'todo', version: 4, updated_at: '2026-03-04T14:50:00Z' }, reason: 'run_failed' }],
      total: 1,
    },
    awaiting: {
      items: [{ space_id: 'spc_eng', space_name: 'Engine', id: 'tsk_2', title: 'Summarize the checklist', origin_kind: 'workflow', origin_name: 'Release readiness', origin_step: 2, at: '2026-03-04T15:00:00Z', error: '', portal_path: '#/spaces/spc_eng/tasks/tsk_2' }],
      total: 1,
    },
    requests: {
      items: [{ space_id: 'spc_docs', space_name: 'Docs', id: 'req_1', kind: 'input', node_id: 'approve', summary: 'Approve the draft release notes, or decline them with a reason.', created_at: '2026-03-04T13:30:00Z', portal_path: '#/spaces/spc_docs/workflow-runs/wfr_1' }],
      total: 1,
    },
    failed: {
      items: [{ space_id: 'spc_eng', space_name: 'Engine', id: 'tsk_3', title: 'Report the endpoint', origin_kind: 'issue', origin_name: 'Unblock the release report', origin_step: 0, at: '2026-03-04T14:45:00Z', error: 'secret grant unavailable', portal_path: '#/spaces/spc_eng/tasks/tsk_3' }],
      total: 14,
    },
    warnings: [],
  },
}

const views = [
  {
    name: 'home-fresh',
    bridge: fresh,
    open: async (page) => {
      await expect(page.getByText('No recent chats yet.')).toBeVisible()
    },
  },
  {
    name: 'home',
    bridge: worked,
    open: async (page) => {
      await expect(page.getByText('Tighten the retry policy').first()).toBeVisible()
    },
  },
  {
    name: 'diff',
    bridge: changed,
    open: async (page) => {
      await page.getByRole('region', { name: 'Recent projects' }).getByRole('button', { name: /^analytical-engine/ }).click()
      await page.getByRole('button', { name: 'Changes' }).click()
      await page.getByRole('button', { name: /main\.go/ }).first().dblclick()
      await expect(page.getByRole('table', { name: 'src/main.go' })).toBeVisible()
    },
  },
  {
    name: 'home-waiting',
    bridge: waiting,
    open: async (page) => {
      await expect(page.getByRole('heading', { name: 'Waiting on you' })).toBeVisible()
      await expect(page.getByText('Release readiness · Step 2')).toBeVisible()
    },
  },
  {
    name: 'new-project',
    bridge: fresh,
    open: async (page) => {
      await page.locator('.page-home__header').getByRole('button', { name: 'New Project' }).click()
      await expect(page.getByRole('dialog', { name: 'New Project' }).getByRole('heading', { name: 'New Project' })).toBeVisible()
    },
  },
  {
    name: 'sign-in',
    // No server configured on this machine, so the address field is empty and
    // the page leads with the password form.
    bridge: { ...fresh, GetDefaultServerURL: '' },
    open: openSignIn,
  },
  {
    // A deployment where SSO is the only way in: the browser button alone.
    name: 'sign-in-sso',
    bridge: signedOutAt({ local_login: 'off', oidc: { enabled: true, display_name: 'Okta' } }),
    open: async (page) => {
      await openSignIn(page)
      await expect(page.getByRole('button', { name: 'Continue with Okta in your browser' })).toBeVisible()
    },
  },
  {
    // Native passwords for administrators only, in Chinese: the browser leads.
    name: 'sign-in-admins-zh',
    bridge: signedOutAt({ local_login: 'system_admins', oidc: { enabled: true, display_name: 'Okta' } }),
    open: async (page) => {
      await openSignIn(page)
      await page.getByRole('button', { name: '简体中文' }).click()
      await expect(page.getByRole('button', { name: '管理员使用密码登录' })).toBeVisible()
    },
  },
  {
    name: 'sign-in-waiting',
    bridge: signedOutAt({ local_login: 'off', oidc: { enabled: false } }),
    open: async (page) => {
      await openSignIn(page)
      await page.getByRole('button', { name: 'Sign in with your browser' }).click()
      await expect(page.getByText('WDJB-MJHT', { exact: true })).toBeVisible()
    },
  },
  {
    name: 'sign-in-waiting-zh',
    bridge: signedOutAt({ local_login: 'off', oidc: { enabled: false } }),
    open: async (page) => {
      await openSignIn(page)
      await page.getByRole('button', { name: '简体中文' }).click()
      await page.getByRole('button', { name: '在浏览器中登录' }).click()
      await expect(page.getByRole('button', { name: '重新打开浏览器' })).toBeVisible()
    },
  },
]

async function openSignIn(page) {
  await page.locator('.sidebar__user-trigger').click()
  await page.getByText('Sign in to a server', { exact: true }).click()
  await expect(page.locator('.login-page')).toBeVisible()
}

// A machine configured with a server whose sign-in methods are `methods`, and
// a browser sign-in that starts with code WDJB-MJHT.
function signedOutAt(methods) {
  return {
    ...fresh,
    GetDefaultServerURL: 'https://buildmax.example.com',
    GetAuthMethods: methods,
    StartBrowserSignIn: {
      user_code: 'WDJB-MJHT',
      verification_uri: 'https://buildmax.example.com/#/sign-in',
      verification_uri_complete: 'https://buildmax.example.com/#/sign-in/WDJB-MJHT',
      expires_in: 600,
    },
  }
}

for (const theme of ['light', 'dark']) {
  test.describe(theme, () => {
    test.use({ viewport: { width: 1280, height: 800 } })

    for (const view of views) {
      test(view.name, async ({ page }) => {
        const unanswered = await serve(page, theme, view.bridge)
        await page.goto(`${ORIGIN}/`)
        await settle(page)
        await view.open(page)
        await settle(page)
        await expect(page).toHaveScreenshot(`${view.name}-${theme}.png`)
        // Contrast and the rest of WCAG A/AA on the same rendered view.
        await expectAccessible(page)
        expect(unanswered).toEqual([])
      })
    }
  })
}
