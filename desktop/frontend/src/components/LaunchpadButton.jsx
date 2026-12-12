import { useCallback, useEffect, useId, useRef, useState } from 'react';
import {
  BaseModal, Button, Field, Input, Menu, MenuItem, MenuSection, MenuSeparator, RocketIcon,
} from '@buildmax/gui';
import { getApp } from '../lib/app';
import { useT } from '../i18n';

// LaunchpadButton is a global status-bar control: a menu of user-defined
// quick-launch applications. Choosing an entry hands its target to the OS via
// the Go backend; entries are stored on the Go side (launchpad.json), so they
// survive independent of the webview cache and are shared across every window.
// Typing a website's address or removing entries needs a form, which a menu
// cannot hold, so each opens a dialog.
export function LaunchpadButton() {
  const t = useT();
  const [entries, setEntries] = useState([]);
  const [dialog, setDialog] = useState(null); // 'url' | 'remove' | null

  const reload = useCallback(async () => {
    const app = getApp();
    if (!app?.ListLaunchpadEntries) return;
    try {
      setEntries(await app.ListLaunchpadEntries() ?? []);
    } catch {
      /* leave the last known list in place */
    }
  }, []);

  useEffect(() => { reload(); }, [reload]);

  const launch = useCallback(async (id) => {
    const app = getApp();
    if (!app?.LaunchEntry) return;
    try {
      await app.LaunchEntry(id);
    } catch {
      /* the app may have moved or been removed; nothing more to do here */
    }
  }, []);

  const remove = useCallback(async (id) => {
    const app = getApp();
    if (!app?.RemoveLaunchpadEntry) return;
    try {
      await app.RemoveLaunchpadEntry(id);
      await reload();
    } catch {
      /* ignore */
    }
  }, [reload]);

  const addApp = useCallback(async () => {
    const app = getApp();
    if (!app?.PickLaunchpadTarget || !app?.AddLaunchpadEntry) return;
    try {
      const target = await app.PickLaunchpadTarget();
      if (target) {
        await app.AddLaunchpadEntry('', target, []);
        await reload();
      }
    } catch {
      /* the picker was cancelled or failed; nothing to add */
    }
  }, [reload]);

  return (
    <>
      <Menu
        className="launchpad-menu"
        anchorClassName="launchpad"
        placement="above"
        label={t('launchpad.title')}
        trigger={(props) => (
          <button
            {...props}
            type="button"
            className="workspace-statusbar__btn"
            title={t('launchpad.title')}
            aria-label={t('launchpad.title')}
          >
            <span aria-hidden><RocketIcon /></span>
          </button>
        )}
      >
        {entries.length === 0 ? (
          <MenuSection><span className="launchpad-empty">{t('launchpad.empty')}</span></MenuSection>
        ) : (
          entries.map((e) => (
            <MenuItem key={e.id} onSelect={() => launch(e.id)}>
              <span className="launchpad-menu__name" title={e.target}>{e.name}</span>
            </MenuItem>
          ))
        )}
        <MenuSeparator />
        <MenuItem onSelect={addApp}>{t('launchpad.addApp')}</MenuItem>
        <MenuItem onSelect={() => setDialog('url')}>{t('launchpad.addURL')}</MenuItem>
        {entries.length > 0 && (
          <MenuItem onSelect={() => setDialog('remove')}>{t('launchpad.manage')}</MenuItem>
        )}
      </Menu>
      {dialog === 'url' && (
        <AddWebsiteModal onClose={() => setDialog(null)} onAdded={reload} />
      )}
      {dialog === 'remove' && (
        <RemoveEntriesModal entries={entries} onRemove={remove} onClose={() => setDialog(null)} />
      )}
    </>
  );
}

