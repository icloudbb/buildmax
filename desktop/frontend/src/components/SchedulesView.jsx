import { useCallback, useEffect, useId, useMemo, useRef, useState } from 'react';
import { EventsOn } from '../lib/wailsRuntime';
import { InfoModal, ConfirmModal } from './Modals';
import { ChatSession } from './ChatSession';
import { Button, CloseIcon, IconButton, StatusLabel, useLocale, useStatusLabel } from '@buildmax/gui';
import { useT } from '../i18n';
import { intlLocale } from '../lib/format';

const EV_SCHEDULE_UPDATE = 'desktop/schedule-update';

// The zone this machine is set to, so a new schedule's "9:00" means 9:00 here.
function systemTimeZone() {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  } catch {
    return 'UTC';
  }
}

function blankForm(workingDir) {
  return { workingDir, name: '', prompt: '', model: '', cronExpr: '0 9 * * *', timezone: systemTimeZone() };
}

// formatWhen shows an instant in the given IANA zone, or local time without
// one. A zone the webview does not know falls back to local time rather than
// throwing, since Go and the webview ship separate zone databases.
function formatWhen(value, locale, timeZone) {
  if (!value) return '—';
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return '—';
  const options = { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' };
  try {
    return d.toLocaleString(intlLocale(locale), timeZone ? { ...options, timeZone } : options);
  } catch {
    return d.toLocaleString(intlLocale(locale), options);
  }
}

// The history store says "ok" for a finished run; gui's status vocabulary
// calls that "succeeded". A run left "running" is one the app did not see
// finish: it was closed mid-run.
function runStatus(status) {
  return status === 'ok' ? 'succeeded' : status || 'pending';
}

// The Go check names fields by their wire names and conditions by code; the
// catalog words each pair, and the check's English message covers any new one.
const FIELD_ERROR_KEYS = {
  'prompt:required': 'schedules.form.error.promptRequired',
  'cron_expr:required': 'schedules.form.error.cronRequired',
  'cron_expr:invalid_cron': 'schedules.form.error.cronInvalid',
  'timezone:required': 'schedules.form.error.timezoneRequired',
  'timezone:unknown_timezone': 'schedules.form.error.timezoneUnknown',
};

const FORM_FIELD = { prompt: 'prompt', cron_expr: 'cronExpr', timezone: 'timezone' };

function fieldErrorText(err, t) {
  const key = FIELD_ERROR_KEYS[`${err.field}:${err.code}`];
  return key ? t(key) : err.message;
}

// whereText names where a task runs: this machine, or a deployment's host.
function whereText(destination, t) {
  return !destination || destination === 'local' ? t('schedules.where.local') : destination;
}

// modelText is the card's model line: the pinned model and where it runs.
function modelText(task, t) {
  if (!task.model) return t('schedules.noModel');
  if (!task.destination) return t('schedules.model', { model: task.model });
  return t('schedules.modelOn', { model: task.model, where: whereText(task.destination, t) });
}

// modelProblemText says why a task cannot run in the current mode, before its
// next fire does. Empty when it can run.
function modelProblemText(task, t) {
  switch (task.model_problem) {
    case 'unpinned':
      return t('schedules.modelProblem.unpinned');
    case 'other_mode':
      return t('schedules.modelProblem.other_mode', {
        saved: whereText(task.destination, t),
        current: whereText(task.model_server, t),
      });
    case 'not_offered':
      return task.model_server
        ? t('schedules.modelProblem.not_offered_server', { model: task.model, server: task.model_server })
        : t('schedules.modelProblem.not_offered', { model: task.model });
    case 'unchecked':
      return t('schedules.modelProblem.unchecked', { model: task.model });
    default:
      return '';
  }
}

// ScheduleRunDetail shows one fired run's conversation in the full chat UI — the
// same ChatSession the project chat uses, so it carries the model picker, context
// gauge, and slash commands — and a reply continues the session. Scheduled runs
// carry no project (they are hosted by the task's directory), so ChatSession is
// given an empty projectId and the backend resolves the host from the session.
function ScheduleRunDetail({ app, run, onClose }) {
  const t = useT();
  const { locale } = useLocale();
  const statusText = useStatusLabel();
  const sessionId = run?.session_id || '';
  return (
    <InfoModal title={run?.schedule_name || t('schedules.run')} onClose={onClose} className="schedule-run-modal">
      <p className="info-modal__muted">
        {formatWhen(run?.fired_at, locale)} · {statusText(runStatus(run?.status))}
        {run?.model && <> · {run.model}</>}
      </p>
      {run?.error && <p className="info-modal__error">{run.error}</p>}
      <div className="schedule-run-chat">
        <ChatSession
          projectId=""
          projectName={t('schedules.scheduledProject')}
          defaultWorkspace={run?.working_dir || ''}
          sessions={[]}
          tab={{ kind: 'chat', ref: sessionId, sessionId, key: `chat:${sessionId}` }}
          app={app}
          onSessionAdopted={() => {}}
          onSessionsChanged={() => {}}
          onTitle={() => {}}
          onOpenSession={() => {}}
          onShowChanges={() => {}}
        />
      </div>
    </InfoModal>
  );
}

// SchedulesView is the first-class Schedules surface reached from the sidebar.
// Left column: recent run history, each opening its conversation. Right column:
// the scheduled tasks themselves. Creating a task happens in a modal behind the
// New Schedule button, not an always-visible form. A new task's working
// directory starts at the open project, when there is one.
export function SchedulesView({ app, defaultWorkingDir = '' }) {
  const t = useT();
  const { locale } = useLocale();
  const [tasks, setTasks] = useState(null);
  const [runs, setRuns] = useState(null);
  const [error, setError] = useState(null);

  const [formOpen, setFormOpen] = useState(false);
  const [editingID, setEditingID] = useState(null);
  const [form, setForm] = useState(() => blankForm(defaultWorkingDir));
  const [formError, setFormError] = useState(null);
  const [saving, setSaving] = useState(false);
  // The Go check of the form: every invalid field, or the next runs in the
  // zone it was checked in. The prompt's error waits for a submit attempt, so
  // an untouched form does not open with an error.
  const [check, setCheck] = useState(null);
  const [submitted, setSubmitted] = useState(false);
  const promptRef = useRef(null);
  const cronRef = useRef(null);
  const timezoneRef = useRef(null);
  const fieldId = useId();
  const [models, setModels] = useState([]);
  const [defaultModel, setDefaultModel] = useState('');

  const [openRunID, setOpenRunID] = useState(null);
  // The task awaiting a delete confirmation, shown in an in-app ConfirmModal
  // rather than window.confirm, which the native webview can silently drop.
  const [pendingDelete, setPendingDelete] = useState(null);

  const refresh = useCallback(() => {
    if (!app?.ListScheduledTasks) { setTasks([]); setRuns([]); return; }
    app.ListScheduledTasks()
      .then((list) => setTasks(list ?? []))
      .catch((err) => setError(err?.message ?? String(err)));
    if (app.ListScheduleRuns) {
      app.ListScheduleRuns()
        .then((list) => setRuns(list ?? []))
        .catch((err) => setError(err?.message ?? String(err)));
    } else {
      setRuns([]);
    }
  }, [app]);

  useEffect(() => {
    refresh();
    const unsub = EventsOn(EV_SCHEDULE_UPDATE, () => refresh());
    return unsub;
  }, [refresh]);

  // Load the available models when the form opens, for the model picker. The
  // list is the same one the chat offers. An empty choice means "Default", which
  // the backend saves as the model it names now, the one in its label.
  useEffect(() => {
    if (!formOpen || !app?.GetSlashModels) return;
    app.GetSlashModels('', '')
      .then((res) => { setModels(res?.models ?? []); setDefaultModel(res?.current ?? ''); })
      .catch(() => { setModels([]); setDefaultModel(''); });
  }, [formOpen, app]);

  // Check the schedule as the user types: the same Go check a save runs, so
  // the preview and a save never disagree. Debounced, and a stale answer is
  // dropped.
  useEffect(() => {
    if (!formOpen || !app?.CheckScheduledTask) return undefined;
    let live = true;
    const timer = setTimeout(() => {
      app.CheckScheduledTask(form.prompt, form.cronExpr, form.timezone)
        .then((res) => { if (live) setCheck({ ...res, timezone: form.timezone.trim() }); })
        .catch(() => { if (live) setCheck(null); });
    }, 300);
    return () => { live = false; clearTimeout(timer); };
  }, [app, formOpen, form.prompt, form.cronExpr, form.timezone]);

  // setField edits one field and drops that field's error at once, so a fixed
  // value never shows a stale message while the next check is pending. The
  // next runs belong to the old cadence, so they go too.
  const setField = (name, value) => {
    setForm((f) => ({ ...f, [name]: value }));
    if (!['prompt', 'cronExpr', 'timezone'].includes(name)) return;
    setCheck((c) => (c && {
      ...c,
      errors: (c.errors ?? []).filter((e) => FORM_FIELD[e.field] !== name),
      next_runs: name === 'prompt' ? c.next_runs : [],
    }));
  };

  const resetForm = (next) => {
    setForm(next);
    setFormError(null);
    setCheck(null);
    setSubmitted(false);
  };

  const openCreate = () => {
    setEditingID(null);
    resetForm(blankForm(defaultWorkingDir));
    setFormOpen(true);
  };

  const openEdit = (task) => {
    setEditingID(task.id);
    resetForm({
      workingDir: task.working_dir ?? '',
      name: task.name ?? '',
      prompt: task.prompt ?? '',
      model: task.model ?? '',
      cronExpr: task.cron_expr ?? '',
      timezone: task.timezone ?? '',
    });
    setFormOpen(true);
  };

  const closeForm = () => {
    setFormOpen(false);
    setEditingID(null);
    resetForm(blankForm(defaultWorkingDir));
  };

  const browse = async () => {
    if (!app?.PickScheduleDir) return;
    try {
      const dir = await app.PickScheduleDir();
      if (dir) setForm((f) => ({ ...f, workingDir: dir }));
    } catch (err) {
      setFormError(err?.message ?? String(err));
    }
  };

  const submit = async (e) => {
    e.preventDefault();
    setFormError(null);
    setSubmitted(true);
    setSaving(true);
    try {
      // Check now rather than trust the debounced answer, which may predate the
      // last keystroke, and show every invalid field at once.
      if (app?.CheckScheduledTask) {
        const res = await app.CheckScheduledTask(form.prompt, form.cronExpr, form.timezone);
        setCheck({ ...res, timezone: form.timezone.trim() });
        const first = res?.errors?.[0];
        if (first) {
          ({ prompt: promptRef, cronExpr: cronRef, timezone: timezoneRef })[FORM_FIELD[first.field]]?.current?.focus();
          return;
        }
      }
      if (editingID) {
        await app.UpdateScheduledTask(
          editingID, form.workingDir, form.name, form.prompt, form.cronExpr, form.timezone, form.model,
        );
      } else {
        await app.CreateScheduledTask(form.workingDir, form.name, form.prompt, form.cronExpr, form.timezone, form.model);
      }
      closeForm();
      refresh();
    } catch (err) {
      setFormError(err?.message ?? String(err));
    } finally {
      setSaving(false);
    }
  };

  const toggle = async (task) => {
    try {
      await app.SetScheduledTaskEnabled(task.id, !task.enabled);
      refresh();
    } catch (err) {
      setError(err?.message ?? String(err));
    }
  };

  const toggleAll = async () => {
    if (!app?.SetAllScheduledTasksEnabled) return;
    // Pause every task when any is enabled; otherwise enable them all.
    const target = !(tasks ?? []).some((task) => task.enabled);
    try {
      await app.SetAllScheduledTasksEnabled(target);
      refresh();
    } catch (err) {
      setError(err?.message ?? String(err));
    }
  };

  const confirmDelete = async () => {
    const task = pendingDelete;
    if (!task) return;
    try {
      await app.DeleteScheduledTask(task.id);
      if (editingID === task.id) closeForm();
      refresh();
    } catch (err) {
      setError(err?.message ?? String(err));
    } finally {
      setPendingDelete(null);
    }
  };

  const list = tasks ?? [];
  const runList = runs ?? [];
  // The task name is bold inside the sentence, so the sentence is split around
  // its placeholder rather than formatted into one string.
  const [deleteBefore, deleteAfter] = t('schedules.deleteConfirm').split('{name}');
  const activeRun = useMemo(() => (runs ?? []).find((r) => r.id === openRunID) ?? null, [runs, openRunID]);
  const errors = (check?.errors ?? []).filter((e) => e.field !== 'prompt' || submitted);
  const errorFor = (name) => errors.find((e) => FORM_FIELD[e.field] === name);
  const nextRuns = check?.next_runs ?? [];
  // The props that tie a field to its error: invalid state and description.
  const invalidProps = (name) => (errorFor(name)
    ? { 'aria-invalid': true, 'aria-describedby': `${fieldId}-${name}-error` }
    : {});
  const fieldError = (name) => {
    const err = errorFor(name);
    return err && (
      <span id={`${fieldId}-${name}-error`} className="page-schedules__field-error">{fieldErrorText(err, t)}</span>
    );
  };

  return (
    <div className="page-schedules">
      <div className="page-schedules__header">
        <div>
          <h1 className="page-schedules__title">{t('schedules.title')}</h1>
          {/* A scheduled task fires only while the desktop app is open; this note
              sets that expectation so nobody counts on an overnight run. */}
          <p className="page-schedules__subtitle">{t('schedules.openAppNote')}</p>
        </div>
        <div className="page-schedules__header-actions">
          {list.length > 0 && app?.SetAllScheduledTasksEnabled && (
            <Button onClick={toggleAll}>
              {list.some((task) => task.enabled) ? t('schedules.pauseAll') : t('schedules.enableAll')}
            </Button>
          )}
          <Button variant="primary" onClick={openCreate}>
            {t('schedules.new')}
          </Button>
        </div>
      </div>

      {error && (
        <div className="page-schedules__banner page-schedules__banner--error">
          <span>{error}</span>
          <IconButton variant="tertiary" size="compact" onClick={() => setError(null)} aria-label={t('shell.dismiss')}>
            <CloseIcon />
          </IconButton>
        </div>
      )}

      <div className="page-schedules__grid">
        <section className="page-schedules__section" aria-label={t('schedules.recentRuns')}>
          <div className="page-schedules__section-head">
            <h2>{t('schedules.recentRuns')}</h2>
          </div>
          {!runs ? (
            <p className="page-schedules__empty">{t('shell.loading')}</p>
          ) : runList.length === 0 ? (
            <p className="page-schedules__empty">{t('schedules.noRuns')}</p>
          ) : (
            <div className="page-schedules__runs">
              {runList.map((run) => (
                <button
                  key={run.id}
                  type="button"
                  className="page-schedules__run"
                  onClick={() => run.session_id && setOpenRunID(run.id)}
                  disabled={!run.session_id}
                  title={run.session_id ? t('schedules.openRun') : t('schedules.runNoSession')}
                >
                  <span className="page-schedules__run-title">{run.schedule_name || t('schedules.task')}</span>
                  <span className="page-schedules__run-meta">
                    <span>{formatWhen(run.fired_at, locale)}{run.model && ` · ${run.model}`}</span>
                    <StatusLabel status={runStatus(run.status)} />
                  </span>
                </button>
              ))}
            </div>
          )}
        </section>

        <section className="page-schedules__section" aria-label={t('schedules.tasksRegion')}>
          <div className="page-schedules__section-head">
            <h2>{tasks ? t('schedules.tasksCount', { count: list.length }) : t('schedules.tasks')}</h2>
          </div>
          {!tasks ? (
            <p className="page-schedules__empty">{t('shell.loading')}</p>
          ) : list.length === 0 ? (
            <p className="page-schedules__empty">{t('schedules.noTasks')}</p>
          ) : (
            <div className="page-schedules__list">
              {list.map((task) => (
                <div key={task.id} className="page-schedules__card">
                  <div className="page-schedules__card-head">
                    <span className="page-schedules__card-title">{task.name || task.prompt || t('schedules.task')}</span>
                    <span className={`page-schedules__badge ${task.enabled ? 'page-schedules__badge--on' : 'page-schedules__badge--off'}`}>
                      {task.enabled ? t('schedules.enabled') : t('schedules.paused')}
                    </span>
                    {task.consecutive_failures > 0 && (
                      <span className="page-schedules__badge page-schedules__badge--warn" title={t('schedules.failuresTitle')}>
                        {t('schedules.failures', { count: task.consecutive_failures })}
                      </span>
                    )}
                  </div>
                  <div className="page-schedules__card-meta">
                    {/* Cut from the start, so the folder name is what stays. */}
                    <code className="page-schedules__dir" title={task.working_dir}><bdi>{task.working_dir}</bdi></code>
                  </div>
                  <div className="page-schedules__card-meta">
                    <span><code>{task.cron_expr}</code> {task.timezone}</span>
                    <span>·</span>
                    <span>
                      {task.enabled
                        ? t('schedules.next', { when: formatWhen(task.next_fire_at, locale, task.timezone) })
                        : t('schedules.paused')}
                    </span>
                  </div>
                  <div className="page-schedules__card-meta">
                    <span>{modelText(task, t)}</span>
                  </div>
                  {modelProblemText(task, t) && (
                    <p className="page-schedules__card-warn" role="note">{modelProblemText(task, t)}</p>
                  )}
                  <div className="page-schedules__card-meta">
                    <span>{t('schedules.last', { when: formatWhen(task.last_fire_at, locale, task.timezone) })}</span>
                  </div>
                  <div className="page-schedules__card-actions">
                    {/* A task saved before pinning resumes only once saved with a model. */}
                    <Button
                      size="compact"
                      onClick={() => toggle(task)}
                      disabled={!task.enabled && task.model_problem === 'unpinned'}
                      title={!task.enabled && task.model_problem === 'unpinned' ? t('schedules.resumeUnpinned') : undefined}
                    >
                      {task.enabled ? t('schedules.pause') : t('schedules.resume')}
                    </Button>
                    <Button size="compact" onClick={() => openEdit(task)}>
                      {t('schedules.edit')}
                    </Button>
                    <Button size="compact" variant="danger" onClick={() => setPendingDelete(task)}>
                      {t('schedules.delete')}
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>

      {formOpen && (
        <InfoModal title={editingID ? t('schedules.form.editTitle') : t('schedules.form.newTitle')} onClose={closeForm}>
          <form className="page-schedules__form" onSubmit={submit}>
            <label className="page-schedules__field">
              <span>{t('schedules.form.workingDir')} <em>{t('schedules.form.workingDirHint')}</em></span>
              <div className="page-schedules__dir-row">
                <input
                  type="text"
                  value={form.workingDir}
                  placeholder={t('schedules.form.workingDirPlaceholder')}
                  onChange={(e) => setField('workingDir', e.target.value)}
                />
                {app?.PickScheduleDir && (
                  <Button size="compact" onClick={browse}>{t('schedules.form.browse')}</Button>
                )}
              </div>
            </label>
            <label className="page-schedules__field">
              <span>{t('schedules.form.name')} <em>{t('schedules.form.optional')}</em></span>
              <input
                type="text"
                value={form.name}
                placeholder={t('schedules.form.namePlaceholder')}
                onChange={(e) => setField('name', e.target.value)}
              />
            </label>
            <label className="page-schedules__field">
              <span>{t('schedules.form.model')}</span>
              <select
                value={form.model}
                onChange={(e) => setField('model', e.target.value)}
              >
                <option value="">{defaultModel ? t('schedules.form.defaultModel', { model: defaultModel }) : t('schedules.form.default')}</option>
                {/* A pinned model this mode does not offer stays selectable, so the
                    dialog shows what the task holds rather than another model. */}
                {form.model && !models.some((m) => m.name === form.model) && (
                  <option value={form.model}>{t('schedules.form.modelUnavailable', { model: form.model })}</option>
                )}
                {models.map((m) => (
                  <option key={m.name} value={m.name}>
                    {m.provider_model && m.provider_model !== m.name ? `${m.name} — ${m.provider_model}` : m.name}
                  </option>
                ))}
              </select>
              <em>{t('schedules.form.modelHint')}</em>
            </label>
            <div className="page-schedules__field">
              <label htmlFor={`${fieldId}-prompt`}>{t('schedules.form.prompt')}</label>
              <textarea
                id={`${fieldId}-prompt`}
                ref={promptRef}
                rows={3}
                value={form.prompt}
                placeholder={t('schedules.form.promptPlaceholder')}
                onChange={(e) => setField('prompt', e.target.value)}
                {...invalidProps('prompt')}
              />
              {fieldError('prompt')}
            </div>
            <div className="page-schedules__field-row">
              <div className="page-schedules__field">
                <label htmlFor={`${fieldId}-cron`}>{t('schedules.form.cron')}</label>
                <input
                  id={`${fieldId}-cron`}
                  ref={cronRef}
                  type="text"
                  value={form.cronExpr}
                  placeholder="0 9 * * *"
                  onChange={(e) => setField('cronExpr', e.target.value)}
                  {...invalidProps('cronExpr')}
                />
                {fieldError('cronExpr')}
              </div>
              <div className="page-schedules__field">
                <label htmlFor={`${fieldId}-timezone`}>{t('schedules.form.timezone')}</label>
                <input
                  id={`${fieldId}-timezone`}
                  ref={timezoneRef}
                  type="text"
                  value={form.timezone}
                  placeholder="Asia/Shanghai"
                  onChange={(e) => setField('timezone', e.target.value)}
                  {...invalidProps('timezone')}
                />
                {fieldError('timezone')}
              </div>
            </div>
            <div className="page-schedules__preview" aria-live="polite">
              {nextRuns.length > 0 ? (
                <>
                  <span className="page-schedules__preview-label">
                    {t('schedules.form.nextRunsIn', { zone: check.timezone })}
                  </span>
                  <ul>
                    {nextRuns.map((when) => <li key={when}>{formatWhen(when, locale, check.timezone)}</li>)}
                  </ul>
                </>
              ) : (
                <span className="page-schedules__preview-hint">
                  {t('schedules.form.cronHint')}
                </span>
              )}
            </div>
            {/* The footer sticks to the bottom of the dialog, and a save error
                sits in it, so both stay in view however tall the form grows. */}
            <div className="modal__actions">
              {formError && <p className="page-schedules__form-error" role="alert">{formError}</p>}
              <Button onClick={closeForm} disabled={saving}>
                {t('shell.cancel')}
              </Button>
              <Button type="submit" variant="primary" busy={saving}>
                {editingID ? t('schedules.form.save') : t('schedules.form.create')}
              </Button>
            </div>
          </form>
        </InfoModal>
      )}

      {activeRun && (
        <ScheduleRunDetail app={app} run={activeRun} onClose={() => setOpenRunID(null)} />
      )}

      {pendingDelete && (
        <ConfirmModal
          title={t('schedules.deleteTitle')}
          confirmLabel={t('schedules.deleteConfirmLabel')}
          onCancel={() => setPendingDelete(null)}
          onConfirm={confirmDelete}
          message={(
            <>
              <p className="confirm-modal__message">
                {deleteBefore}<strong>{pendingDelete.name || pendingDelete.prompt || t('schedules.thisTask')}</strong>{deleteAfter}
              </p>
              <p className="confirm-modal__message page-schedules__confirm-warn">
                {t('schedules.deleteWarn')}
              </p>
            </>
          )}
        />
      )}
    </div>
  );
}
