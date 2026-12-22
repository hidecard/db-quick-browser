import type { ReactNode } from 'react';
import { Icon, type IconName } from './Icon';

/** Shared loading / empty / error states (UI clarity pass, 2026-12-22).
 *  One consistent look everywhere instead of plain "Loading…" / "No …" hints:
 *  spinner + label for loading, icon + title + next-step CTA for empty,
 *  alert + optional retry for errors. Behaviour/safety unchanged. */

export function LoadingState({ label, skeleton = false }: { label: string; skeleton?: boolean }) {
  if (skeleton) {
    return (
      <div className="skeleton-wrap" role="status" aria-busy="true" aria-label={label}>
        <p className="state-loading-label"><span className="spinner" aria-hidden="true" /> {label}</p>
        <div className="skeleton skeleton-title" aria-hidden="true" />
        <div className="skeleton skeleton-toolbar" aria-hidden="true" />
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className="skeleton skeleton-row" aria-hidden="true" style={{ width: `${92 - (i % 4) * 9}%` }} />
        ))}
      </div>
    );
  }
  return (
    <p className="hint state-loading" role="status" aria-busy="true">
      <span className="spinner" aria-hidden="true" /> {label}
    </p>
  );
}

export function EmptyState({ icon = 'info', title, hint, action, compact = false }: {
  icon?: IconName;
  title: string;
  hint?: string;
  action?: ReactNode;
  compact?: boolean;
}) {
  return (
    <div className={compact ? 'empty-state compact' : 'empty-state'}>
      <div className="empty-icon" aria-hidden="true"><Icon name={icon} size={compact ? 28 : 40} /></div>
      <h2>{title}</h2>
      {hint && <p>{hint}</p>}
      {action && <div className="empty-actions">{action}</div>}
    </div>
  );
}

export function ErrorState({ message, onRetry, retryLabel = 'Try again' }: {
  message: string;
  onRetry?: () => void;
  retryLabel?: string;
}) {
  if (!message) return null;
  return (
    <div className="error-box state-error" role="alert">
      <span className="state-error-text"><Icon name="warn" size={15} /> {message}</span>
      {onRetry && (
        <button type="button" className="btn small" onClick={onRetry}>
          <Icon name="refresh" size={14} /> {retryLabel}
        </button>
      )}
    </div>
  );
}
