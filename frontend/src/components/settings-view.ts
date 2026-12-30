import { icons } from '../icons';
import type { AppInfo, Settings } from '../types';
import { escapeHtml } from '../utils/dom';

export interface SettingsViewProps {
  settings: Settings;
  appInfo: AppInfo | null;
  syncing: boolean;
  lastSyncMessage: string;
}

export function renderSettingsView(props: SettingsViewProps): string {
  const { settings, appInfo } = props;

  return `
    <section class="settings-view">
      <header class="view-header">
        <div>
          <h1 class="view-title">Settings</h1>
          <p class="view-subtitle">Keep it simple. Everything saves to this device first.</p>
        </div>
      </header>

      <form id="settings-form" class="settings-stack" autocomplete="off">
        <div class="settings-card">
          <h2 class="settings-section-title">Calendar</h2>

          <div class="setting-row">
            <div class="setting-info">
              <span class="setting-label">Default calendar system</span>
              <span class="setting-desc">Switch anytime with the sidebar button or pressing C.</span>
            </div>
            <div class="segmented" role="group" aria-label="Default calendar system">
              <button type="button" class="seg-btn${settings.calendar_system === 'gregorian' ? ' is-active' : ''}" data-setting-cal="gregorian">Gregorian</button>
              <button type="button" class="seg-btn${settings.calendar_system === 'ethiopian' ? ' is-active' : ''}" data-setting-cal="ethiopian">Ethiopian</button>
            </div>
            <input type="hidden" name="calendar_system" value="${settings.calendar_system}" />
          </div>

          <div class="setting-row">
            <div class="setting-info">
              <span class="setting-label">Show secondary calendar dates</span>
              <span class="setting-desc">Subtle companion date on day cells and headings.</span>
            </div>
            <label class="switch">
              <input type="checkbox" name="show_secondary_calendar"${settings.show_secondary_calendar ? ' checked' : ''} />
              <span class="switch-slider"></span>
            </label>
          </div>

          <div class="setting-row">
            <div class="setting-info">
              <span class="setting-label">Week starts on</span>
              <span class="setting-desc">Used in the calendar grid.</span>
            </div>
            <select name="week_starts_on" class="input input-compact">
              <option value="1"${settings.week_starts_on === 1 ? ' selected' : ''}>Monday</option>
              <option value="0"${settings.week_starts_on === 0 ? ' selected' : ''}>Sunday</option>
            </select>
          </div>
        </div>

        <div class="settings-card">
          <h2 class="settings-section-title">Appearance</h2>

          <div class="setting-row">
            <div class="setting-info">
              <span class="setting-label">Theme</span>
              <span class="setting-desc">Calm warm paper light mode or soft slate dark mode.</span>
            </div>
            <div class="segmented" role="group" aria-label="Theme">
              <button type="button" class="seg-btn${settings.theme === 'light' ? ' is-active' : ''}" data-setting-theme="light">Light</button>
              <button type="button" class="seg-btn${settings.theme === 'dark' ? ' is-active' : ''}" data-setting-theme="dark">Dark</button>
              <button type="button" class="seg-btn${settings.theme === 'system' ? ' is-active' : ''}" data-setting-theme="system">System</button>
            </div>
            <input type="hidden" name="theme" value="${settings.theme}" />
          </div>
        </div>

        <div class="settings-card">
          <h2 class="settings-section-title">Local Storage &amp; Backup</h2>

          <div class="setting-row setting-row-stack">
            <div class="info-grid">
              <div class="info-item">
                <span class="info-label">Database path</span>
                <code class="info-code">${escapeHtml(appInfo?.db_path ?? '—')}</code>
              </div>
              <div class="info-item">
                <span class="info-label">Stored tasks</span>
                <span class="info-val">${appInfo?.task_count ?? 0}</span>
              </div>
              <div class="info-item">
                <span class="info-label">Version</span>
                <span class="info-val">${escapeHtml(appInfo?.version ?? '0.1.0')}</span>
              </div>
            </div>
          </div>

          <div class="setting-row">
            <div class="setting-info">
              <span class="setting-label">Export JSON backup</span>
              <span class="setting-desc">Download a plain copy of all local tasks and settings.</span>
            </div>
            <button type="button" class="btn btn-secondary" data-action="export-backup">
              ${icons.download}
              <span>Export JSON Backup</span>
            </button>
          </div>

          <div class="setting-row">
            <div class="setting-info">
              <span class="setting-label">Restore from backup</span>
              <span class="setting-desc">Adds back tasks and lists that are missing. Tasks you have now are not changed.</span>
            </div>
            <button type="button" class="btn btn-secondary" data-action="import-backup">Choose backup file</button>
          </div>
        </div>

        <div class="settings-card">
          <h2 class="settings-section-title">Cloud Sync (Supabase)</h2>
          <p class="settings-card-desc">Optional. Your app works completely offline without this. Add your free-plan Supabase credentials to sync across Windows and Android.</p>

          <div class="settings-fields">
            <label class="field">
              <span class="field-label">Supabase Project URL</span>
              <input
                type="url"
                name="supabase_url"
                class="input"
                placeholder="https://your-project.supabase.co"
                value="${escapeHtml(settings.supabase_url)}"
              />
            </label>

            <label class="field">
              <span class="field-label">Anon Public Key</span>
              <input
                type="password"
                name="supabase_anon_key"
                class="input"
                placeholder="eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9…"
                value="${escapeHtml(settings.supabase_anon_key)}"
              />
            </label>

            <label class="field">
              <span class="field-label">Account Email</span>
              <input
                type="email"
                name="supabase_user_email"
                class="input"
                placeholder="you@example.com"
                value="${escapeHtml(settings.supabase_user_email)}"
              />
            </label>
          </div>

          <div class="settings-actions">
            <button type="submit" class="btn btn-primary">Save Settings</button>
            <button
              type="button"
              class="btn btn-secondary"
              data-action="save-and-sync"
              ${props.syncing ? 'disabled' : ''}
            >
              ${icons.sync}
              <span>${props.syncing ? 'Syncing…' : 'Save &amp; Sync Now'}</span>
            </button>
            ${
              props.lastSyncMessage
                ? `<span class="sync-status">${escapeHtml(props.lastSyncMessage)}</span>`
                : appInfo?.last_sync_at
                  ? `<span class="sync-status">Last synced: ${escapeHtml(appInfo.last_sync_at)}</span>`
                  : `<span class="sync-status">${appInfo?.sync_configured ? 'Configured' : 'Offline only (sync not configured)'}</span>`
            }
          </div>
        </div>
      </form>
    </section>
  `;
}

export function extractSettingsFromForm(form: HTMLFormElement, current: Settings): Settings {
  const data = new FormData(form);
  const cal = String(data.get('calendar_system') ?? current.calendar_system);
  const theme = String(data.get('theme') ?? current.theme);
  const weekStarts = Number(data.get('week_starts_on') ?? current.week_starts_on);
  const showSecondaryInput = form.querySelector<HTMLInputElement>('input[name="show_secondary_calendar"]');

  return {
    calendar_system: cal === 'ethiopian' ? 'ethiopian' : 'gregorian',
    show_secondary_calendar: showSecondaryInput ? showSecondaryInput.checked : current.show_secondary_calendar,
    week_starts_on: weekStarts === 0 ? 0 : 1,
    theme: theme === 'dark' || theme === 'system' ? theme : 'light',
    supabase_url: String(data.get('supabase_url') ?? '').trim(),
    supabase_anon_key: String(data.get('supabase_anon_key') ?? '').trim(),
    supabase_user_email: String(data.get('supabase_user_email') ?? '').trim(),
  };
}
