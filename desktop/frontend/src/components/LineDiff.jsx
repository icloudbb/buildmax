import { Fragment } from 'react';

const MARKER = { add: '+', del: '−', context: ' ' };

// LineDiff renders hunks of rows: line numbers, a +/− marker on every changed
// line so the meaning never rests on color alone, and the text with its
// whitespace intact. Rows come from lib/linediff for a proposed change, or
// from a Git patch (lib/format's patchHunks), whose rows may carry syntax
// tokens. numbers is false when the texts are fragments, not whole files, so
// their line numbers would point at the wrong lines.
export function LineDiff({ hunks, numbers = true, label }) {
  return (
    <div className={`line-diff${numbers ? '' : ' line-diff--plain'}`} role="table" aria-label={label}>
      {hunks.map((hunk, h) => (
        <Fragment key={h}>
          {h > 0 && (
            <div className="line-diff__row line-diff__row--gap" role="row">
              <span className="line-diff__text" role="cell">⋯</span>
            </div>
          )}
          {hunk.rows.map((row, i) => (
            <div key={i} className={`line-diff__row line-diff__row--${row.kind}`} role="row">
              {numbers && <span className="line-diff__num" role="cell">{row.oldLine ?? ''}</span>}
              {numbers && <span className="line-diff__num" role="cell">{row.newLine ?? ''}</span>}
              <span className="line-diff__marker" role="cell">{MARKER[row.kind]}</span>
              <code className="line-diff__text" role="cell">
                {row.tokens?.length
                  ? row.tokens.map((tok, j) => <span key={j} style={{ color: tok.color }}>{tok.content}</span>)
                  : (row.text || ' ')}
              </code>
            </div>
          ))}
        </Fragment>
      ))}
    </div>
  );
}
