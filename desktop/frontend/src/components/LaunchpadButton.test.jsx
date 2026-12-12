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
    expect(screen.queryByRole('menuitem', { name: 'Remove applications…' })).toBeNull();
    fireEvent.click(screen.getByRole('menuitem', { name: 'Add website…' }));
    const dialog = await screen.findByRole('dialog', { name: 'Add a website' });
    fireEvent.change(screen.getByLabelText('Address'), { target: { value: 'example.test' } });
    fireEvent.change(screen.getByLabelText('Name (optional)'), { target: { value: 'Example' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    await waitFor(() => expect(bridge.AddLaunchpadEntry).toHaveBeenCalledWith('Example', 'https://example.test', []));
    await waitFor(() => expect(dialog.isConnected).toBe(false));
  });

  it('removes an entry from a dialog', async () => {
    await openMenu([{ id: 'e1', name: 'Docs', target: 'https://docs.test' }]);
    fireEvent.click(await screen.findByRole('menuitem', { name: 'Remove applications…' }));
    await screen.findByRole('dialog', { name: 'Remove from Launchpad' });
    fireEvent.click(screen.getByRole('button', { name: 'Remove Docs' }));
    await waitFor(() => expect(bridge.RemoveLaunchpadEntry).toHaveBeenCalledWith('e1'));
  });
});
