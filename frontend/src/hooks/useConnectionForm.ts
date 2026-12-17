import type { Dispatch, SetStateAction } from 'react';
import { defaultPort, driverLabel, emptyProfile, fileBaseName, isRemote, isSqlServer, normalizeProfile, type Tab } from '../lib/profile';
import { api, errorMessage, type Profile, type SSHKeyInfo } from '../lib/api';

export interface useConnectionFormDeps {
  form: Profile;
  setForm: Dispatch<SetStateAction<Profile>>;
  setUrlInput: Dispatch<SetStateAction<string>>;
  setUrlNote: Dispatch<SetStateAction<string>>;
  changeTab: (next: Tab) => void;
  setError: Dispatch<SetStateAction<string>>;
  urlInput: string;
  setBusy: Dispatch<SetStateAction<boolean>>;
  sshKeyInfo: SSHKeyInfo | null;
  setNotice: Dispatch<SetStateAction<string>>;
  refreshProfiles: (silent?: boolean) => Promise<Profile[]>;
  setFormTouched: Dispatch<SetStateAction<boolean>>;
  highlightId: number | null;
  setHighlightId: Dispatch<SetStateAction<number | null>>;
}

// Moved verbatim from App.tsx (monolith split); behaviour unchanged.
export function useConnectionForm(deps: useConnectionFormDeps) {
  const { form, setForm, setUrlInput, setUrlNote, changeTab, setError, urlInput, setBusy, sshKeyInfo, setNotice, refreshProfiles, setFormTouched, highlightId, setHighlightId } = deps;
  // --- Connection form ---

  const setDriver = (driver: string) => {
    setForm((f) => ({
      ...f,
      driver,
      port: isRemote(driver) ? defaultPort(driver) : f.port,
      tlsMode: isRemote(driver) && !f.tlsMode ? 'preferred' : f.tlsMode,
      schema: driver === 'postgres' ? (f.schema && f.schema !== 'dbo' ? f.schema : 'public')
        : driver === 'sqlserver' ? (f.schema && f.schema !== 'public' ? f.schema : 'dbo')
          : driver === 'oracle' ? (f.schema === 'public' || f.schema === 'dbo' ? '' : f.schema)
            : f.schema,
      database: driver === 'redis' && !/^\d+$/.test(f.database) ? '0' : f.database,
      sshEnabled: isSqlServer(driver) ? f.sshEnabled : false,
    }));
  };

  const setColor = (color: string) => {
    setForm((f) => ({ ...f, color, readOnly: color === 'prod' ? true : f.readOnly }));
  };

  const resetForm = () => {
    setForm(emptyProfile());
    setUrlInput('');
    setUrlNote('');
  };

  const editProfile = (p: Profile) => {
    setForm({
      ...normalizeProfile(p),
      password: '',
      draftToken: '',
      sshPassword: '',
      sshKeyPassphrase: '',
      sshClearKeyPassphrase: false,
      tlsMode: isRemote(p.driver) && !p.tlsMode ? 'preferred' : p.tlsMode,
      schema: p.driver === 'postgres' && !p.schema ? 'public' : p.driver === 'sqlserver' && !p.schema ? 'dbo' : p.schema,
    });
    setUrlInput('');
    setUrlNote('');
    changeTab('conn');
  };

  const browseSQLite = async () => {
    setError('');
    try {
      const path = await api.PickSQLiteFile();
      if (!path) return; // user cancelled
      setForm((f) => ({ ...f, path, name: f.name || fileBaseName(path) }));
    } catch (e) {
      setError(errorMessage(e));
    }
  };

  const fillFromURL = async () => {
    if (!urlInput.trim()) return;
    setBusy(true);
    setError('');
    try {
      const draft = await api.ParseConnectionURL(urlInput.trim());
      const d = draft.profile;
      setForm((f) => ({
        ...f,
        ...d,
        id: f.id,
        name: d.name || f.name,
        group: d.group || f.group,
        // Keep the existing saved password when editing and the URL had
        // none; a URL password arrives via draftToken, never in the form.
        // A pasted URL says nothing about SSH: keep the form's tunnel setup.
        sshEnabled: f.sshEnabled, sshHost: f.sshHost, sshPort: f.sshPort,
        sshUser: f.sshUser, sshKeyPath: f.sshKeyPath,
        sshHostKeyPolicy: f.sshHostKeyPolicy, sshPassword: f.sshPassword,
        sshHasPassword: f.sshHasPassword,
        sshKeyPassphrase: f.sshKeyPassphrase, sshHasKeyPassphrase: f.sshHasKeyPassphrase,
        sshClearKeyPassphrase: f.sshClearKeyPassphrase,
        hasPassword: f.id !== 0 && !draft.passwordSet ? f.hasPassword : d.hasPassword,
        secretRef: f.id !== 0 && !draft.passwordSet ? f.secretRef : d.secretRef,
        createdAt: f.id !== 0 ? f.createdAt : d.createdAt,
        lastUsedAt: f.id !== 0 ? f.lastUsedAt : d.lastUsedAt,
        password: '',
        draftToken: draft.draftToken,
        port: d.port || defaultPort(d.driver),
        tlsMode: isRemote(d.driver) && !d.tlsMode ? 'preferred' : d.tlsMode,
        schema: d.driver === 'postgres' && !d.schema ? 'public' : d.driver === 'sqlserver' && !d.schema ? 'dbo' : d.schema,
        readOnly: d.color === 'prod' ? true : d.readOnly,
      }));
      setUrlNote(
        draft.passwordSet
          ? 'The password from this URL will be stored in the OS keyring when you save.'
          : 'No password in this URL — enter one below if needed.',
      );
      setUrlInput(''); // the pasted URL contains the password; don't keep it
    } catch (e) {
      setError(`Could not parse the connection URL: ${errorMessage(e)}`);
    } finally {
      setBusy(false);
    }
  };

  const sshProblems = (): string[] => {
    if (!form.sshEnabled || !isSqlServer(form.driver)) return [];
    const out: string[] = [];
    if (!form.sshHost.trim()) out.push('SSH host is required');
    if (!form.sshUser.trim()) out.push('SSH user is required');
    if (!(form.sshPort >= 1 && form.sshPort <= 65535)) out.push('SSH port must be 1–65535');
    if (sshKeyInfo?.encrypted && !form.sshHasKeyPassphrase && !(form.sshKeyPassphrase ?? '').trim()) {
      out.push('SSH key is passphrase-protected — enter its passphrase');
    }
    return out;
  };

  const formProblems = (): string[] => {
    const out: string[] = [];
    if (!form.name.trim()) out.push('Name is required');
    if (form.driver === 'sqlite' && !form.path.trim()) out.push('SQLite file path is required');
    if (form.driver !== 'sqlite' && !form.host.trim()) out.push('Host is required');
    return [...out, ...sshProblems()];
  };

  /** Delete the stored SSH key passphrase (saved profiles) or just the
   * typed one (unsaved). The stored value is never shown. */
  const clearSshKeyPassphrase = async () => {
    if (form.id && form.sshHasKeyPassphrase) {
      setBusy(true); setError('');
      try {
        const saved = await api.ClearSSHKeyPassphrase(form.id);
        setForm((f) => ({
          ...f, sshHasKeyPassphrase: saved.sshHasKeyPassphrase,
          sshKeyPassphrase: '', sshClearKeyPassphrase: false,
        }));
        setNotice('Stored SSH key passphrase cleared');
        await refreshProfiles();
      } catch (e) {
        setError(errorMessage(e));
      } finally {
        setBusy(false);
      }
    } else {
      setForm((f) => ({ ...f, sshKeyPassphrase: '', sshClearKeyPassphrase: true }));
    }
  };

  const testConnection = async () => {
    setFormTouched(true);
    const problems = formProblems();
    if (problems.length > 0) { setError(problems.join(' · ')); return; }
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const r = await api.TestConnection(form);
      const summary = r.serverVersion
        ? `${driverLabel(form.driver)} ${r.serverVersion} · ${r.durationMs} ms`
        : r.message;
      setNotice(`${summary}${r.readOnly ? ' · read-only' : ''}`);
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const saveProfile = async () => {
    setFormTouched(true);
    const problems = formProblems();
    if (problems.length > 0) { setError(problems.join(' · ')); return; }
    setBusy(true);
    setError('');
    try {
      const saved = await api.SaveProfile({
        ...form,
        readOnly: form.color === 'prod' ? true : form.readOnly,
      });
      setForm({ ...normalizeProfile(saved), password: '', draftToken: '', sshPassword: '', sshKeyPassphrase: '', sshClearKeyPassphrase: false });
      setUrlInput('');
      setUrlNote('');
      setNotice(`Saved profile: ${saved.name}`);
      await refreshProfiles();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };

  const deleteProfile = async (p: Profile) => {
    try {
      await api.DeleteProfile(p.id);
      if (form.id === p.id) resetForm();
      if (highlightId === p.id) setHighlightId(null);
      await refreshProfiles();
    } catch (e) {
      setError(errorMessage(e));
    }
  };
  return { setDriver, setColor, resetForm, editProfile, browseSQLite, fillFromURL, sshProblems, formProblems, clearSshKeyPassphrase, testConnection, saveProfile, deleteProfile };
}
