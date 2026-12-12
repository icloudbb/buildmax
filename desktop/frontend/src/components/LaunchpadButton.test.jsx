import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { LaunchpadButton } from './LaunchpadButton';

const bridge = {
  ListLaunchpadEntries: vi.fn(),
  LaunchEntry: vi.fn(() => Promise.resolve()),
  AddLaunchpadEntry: vi.fn(() => Promise.resolve()),
  RemoveLaunchpadEntry: vi.fn(() => Promise.resolve()),
  PickLaunchpadTarget: vi.fn(() => Promise.resolve('')),
};

vi.mock('../lib/app', () => ({ getApp: () => bridge }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

async function openMenu(entries) {
  bridge.ListLaunchpadEntries.mockResolvedValue(entries);
  render(<LaunchpadButton />);
  await waitFor(() => expect(bridge.ListLaunchpadEntries).toHaveBeenCalled());
  fireEvent.click(screen.getByRole('button', { name: 'Launchpad' }));
  return screen.getByRole('menu', { name: 'Launchpad' });
}

describe('LaunchpadButton', () => {
  it('lists entries as menu items and launches the chosen one', async () => {
    await openMenu([{ id: 'e1', name: 'Docs', target: 'https://docs.test' }]);
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Docs' }));
    expect(bridge.LaunchEntry).toHaveBeenCalledWith('e1');
    expect(screen.queryByRole('menu')).toBeNull();
  });

  it('adds a website from a dialog, defaulting a bare host to https', async () => {
    await openMenu([]);
    expect(screen.queryByRole('menuitem', { name: 'Remove apps and websites…' })).toBeNull();
    fireEvent.click(screen.getByRole('menuitem', { name: 'Add website…' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add a website' });
    fireEvent.change(screen.getByLabelText('Address'), { target: { value: 'example.test' } });
    fireEvent.change(screen.getByLabelText('Name (optional)'), { target: { value: 'Example' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(bridge.AddLaunchpadEntry).toHaveBeenCalledWith('Example', 'https://example.test', []));
    await waitFor(() => expect(dialog.isConnected).toBe(false));
  });

  it('refuses an address that is not a website', async () => {
    await openMenu([]);
    fireEvent.click(screen.getByRole('menuitem', { name: 'Add website…' }));
    await screen.findByRole('dialog', { name: 'Add a website' });
    fireEvent.change(screen.getByLabelText('Address'), { target: { value: 'not a url' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    expect(await screen.findByText('Enter a website address, such as example.com.')).toBeTruthy();
    expect(bridge.AddLaunchpadEntry).not.toHaveBeenCalled();
  });

  it('removes an entry from a dialog', async () => {
    await openMenu([{ id: 'e1', name: 'Docs', target: 'https://docs.test' }]);
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Remove apps and websites…' }));
    await screen.findByRole('dialog', { name: 'Remove from Launchpad' });
    fireEvent.click(screen.getByRole('button', { name: 'Remove Docs' }));
    await waitFor(() => expect(bridge.RemoveLaunchpadEntry).toHaveBeenCalledWith('e1'));
  });

  it('keeps focus in the dialog as entries are removed', async () => {
    await openMenu([
      { id: 'e1', name: 'Docs', target: 'https://docs.test' },
      { id: 'e2', name: 'Wiki', target: 'https://wiki.test' },
    ]);
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Remove apps and websites…' }));
    await screen.findByRole('dialog', { name: 'Remove from Launchpad' });

    bridge.ListLaunchpadEntries.mockResolvedValue([{ id: 'e2', name: 'Wiki', target: 'https://wiki.test' }]);
    const docs = screen.getByRole('button', { name: 'Remove Docs' });
    docs.focus();
    fireEvent.click(docs);
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Remove Wiki' })));

    bridge.ListLaunchpadEntries.mockResolvedValue([]);
    fireEvent.click(screen.getByRole('button', { name: 'Remove Wiki' }));
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Done' })));
  });
});
