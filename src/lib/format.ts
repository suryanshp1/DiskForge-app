import type { RiskTier, UnitMode } from './types';

export function formatBytes(bytes: number | undefined | null, unit: UnitMode = 'gb', decimals = 2): string {
  const val = Math.max(0, bytes ?? 0);
  if (val === 0) return '0 B';

  const base = unit === 'gb' ? 1000 : 1024;
  const labels = unit === 'gb' ? ['B', 'KB', 'MB', 'GB', 'TB'] : ['B', 'KiB', 'MiB', 'GiB', 'TiB'];

  let idx = Math.floor(Math.log(val) / Math.log(base));
  idx = Math.max(0, Math.min(idx, labels.length - 1));
  const scaled = val / Math.pow(base, idx);
  const d = idx === 0 ? 0 : scaled >= 100 ? 0 : scaled >= 10 ? 1 : decimals;
  return `${scaled.toFixed(d)} ${labels[idx]}`;
}

export function formatRelativeAge(unixSec: number | undefined): string {
  if (!unixSec || unixSec <= 0) return 'Unknown';
  const diff = Math.max(0, Math.floor(Date.now() / 1000) - unixSec);
  if (diff < 60) return 'Just now';
  if (diff < 3600) return `${Math.floor(diff / 60)}m ago`;
  if (diff < 86400) return `${Math.floor(diff / 3600)}h ago`;
  const days = Math.floor(diff / 86400);
  if (days < 30) return `${days}d ago`;
  if (days < 365) return `${Math.floor(days / 30)}mo ago`;
  return `${(days / 365).toFixed(1)}y ago`;
}

export function formatTimestamp(unixSec: number): string {
  if (!unixSec) return '-';
  return new Date(unixSec * 1000).toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function tierMeta(tier: RiskTier): {
  label: string;
  color: string;
  bg: string;
  border: string;
} {
  switch (tier) {
    case 'safe':
      return {
        label: 'Safe',
        color: '#34d399',
        bg: 'rgba(52, 211, 153, 0.12)',
        border: 'rgba(52, 211, 153, 0.30)',
      };
    case 'review':
      return {
        label: 'Review',
        color: '#fbbf24',
        bg: 'rgba(251, 191, 36, 0.12)',
        border: 'rgba(251, 191, 36, 0.30)',
      };
    case 'danger':
      return {
        label: 'Danger',
        color: '#f87171',
        bg: 'rgba(248, 113, 113, 0.14)',
        border: 'rgba(248, 113, 113, 0.34)',
      };
    case 'protected':
      return {
        label: 'Protected',
        color: '#94a3b8',
        bg: 'rgba(148, 163, 184, 0.14)',
        border: 'rgba(148, 163, 184, 0.30)',
      };
  }
}
