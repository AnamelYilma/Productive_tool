import type { Stats } from '../types';

export function renderStatsBar(stats: Stats, label?: string): string {
  const total = stats.total || stats.done + stats.left;
  const pct = total > 0 ? Math.min(100, Math.round((stats.done / total) * 100)) : 0;

  return `
    <div class="stats-bar" aria-label="Progress summary">
      <div class="stats-meta">
        ${label ? `<span class="stats-label">${label}</span>` : ''}
        <span class="stat-pill stat-done"><strong>${stats.done}</strong> done</span>
        <span class="stat-pill stat-left"><strong>${stats.left}</strong> left</span>
        ${stats.overdue > 0 ? `<span class="stat-pill stat-overdue"><strong>${stats.overdue}</strong> overdue</span>` : ''}
      </div>
      <div class="stats-track" role="progressbar" aria-valuenow="${pct}" aria-valuemin="0" aria-valuemax="100">
        <div class="stats-fill" style="width: ${pct}%"></div>
      </div>
    </div>
  `;
}
