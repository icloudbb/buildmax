import { useCallback, useEffect, useId, useState } from 'react';
import { Button, useLocale } from '@buildmax/gui';
import { useT } from '../i18n';
import { formatSessionMeta } from '../lib/format';

const ORIGIN_KINDS = new Set(['issue', 'workflow', 'schedule']);

// taskName names a run the way Portal does: by the Issue, Workflow step, or
// Schedule it came from, or by its own title when a Conversation started it or
// its origin is unknown.
function taskName(task, t) {
  const own = task.title?.trim() || t('needsMe.untitled');
  if (!ORIGIN_KINDS.has(task.origin_kind)) return own;
  const name = task.origin_name?.trim() || t(`needsMe.origin.${task.origin_kind}`);
  return task.origin_kind === 'workflow' && task.origin_step
    ? t('needsMe.origin.workflowStep', { workflow: name, step: task.origin_step })
    : name;
}

// NeedsMeSection is Home's "Waiting on you" while signed in: the server's
// needs-me groups across the person's Spaces. An Issue opens in the Issues
// view; a run or a Workflow request opens in Portal, where it is resolved,
// since Desktop has no view for them.
export function NeedsMeSection({ app, onOpenIssue }) {
  const t = useT();
  const { locale } = useLocale();
  const headingId = useId();
  // null until the first answer, so loading never reads as "nothing waiting".
  const [needs, setNeeds] = useState(null);
  const [error, setError] = useState(null);
  const [openError, setOpenError] = useState(null);

  const load = useCallback(() => {
    setError(null);
    app.ListNeedsMe()
      .then((res) => setNeeds(res))
      .catch((err) => setError(err?.message ?? String(err)));
  }, [app]);

  useEffect(() => { load(); }, [load]);

  const openInPortal = (path) => {
    setOpenError(null);
    Promise.resolve(app.OpenInPortal(path)).catch((err) => setOpenError(err?.message ?? String(err)));
  };

  const when = (value) => formatSessionMeta(value, t, locale);
  const count = needs
    ? needs.issues.total + needs.awaiting.total + needs.requests.total + needs.failed.total
    : null;

  return (
    <section className="needs-me" aria-labelledby={headingId}>
      <div className="page-home__section-head">
        <h2 id={headingId}>{t('needsMe.title')}</h2>
        {count > 0 && <span className="needs-me__count">{t('needsMe.count', { count })}</span>}
      </div>
      {error ? (
        <div className="needs-me__notice needs-me__notice--error" role="alert">
          <span>{t('needsMe.error', { error })}</span>
          <Button size="compact" onClick={load}>{t('needsMe.retry')}</Button>
        </div>
      ) : needs === null ? (
        <p className="page-home__empty">{t('needsMe.loading')}</p>
      ) : (
        <>
          {needs.warnings.length > 0 && (
            <p className="needs-me__notice" role="status">
              {t('needsMe.warning', { spaces: needs.warnings.join('; ') })}
            </p>
          )}
          {openError && (
            <p className="needs-me__notice needs-me__notice--error" role="alert">
              {t('needsMe.openFailed', { error: openError })}
            </p>
          )}
          {count === 0 ? (
            <p className="page-home__empty">{t('needsMe.empty')}</p>
          ) : (
            <div className="needs-me__groups">
              <Group
                title={t('needsMe.issues.title')}
                group={needs.issues}
                keyOf={(item) => `${item.issue.space_id}/${item.issue.id}`}
                render={(item) => (
                  <Item
                    onClick={() => onOpenIssue(item.issue)}
                    title={item.issue.title}
                    meta={`${item.issue.space_name} · ${t(`needsMe.reason.${item.reason}`)} · ${when(item.issue.updated_at)}`}
                    action={t('needsMe.open.issue')}
                  />
                )}
              />
              <Group
                title={t('needsMe.awaiting.title')}
                group={needs.awaiting}
                keyOf={(task) => `${task.space_id}/${task.id}`}
                render={(task) => (
                  <Item
                    onClick={() => openInPortal(task.portal_path)}
                    title={taskName(task, t)}
                    meta={`${task.space_name} · ${t('needsMe.awaiting.detail')} · ${when(task.at)}`}
                    action={t('needsMe.open.answer')}
                  />
                )}
              />
              <Group
                title={t('needsMe.requests.title')}
                group={needs.requests}
                keyOf={(request) => `${request.space_id}/${request.id}`}
                render={(request) => (
                  <Item
                    onClick={() => openInPortal(request.portal_path)}
                    title={request.summary || t(
                      request.kind === 'question' ? 'needsMe.request.question' : 'needsMe.request.input',
                      { step: request.node_id },
                    )}
                    meta={`${request.space_name} · ${when(request.created_at)}`}
                    action={t('needsMe.open.respond')}
                  />
                )}
              />
              <Group
                title={t('needsMe.failed.title')}
                group={needs.failed}
                keyOf={(task) => `${task.space_id}/${task.id}`}
                render={(task) => (
                  <Item
                    onClick={() => openInPortal(task.portal_path)}
                    title={taskName(task, t)}
                    // The server's error is for diagnosis; Portal's run page
                    // explains it, so the row says only that the run failed.
                    meta={`${task.space_name} · ${t('needsMe.failed.fallback')} · ${when(task.at)}`}
                    hint={task.error}
                    action={t('needsMe.open.run')}
                  />
                )}
              />
            </div>
          )}
        </>
      )}
    </section>
  );
}

function Group({ title, group, keyOf, render }) {
  const t = useT();
  const headingId = useId();
  if (group.total === 0) return null;
  return (
    <div className="needs-me__group" role="group" aria-labelledby={headingId}>
      <h3 id={headingId} className="needs-me__group-title">
        {title} <span className="needs-me__count">{group.total}</span>
      </h3>
      <ul className="needs-me__list">
        {group.items.map((item) => <li key={keyOf(item)}>{render(item)}</li>)}
      </ul>
      {group.total > group.items.length && (
        <p className="needs-me__more">{t('needsMe.more', { shown: group.items.length, total: group.total })}</p>
      )}
    </div>
  );
}

// Item is one row. The action names where it opens, so a row that leaves the
// app for Portal says so before it is clicked.
function Item({ onClick, title, meta, action, hint }) {
  return (
    <button type="button" className="page-home__item needs-me__item" onClick={onClick} title={hint || undefined}>
      <span className="needs-me__item-head">
        <span className="page-home__item-title">{title}</span>
        <span className="needs-me__action">{action}</span>
      </span>
      <span className="page-home__item-meta">{meta}</span>
    </button>
  );
}
