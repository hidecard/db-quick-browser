import type { Dispatch, SetStateAction } from 'react';
import { Suspense } from 'react';
import { MAX_AUTO_RECONNECTS, reconnectBackoffMs, type SessionInfo, type UpdateInfo } from '../lib/api';
import { Icon } from './Icon';
import { UpdateBanner } from './lazyViews';

export interface MainBannersProps {
  updateInfo: UpdateInfo | null;
  setUpdateInfo: Dispatch<SetStateAction<UpdateInfo | null>>;
  connLost: { message: string; attempt: number; retrying: boolean } | null;
  session: SessionInfo | null;
  manualReconnect: () => void;
  reconnectTimer: { current: number | undefined };
  setConnLost: Dispatch<SetStateAction<{ message: string; attempt: number; retrying: boolean } | null>>;
  readOnly: boolean;
  error: string;
  notice: string;
  setError: Dispatch<SetStateAction<string>>;
  setNotice: Dispatch<SetStateAction<string>>;
}

// Moved verbatim from App.tsx (monolith split); UI/behaviour unchanged.
export function MainBanners(props: MainBannersProps) {
  const { updateInfo, setUpdateInfo, connLost, session, manualReconnect, reconnectTimer, setConnLost, readOnly, error, notice, setError, setNotice } = props;
  return (
    <>
          {updateInfo && (
            <Suspense fallback={null}><UpdateBanner info={updateInfo} onDismiss={() => setUpdateInfo(null)} /></Suspense>
          )}
          {connLost && session && (
            <div className="reconnect-banner" role="alert">
              <span>
                <Icon name="warn" size={16} className="warn" /> <b>Connection lost — {session.profileName}.</b>{' '}
                {connLost.retrying
                  ? 'Reconnecting…'
                  : connLost.attempt < MAX_AUTO_RECONNECTS
                    ? `Auto-reconnect attempt ${connLost.attempt + 1} of ${MAX_AUTO_RECONNECTS} in ${reconnectBackoffMs(connLost.attempt) / 1000}s. Reads will refresh; writes are never replayed.`
                    : 'Automatic reconnect gave up — check the server/network, then reconnect manually. Writes are never replayed.'}
              </span>
              <span className="sp" />
              <button className="btn primary" disabled={connLost.retrying} onClick={manualReconnect}>
                {connLost.retrying ? 'Reconnecting…' : 'Reconnect now'}
              </button>
              <button className="btn" aria-label="Dismiss connection-lost banner"
                onClick={() => { window.clearTimeout(reconnectTimer.current); setConnLost(null); }}>
                Dismiss
              </button>
            </div>
          )}
          {readOnly && (
            <div className="banner">
              <Icon name="lock" size={15} /> <b>Read-only — {session?.profileName}</b> · Editing and deleting are disabled on this connection (locked at the database session level).
            </div>
          )}
          {session?.routingNote && (
            <div className="banner" role="status">
              <Icon name="warn" size={15} className="warn" /> {session.routingNote}
            </div>
          )}
          {(error || notice) && (
            <div className="toasts" aria-live="polite">
              {error && (
                <div className="toast error" role="alert">
                  <span>{error}</span>
                  <button aria-label="Dismiss error" onClick={() => setError('')}><Icon name="x" size={14} /></button>
                </div>
              )}
              {notice && (
                <div className="toast notice" role="status">
                  <Icon name="check" size={15} className="ok" /><span>{notice}</span>
                  <button aria-label="Dismiss notice" onClick={() => setNotice('')}><Icon name="x" size={14} /></button>
                </div>
              )}
            </div>
          )}
    </>
  );
}
