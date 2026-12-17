import { Icon } from './Icon';
import type { Cell, Profile } from '../lib/api';
import { driverShort } from '../lib/profile';

// Moved verbatim from App.tsx (monolith split).
export function ColorPill({ profile }: { profile: Profile }) {
  const cls = profile.color === 'prod' ? 'pill prod' : profile.color === 'staging' ? 'pill stage' : 'pill local';
  const label = profile.color === 'prod' ? 'PROD' : profile.color === 'staging' ? 'STAGING' : 'LOCAL';
  return <span className={cls}>{label}{profile.readOnly ? ' · RO' : ''}</span>;
}

export function SshPill({ profile }: { profile: Profile }) {
  if (!profile.sshEnabled) return null;
  return <span className="pill ssh" title={`SSH tunnel via ${profile.sshHost}`}>SSH</span>;
}

export function DriverPill({ driver }: { driver: string }) {
  return <span className="pill driver">{driverShort(driver)}</span>;
}

export function CellView({ cell, isFK }: { cell: Cell; isFK: boolean }) {
  if (cell.kind === 'null') return <span className="null">NULL</span>;
  if (cell.kind === 'bytes') {
    return <span className="blob" title={`${cell.size ?? 0} bytes`}>{cell.preview}… ({cell.size} B)</span>;
  }
  const text = cell.preview ?? cell.value;
  if (isFK) return <span className="fk" title="Foreign key">{text} <Icon name="arrow-up-right" size={11} /></span>;
  if (cell.kind === 'json') return <span className="json-cell" title={cell.value}>{text}</span>;
  if (cell.kind === 'bool') return <span className="badge bool-badge">{text}</span>;
  return <span title={cell.preview ? cell.value : undefined}>{text}</span>;
}
