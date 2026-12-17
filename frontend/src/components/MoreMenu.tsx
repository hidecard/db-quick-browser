// Simple-UI ⋯ More menu (Smith, 2026-12-17: buttons cluttered).
// One primary action stays visible per screen; secondary/advanced actions
// live here, grouped by job with words. Destructive items are red and keep
// their existing confirm flows — nothing is removed, only regrouped.
import { useEffect, useRef, useState } from 'react';
import { Icon, type IconName } from './Icon';

export interface MoreItem {
  label: string;
  icon?: IconName;
  hint?: string;
  disabled?: boolean;
  /** Why disabled — shown as tooltip + suffix, never a dead item. */
  reason?: string;
  danger?: boolean;
  checked?: boolean;
  action?: () => void;
}

export interface MoreGroup {
  label?: string;
  items: MoreItem[];
}

export function MoreMenu({ label = 'More', groups, small }: {
  label?: string;
  groups: MoreGroup[];
  small?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return undefined;
    const onDoc = (e: MouseEvent) => {
      if (!ref.current?.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setOpen(false);
        ref.current?.querySelector<HTMLElement>('.more-btn')?.focus();
      }
    };
    document.addEventListener('mousedown', onDoc);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDoc);
      document.removeEventListener('keydown', onKey);
    };
  }, [open]);

  const onMenuKey = (e: React.KeyboardEvent) => {
    if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(e.key)) return;
    const items = [...(ref.current?.querySelectorAll<HTMLElement>('[role="menuitem"]:not(:disabled)') ?? [])];
    if (items.length === 0) return;
    e.preventDefault();
    const idx = items.indexOf(document.activeElement as HTMLElement);
    const next = e.key === 'Home' ? 0
      : e.key === 'End' ? items.length - 1
      : (idx + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length;
    items[next].focus();
  };

  return (
    <div className="more-wrap" ref={ref}>
      <button type="button" className={small ? 'btn small more-btn' : 'btn more-btn'}
        aria-haspopup="menu" aria-expanded={open} aria-label={`${label} actions`}
        title={`${label} actions`}
        onClick={() => setOpen((v) => !v)}>
        <Icon name="menu" size={15} /> {label}
      </button>
      {open && (
        <div className="more-drop" role="menu" aria-label={`${label} actions`} onKeyDown={onMenuKey}>
          {groups.map((g, gi) => (
            <div key={gi}>
              {g.label && <p className="menu-group">{g.label}</p>}
              {g.items.map((it) => (
                <button key={it.label} type="button" role="menuitem"
                  className={it.danger ? 'menu-item danger-item' : 'menu-item'}
                  disabled={it.disabled}
                  aria-checked={it.checked}
                  title={it.disabled && it.reason ? it.reason : undefined}
                  onClick={() => { setOpen(false); it.action?.(); }}>
                  <span className="menu-item-label">
                    {it.icon && <Icon name={it.icon} size={15} />} {it.label}
                    {it.checked && <span className="menu-item-reason"> — on</span>}
                    {it.disabled && it.reason && <span className="menu-item-reason"> — {it.reason}</span>}
                  </span>
                  {it.hint && <span className="menu-item-hint">{it.hint}</span>}
                </button>
              ))}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
