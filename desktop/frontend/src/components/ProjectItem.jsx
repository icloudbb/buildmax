import { useEffect, useState } from 'react';
import {
  ChevronDownIcon, ChevronRightIcon, Menu, MenuItem, MoreIcon, PinIcon, PlusIcon, useLocale,
} from '@buildmax/gui';
import { formatSessionMeta } from '../lib/format';
import { AttentionDot } from './TabBar';
import { useT } from '../i18n';

export const SESSION_PAGE_SIZE = 10;

export function ProjectItem({ project, sessions, isActive, selectedSessionId, onSelectSession, onNewChat, onRename, onDelete, onClearSessions, onRenameSession, onDeleteSession, onPinSession, waitingSessions, waiting = false }) {
  const t = useT();
  const { locale } = useLocale();
  const [expanded, setExpanded] = useState(isActive);
  const [renaming, setRenaming] = useState(false);
  const [renameValue, setRenameValue] = useState(project.name);
  const [showAllSessions, setShowAllSessions] = useState(false);
  const [renamingSessionId, setRenamingSessionId] = useState(null);
  const [sessionRenameValue, setSessionRenameValue] = useState('');

  useEffect(() => { if (isActive) setExpanded(true); }, [isActive]);
  useEffect(() => { setRenameValue(project.name); }, [project.name]);

  function startRename() {
    setRenaming(true);
    setRenameValue(project.name);
  }

  async function submitRename() {
    const trimmed = renameValue.trim();
    setRenaming(false);
    if (trimmed && trimmed !== project.name) await onRename(project.id, trimmed);
  }

  function onRenameKeyDown(e) {
    if (e.key === 'Enter') submitRename();
    if (e.key === 'Escape') { setRenaming(false); setRenameValue(project.name); }
  }

  function handleDelete() {
    onDelete(project.id);
  }

  function handleClearSessions() {
    onClearSessions(sessions);
  }

  function startSessionRename(session) {
    setRenamingSessionId(session.id);
    setSessionRenameValue(session.title?.trim() || t('chat.untitled'));
  }

  async function submitSessionRename(session) {
    const trimmed = sessionRenameValue.trim();
    setRenamingSessionId(null);
    if (trimmed && trimmed !== session.title) await onRenameSession(session.id, trimmed);
  }

  function onSessionRenameKeyDown(e, session) {
    if (e.key === 'Enter') submitSessionRename(session);
    if (e.key === 'Escape') {
      setRenamingSessionId(null);
      setSessionRenameValue('');
    }
  }

  function handleSessionDelete(session) {
    onDeleteSession(session.id);
  }

  function handleSessionPin(session) {
    onPinSession(session.id, !session.pinned);
  }

  return (
    <div className="sidebar__project">
      <div className={`sidebar__row${isActive ? ' sidebar__row--current' : ''}`}>
        <button
          type="button"
          className="sidebar__row-main"
          onClick={() => !renaming && setExpanded((e) => !e)}
          aria-expanded={expanded}
          title={project.default_workspace}
        >
          <span className="sidebar__row-icon">{expanded ? <ChevronDownIcon /> : <ChevronRightIcon />}</span>
          {renaming ? (
            <input
              className="sidebar__rename-input"
              value={renameValue}
              onChange={(e) => setRenameValue(e.target.value)}
              onBlur={submitRename}
              onKeyDown={onRenameKeyDown}
              onClick={(e) => e.stopPropagation()}
              // The field replaces the label on the user's Rename action, whose
              // menu item unmounts; focus must follow into the field.
              // eslint-disable-next-line jsx-a11y/no-autofocus
              autoFocus
            />
          ) : (
            <span className="sidebar__row-label">{project.name}</span>
          )}
          {waiting && !renaming && <AttentionDot />}
        </button>

        <div className="sidebar__row-actions">
          <Menu
            className="sidebar__row-menu"
            label={t('home.project.options')}
            trigger={(props) => (
              <button
                {...props}
                type="button"
                className="sidebar__icon-btn"
                title={t('home.project.options')}
                aria-label={t('home.project.options')}
              >
                <MoreIcon />
              </button>
            )}
          >
            <MenuItem onSelect={startRename}>{t('shell.rename')}</MenuItem>
            <MenuItem tone="danger" onSelect={handleClearSessions}>{t('home.project.clearSessions')}</MenuItem>
            <MenuItem tone="danger" onSelect={handleDelete}>{t('home.deleteProject.title')}</MenuItem>
          </Menu>
          <button
            type="button"
            className="sidebar__icon-btn"
            onClick={onNewChat}
            title={t('home.project.newChat')}
            aria-label={t('home.project.newChatIn', { name: project.name })}
          >
            <PlusIcon />
          </button>
        </div>
      </div>

      {expanded && (
        <div className="sidebar__project-body">
          {(showAllSessions ? sessions : sessions.slice(0, SESSION_PAGE_SIZE)).map((s) => (
            <div
              key={s.id}
              className={`sidebar__row sidebar__row--nested${s.id === selectedSessionId ? ' sidebar__row--active' : ''}`}
            >
              {renamingSessionId === s.id ? (
                <input
                  className="sidebar__rename-input"
                  value={sessionRenameValue}
                  onChange={(e) => setSessionRenameValue(e.target.value)}
                  onBlur={() => submitSessionRename(s)}
                  onKeyDown={(e) => onSessionRenameKeyDown(e, s)}
                  // As above: focus follows the Rename action into the field.
                  // eslint-disable-next-line jsx-a11y/no-autofocus
                  autoFocus
                />
              ) : (
                <button
                  type="button"
                  className="sidebar__row-main"
                  onClick={() => onSelectSession(s.id)}
                  aria-current={s.id === selectedSessionId ? 'true' : undefined}
                  title={s.title || t('chat.untitled')}
                >
                  {s.pinned && <span className="sidebar__row-pin" aria-label={t('home.session.pinned')}><PinIcon /></span>}
                  <span className="sidebar__row-label">{s.title?.trim() || t('chat.untitled')}</span>
                  {waitingSessions?.has(s.id) && <AttentionDot />}
                  <span className="sidebar__row-meta">{formatSessionMeta(s.created_at, t, locale)}</span>
                </button>
              )}
              <div className="sidebar__row-actions">
                <Menu
                  className="sidebar__row-menu"
                  label={t('home.session.options')}
                  trigger={(props) => (
                    <button
                      {...props}
                      type="button"
                      className="sidebar__icon-btn"
                      title={t('home.session.options')}
                      aria-label={t('home.session.options')}
                    >
                      <MoreIcon />
                    </button>
                  )}
                >
                  <MenuItem onSelect={() => handleSessionPin(s)}>
                    {s.pinned ? t('home.session.unpin') : t('home.session.pin')}
                  </MenuItem>
                  <MenuItem onSelect={() => startSessionRename(s)}>{t('shell.rename')}</MenuItem>
                  <MenuItem tone="danger" onSelect={() => handleSessionDelete(s)}>{t('shell.delete')}</MenuItem>
                </Menu>
              </div>
            </div>
          ))}
          {!showAllSessions && sessions.length > SESSION_PAGE_SIZE && (
            <button
              type="button"
              className="sidebar__row sidebar__row--nested sidebar__row--more"
              onClick={() => setShowAllSessions(true)}
            >
              {t('shell.showMore', { count: sessions.length - SESSION_PAGE_SIZE })}
            </button>
          )}
        </div>
      )}
    </div>
  );
}

// --- CreateProjectModal ---
