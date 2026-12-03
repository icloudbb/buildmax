import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import { ThemeProvider } from '@buildmax/gui';
import { FilePatch } from './FilePatch';

// Highlighting swaps in later; the parsed rows are what this checks.
vi.mock('../lib/highlight', () => ({ highlightToLines: () => new Promise(() => {}) }));

afterEach(cleanup);

describe('FilePatch', () => {
  it('shows hunks with a marker on every changed line and no Git headers', () => {
    const file = {
      path: 'src/main.go', status: 'modified', additions: 1, deletions: 1,
      patch: 'diff --git a/src/main.go b/src/main.go\nindex 111..222 100644\n--- a/src/main.go\n+++ b/src/main.go\n@@ -1,2 +1,2 @@\n-hello\n+hello, world\n package main\n',
    };
    render(<ThemeProvider><FilePatch file={file} /></ThemeProvider>);
    const table = screen.getByRole('table', { name: 'src/main.go' });
    expect(table.textContent).not.toMatch(/diff --git|index 111/);
    const rows = screen.getAllByRole('row');
    expect(rows.map((r) => r.textContent)).toEqual(['1−hello', '1+hello, world', '22 package main']);
  });
});