// A website is an http(s) URL with a dotted host, localhost, or an IP literal,
// and no spaces; a sentence typed into the field is not one.
function isWebsite(target) {
  if (/\s/.test(target)) return false;
  try {
    const url = new URL(target);
    const host = url.hostname;
    const named = host.includes('.') || host === 'localhost' || host.startsWith('[');
    return (url.protocol === 'http:' || url.protocol === 'https:') && named;
  } catch {
    return false;
  }
}

function AddWebsiteModal({ onClose, onAdded }) {
  const t = useT();
  const titleId = useId();
  const [name, setName] = useState('');
  const [address, setAddress] = useState('');
  const [failed, setFailed] = useState(false);
  const [invalid, setInvalid] = useState(false);

  async function submit(e) {
    e?.preventDefault?.();
    const app = getApp();
    let target = address.trim();
    if (!target || !app?.AddLaunchpadEntry) return;
    // A bare host is meant as a website; default it to https so the OS opens it
    // in the browser rather than treating it as a file path.
    if (!/^[a-z][a-z0-9+.-]*:\/\//i.test(target)) target = `https://${target}`;
    // Refused here rather than handed to the OS, which would open nothing.
    if (!isWebsite(target)) {
      setInvalid(true);
      return;
    }
    try {
      await app.AddLaunchpadEntry(name.trim(), target, []);
      await onAdded();
      onClose();
    } catch {
      setFailed(true);
    }
  }

  return (
    <BaseModal open title={t('launchpad.addURLTitle')} titleId={titleId} onClose={onClose}>
      <form className="modal__body" onSubmit={submit}>
        <Field id="launchpad-url" label={t('launchpad.address')} error={invalid ? t('launchpad.invalidAddress') : failed ? t('launchpad.addFailed') : undefined}>
          <Input
            placeholder="https://…"
            value={address}
            onChange={(ev) => { setAddress(ev.target.value); setFailed(false); setInvalid(false); }}
            data-autofocus
          />
        </Field>
        <Field id="launchpad-name" label={t('launchpad.name')}>
          <Input value={name} onChange={(ev) => setName(ev.target.value)} />
        </Field>
        <div className="modal__actions">
          <Button onClick={onClose}>{t('shell.cancel')}</Button>
          <Button variant="primary" type="submit" disabled={!address.trim()}>{t('launchpad.add')}</Button>
        </div>
      </form>
    </BaseModal>
  );
}

function RemoveEntriesModal({ entries, onRemove, onClose }) {
  const t = useT();
  const titleId = useId();
  const listRef = useRef(null);
  const doneRef = useRef(null);
  // The row whose Remove had focus: once it is gone, focus moves to the row
  // now in its place, else the one above, else Done -- never to the page.
  const removedAt = useRef(null);
  useEffect(() => {
    if (removedAt.current === null) return;
    const buttons = listRef.current?.querySelectorAll('button') ?? [];
    const next = buttons[Math.min(removedAt.current, buttons.length - 1)] ?? doneRef.current;
    removedAt.current = null;
    next?.focus();
  }, [entries]);
  return (
    <BaseModal open title={t('launchpad.manageTitle')} titleId={titleId} onClose={onClose}>
      <div className="modal__body">
        {entries.length === 0 ? (
          <p className="launchpad-empty">{t('launchpad.empty')}</p>
        ) : (
          <ul className="launchpad-manage" ref={listRef}>
            {entries.map((e, index) => (
              <li key={e.id} className="launchpad-manage__row">
                <span className="launchpad-manage__name" title={e.target}>{e.name}</span>
                <Button
                  size="compact"
                  variant="danger"
                  aria-label={t('launchpad.removeEntry', { name: e.name })}
                  onClick={() => {
                    removedAt.current = index;
                    onRemove(e.id);
                  }}
                >
                  {t('launchpad.remove')}
                </Button>
              </li>
            ))}
          </ul>
        )}
        <div className="modal__actions">
          <Button ref={doneRef} onClick={onClose}>{t('launchpad.done')}</Button>
        </div>
      </div>
    </BaseModal>
  );
}
