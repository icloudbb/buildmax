import { useTheme } from '@buildmax/gui';
import { useEffect, useState } from 'react';
import { displayDiffPath, highlightDiffRows, parsePatchLines, patchHunks, statusGlyph } from '../lib/format';
import { LineDiff } from './LineDiff';
import { highlightToLines } from '../lib/highlight';
import { useT } from '../i18n';

const STATUS_KEY = {
  added: 'files.status.added',
  deleted: 'files.status.deleted',
  renamed: 'files.status.renamed',
};

// FilePatch renders one changed file's patch: a header and the syntax-highlighted
// diff rows. It is the shared content of both the Explorer's diff tab and the
// legacy inspector diff panel, so the two never diverge. Highlighting is
// per-hunk and swaps in once ready; the parsed patch renders immediately.
export function FilePatch({ file }) {
  const { theme } = useTheme();
  const t = useT();
  const [highlightedRows, setHighlightedRows] = useState(null);

  useEffect(() => {
    let cancelled = false;
    setHighlightedRows(null);
    if (!file || file.binary || !file.patch) return undefined;
    highlightDiffRows(parsePatchLines(file.patch), file.path, theme, highlightToLines)
      .then((rows) => { if (!cancelled) setHighlightedRows(rows); })
      .catch(() => {});
    return () => { cancelled = true; };
  }, [file, theme]);

  if (!file) return <p className="diff-drawer__empty">{t('files.selectChanged')}</p>;

  return (
    <>
      <div className="diff-drawer__viewer-header">
        <span className={`diff-drawer__status diff-drawer__status--${file.status}`}>
          {statusGlyph(file.status)}
        </span>
        <span className="diff-drawer__viewer-path">{displayDiffPath(file)}</span>
        <span className="diff-drawer__viewer-kind">{t(STATUS_KEY[file.status] ?? 'files.status.modified')}</span>
      </div>
      {file.binary ? (
        <p className="diff-drawer__empty">{t('files.binaryChanged')}</p>
      ) : file.patch ? (
        // The same renderer as an approval's proposed change, so a change
        // reads alike before and after it is made.
        <div className="diff-code">
          <LineDiff hunks={patchHunks(highlightedRows ?? parsePatchLines(file.patch))} label={displayDiffPath(file)} />
          {file.truncated && <div className="diff-code__truncated">{t('files.diffTruncated')}</div>}
        </div>
      ) : (
        <p className="diff-drawer__empty">{t('files.noTextDiff')}</p>
      )}
    </>
  );
}
