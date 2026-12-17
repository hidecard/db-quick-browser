import { useRef } from 'react';
import { useFocusTrap } from '../lib/focusTrap';

// Moved verbatim from App.tsx (monolith split).
export function OnboardingDialog({ onDismiss, onConnect, onDataFile }: {
  onDismiss(): void; onConnect(): void; onDataFile(): void;
}) {
  const boxRef = useRef<HTMLDivElement | null>(null);
  useFocusTrap(boxRef);
  return (
    <div className="modal-backdrop onboard-backdrop" onClick={onDismiss}>
      <div ref={boxRef} className="modal onboard" role="dialog" aria-modal="true" aria-label="Getting started"
        onClick={(e) => e.stopPropagation()}>
        <div className="modal-body">
          <h2>Welcome to Database Engineering Studio</h2>
          <p className="muted">Three steps to your data — everything stays on this machine.</p>
          <div className="onboard-steps">
            <div className="onboard-step">
              <span className="step-num" aria-hidden="true">1</span>
              <h4>Connect</h4>
              <p>Add a SQLite file, MySQL, PostgreSQL, SQL Server or Oracle profile — or Redis / MongoDB in their Explore browsers. Passwords go to the OS keyring.</p>
            </div>
            <div className="onboard-step">
              <span className="step-num" aria-hidden="true">2</span>
              <h4>Browse</h4>
              <p>Pick a table in the sidebar. Filter, sort, pin columns and edit cells safely — every write shows an SQL preview first.</p>
            </div>
            <div className="onboard-step">
              <span className="step-num" aria-hidden="true">3</span>
              <h4>Query &amp; tools</h4>
              <p>Run SQL in the SQL Runner (Ctrl+T), search every table (Ctrl+Shift+F), or open Tools for notebooks, data quality, geo maps and data files.</p>
            </div>
          </div>
          <div className="toolbar wrap">
            <button className="btn primary" onClick={onConnect}>Add a connection</button>
            <button className="btn" onClick={onDataFile}>Open a data file</button>
            <span className="sp" />
            <button className="btn" onClick={onDismiss}>Skip for now</button>
          </div>
          <p className="hint">Press Ctrl+K any time to search tables, columns and every tool. This guide will not show again (reopen it from Ctrl+K).</p>
        </div>
      </div>
    </div>
  );
}
