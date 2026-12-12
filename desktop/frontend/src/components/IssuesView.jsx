import { useCallback, useEffect, useState } from 'react';
import { MarkdownMessage } from './MarkdownMessage';
import { ISSUE_STATUSES, commentAuthorLabel, issueChatPrompt, issueStatusLabel } from '../lib/issues';
import { Button, useLocale } from '@buildmax/gui';
import { useT } from '../i18n';
import { intlLocale } from '../lib/format';

function formatWhen(value, locale) {
  if (!value) return '';
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return '';
  return d.toLocaleString(intlLocale(locale), { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
}

function errorText(err) {
  return err?.message ?? String(err);
}

// IssuesView is the signed-in person's Space work, shown only in server mode:
// the open Issues they own, one Issue's detail, and the three things a person
// does from a local workbench — move its status, comment on it, and start a
// local chat from it. Planning the whole Space stays in Portal.
// initialIssue, when given, is the Issue Home asked to open.
export function IssuesView({ app, projects, currentProject, onStartChat, initialIssue = null }) {
  const t = useT();
  const { locale } = useLocale();
  const [inbox, setInbox] = useState(null);
  const [inboxError, setInboxError] = useState(null);
  const [selected, setSelected] = useState(initialIssue);
  const [detail, setDetail] = useState(null);
  const [detailError, setDetailError] = useState(null);
  const [statusBusy, setStatusBusy] = useState(false);
  // A notice is kept as what happened, not as text, so it follows a language
  // switch: { tone, kind: 'conflict' | 'moved' | 'failed', status?, error? }.
  const [notice, setNotice] = useState(null);
  const [comment, setComment] = useState('');
  const [commentBusy, setCommentBusy] = useState(false);
  const [commentError, setCommentError] = useState(null);
  const [openError, setOpenError] = useState(null);
  const [projectId, setProjectId] = useState(currentProject?.id ?? projects[0]?.id ?? '');
  // Bumped to re-read the selected Issue after a change.
  const [detailSeq, setDetailSeq] = useState(0);

  const loadInbox = useCallback(async () => {
    setInboxError(null);
    try {
      setInbox(await app.ListMyIssues());
    } catch (err) {
      setInboxError(errorText(err));
    }
  }, [app]);

  useEffect(() => { loadInbox(); }, [loadInbox]);

  // A response for an Issue the person has already moved past is dropped.
  useEffect(() => {
    if (!selected) return undefined;
    let live = true;
    app.GetIssueDetail(selected.space_id, selected.space_name, selected.id)
      .then((next) => { if (live) { setDetail(next); setDetailError(null); } })
      .catch((err) => { if (live) setDetailError(errorText(err)); });
    return () => { live = false; };
  }, [app, selected, detailSeq]);

  const reloadDetail = () => setDetailSeq((n) => n + 1);

  useEffect(() => {
    if (!projectId && projects.length > 0) setProjectId(currentProject?.id ?? projects[0].id);
  }, [projects, currentProject, projectId]);

  function select(item) {
    setSelected(item);
    setDetail(null);
    setNotice(null);
    setDetailError(null);
    setComment('');
    setCommentError(null);
  }

  async function moveTo(status) {
    if (!detail || statusBusy) return;
    const { issue } = detail;
    setStatusBusy(true);
    setNotice(null);
    try {
      const res = await app.SetIssueStatus(issue.space_id, issue.space_name, issue.id, status, issue.version);
      if (res.conflict) {
        setNotice({ tone: 'error', kind: 'conflict' });
      } else {
        setNotice({ tone: 'info', kind: 'moved', status });
      }
      reloadDetail();
      await loadInbox();
    } catch (err) {
      setNotice({ tone: 'error', kind: 'failed', error: errorText(err) });
    } finally {
      setStatusBusy(false);
    }
  }

  function openInPortal(path) {
    setOpenError(null);
    Promise.resolve(app.OpenInPortal(path)).catch((err) => setOpenError(errorText(err)));
  }

  async function postComment(e) {
    e.preventDefault();
    if (!detail || commentBusy || !comment.trim()) return;
    setCommentBusy(true);
    setCommentError(null);
    try {
      await app.CommentOnIssue(detail.issue.space_id, detail.issue.id, comment);
      setComment('');
      reloadDetail();
    } catch (err) {
      setCommentError(errorText(err));
    } finally {
      setCommentBusy(false);
    }
  }

  function startChat() {
    const project = projects.find((p) => p.id === projectId);
    if (!project || !detail) return;
    onStartChat(project, issueChatPrompt(detail, t));
  }

  function noticeText(n) {
    if (n.kind === 'conflict') return t('issues.conflict');
    if (n.kind === 'moved') return t('issues.moved', { status: issueStatusLabel(n.status, t) });
    return t('issues.moveFailed', { error: n.error });
  }

  const groups = ['in_progress', 'todo'].map((status) => ({
    status,
    items: (inbox?.issues ?? []).filter((i) => i.status === status),
  }));

  return (
    <div className="page-schedules page-issues">
      <div className="page-schedules__header">
        <div>
          <h1 className="page-schedules__title">{t('issues.title')}</h1>
          <p className="page-schedules__subtitle">{t('issues.subtitle')}</p>
        </div>
        <div className="page-schedules__header-actions">
          <Button onClick={loadInbox}>{t('issues.refresh')}</Button>
        </div>
      </div>

      {inboxError && (
        <div className="page-schedules__banner page-schedules__banner--error" role="alert">
          <span>{t('issues.loadFailed', { error: inboxError })}</span>
        </div>
      )}
      {inbox?.warnings?.length > 0 && (
        <div className="page-schedules__banner page-schedules__banner--error" role="status">
          <span>{t('issues.incomplete', { warnings: inbox.warnings.join('; ') })}</span>
        </div>
      )}

      <div className="page-schedules__grid">
        <section className="page-schedules__section" aria-label={t('issues.yours')}>
          {inbox === null && !inboxError && <p className="page-schedules__empty">{t('shell.loading')}</p>}
          {inbox && inbox.issues.length === 0 && (
            <p className="page-schedules__empty">{t('issues.none')}</p>
          )}
          {inbox && inbox.issues.length > 0 && groups.map((group) => group.items.length > 0 && (
            <div key={group.status} className="page-issues__group">
              <div className="page-schedules__section-head">
                <h2>{issueStatusLabel(group.status, t)} <span className="page-issues__count">{group.items.length}</span></h2>
              </div>
              <ul className="page-issues__list">
                {group.items.map((item) => {
                  const active = selected?.id === item.id && selected?.space_id === item.space_id;
                  return (
                    <li key={`${item.space_id}/${item.id}`}>
                      <button
                        type="button"
                        className={`page-issues__row${active ? ' page-issues__row--active' : ''}`}
                        aria-current={active ? 'true' : undefined}
                        onClick={() => select(item)}
                      >
                        <span className="page-issues__row-title">{item.title}</span>
                        <span className="page-issues__row-meta">{item.space_name} · {formatWhen(item.updated_at, locale)}</span>
                      </button>
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
        </section>

        <section className="page-schedules__section" aria-label={t('issues.detail')}>
          {!selected && <p className="page-schedules__empty">{t('issues.selectHint')}</p>}
          {selected && detailError && (
            <div className="page-schedules__banner page-schedules__banner--error" role="alert">
              <span>{t('issues.detailFailed', { error: detailError })}</span>
              <Button size="compact" onClick={reloadDetail}>{t('shell.retry')}</Button>
            </div>
          )}
          {selected && !detail && !detailError && <p className="page-schedules__empty">{t('shell.loading')}</p>}
          {detail && (
            <article className="page-issues__detail">
              <h2 className="page-issues__title">{detail.issue.title}</h2>
              <p className="page-issues__row-meta">
                {detail.issue.space_name} · {issueStatusLabel(detail.issue.status, t)}
              </p>

              <div className="page-issues__actions" role="group" aria-label={t('issues.moveGroup')}>
                <span className="page-issues__label">{t('issues.moveTo')}</span>
                {ISSUE_STATUSES.filter((s) => s !== detail.issue.status).map((status) => (
                  <Button
                    key={status}
                    size="compact"
                    disabled={statusBusy}
                    onClick={() => moveTo(status)}
                  >
                    {issueStatusLabel(status, t)}
                  </Button>
                ))}
              </div>
              {notice && (
                <p className={`page-issues__notice page-issues__notice--${notice.tone}`} role={notice.tone === 'error' ? 'alert' : 'status'}>
                  {noticeText(notice)}
                </p>
              )}

              <div className="page-issues__start">
                {projects.length === 0 ? (
                  <p className="page-schedules__hint">{t('issues.openProject')}</p>
                ) : (
                  <>
                    <label className="page-schedules__field page-issues__project">
                      <span>{t('issues.project')}</span>
                      <select value={projectId} onChange={(e) => setProjectId(e.target.value)}>
                        {projects.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
                      </select>
                    </label>
                    <Button variant="primary" onClick={startChat}>
                      {t('issues.startChat')}
                    </Button>
                  </>
                )}
              </div>
              <p className="page-schedules__hint">
                {t('issues.startChatHint')}
              </p>

              {detail.description?.trim() ? (
                <div className="page-issues__description"><MarkdownMessage content={detail.description} /></div>
              ) : (
                <p className="page-schedules__empty">{t('issues.noDescription')}</p>
              )}

              {detail.children.length > 0 && (
                <>
                  <h3 className="page-issues__subhead">{t('issues.subIssues')}</h3>
                  <ul className="page-issues__children">
                    {detail.children.map((child) => (
                      <li key={child.id}>
                        <span className="page-issues__child-status">{issueStatusLabel(child.status, t)}</span> {child.title}
                      </li>
                    ))}
                  </ul>
                </>
              )}

              <h3 className="page-issues__subhead">{t('issues.discussion')}</h3>
              {detail.omitted_comments > 0 && (
                <p className="page-schedules__hint">{t('issues.omittedComments', { count: detail.omitted_comments })}</p>
              )}
              {detail.comments.length === 0 && <p className="page-schedules__empty">{t('issues.noComments')}</p>}
              <ul className="page-issues__comments">
                {detail.comments.map((c, i) => (
                  <li key={`${c.created_at}-${i}`} className="page-issues__comment">
                    <span className="page-issues__row-meta">{commentAuthorLabel(c, t)} · {formatWhen(c.created_at, locale)}</span>
                    {c.run_failed ? (
                      // The body is the server's error. Portal's Task page says
                      // what it means and how to fix it, as Home does for the same run.
                      <div className="page-issues__run-failed">
                        <p>{t('issues.runFailed')}</p>
                        <div>
                          <Button size="compact" onClick={() => openInPortal(c.portal_path)}>{t('issues.openRun')}</Button>
                        </div>
                        <details>
                          <summary>{t('issues.runError')}</summary>
                          <div className="page-issues__comment-body"><MarkdownMessage content={c.body} /></div>
                        </details>
                      </div>
                    ) : (
                      <div className="page-issues__comment-body"><MarkdownMessage content={c.body} /></div>
                    )}
                  </li>
                ))}
              </ul>
              {openError && <p className="page-schedules__form-error" role="alert">{t('issues.openFailed', { error: openError })}</p>}
              <form className="page-schedules__form" onSubmit={postComment}>
                <label className="page-schedules__field">
                  <span>{t('issues.addComment')}</span>
                  <textarea rows={3} value={comment} onChange={(e) => setComment(e.target.value)} />
                </label>
                {commentError && <p className="page-schedules__form-error" role="alert">{commentError}</p>}
                <div className="page-schedules__form-actions">
                  <Button type="submit" variant="primary" busy={commentBusy} disabled={!comment.trim()}>
                    {commentBusy ? t('issues.posting') : t('issues.postComment')}
                  </Button>
                </div>
              </form>
              {/* The ID is for finding the same Issue elsewhere, so it closes
                  the detail rather than labelling it. */}
              <p className="page-issues__id">{t('issues.id', { id: detail.issue.id })}</p>
            </article>
          )}
        </section>
      </div>
    </div>
  );
}
