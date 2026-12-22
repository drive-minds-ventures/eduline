// Deterministic, accessible color palette for dynamic training levels (1A–6B, etc.)
// and semantic tones shared across lanes, badges, calendar events, and the training sheet.

export const UNPLACED_COLOR = '#64748b';

const LEVEL_FAMILY_COLORS: Record<number, string> = {
  1: '#4f46e5', // Indigo
  2: '#0d9488', // Teal
  3: '#16a34a', // Emerald
  4: '#d97706', // Amber
  5: '#e11d48', // Rose
  6: '#7c3aed', // Violet
};

const FALLBACK_PALETTE = ['#4f46e5', '#0d9488', '#16a34a', '#d97706', '#e11d48', '#7c3aed'];

/** Returns a deterministic accent color for a dynamic training level code (e.g. 1A, 2B, 3A). */
export function levelColor(levelCode?: string | null, sortOrder?: number): string {
  const code = (levelCode || '').trim();
  if (!code) {
    if (typeof sortOrder === 'number' && Number.isFinite(sortOrder) && sortOrder >= 0) {
      return FALLBACK_PALETTE[Math.floor(sortOrder) % FALLBACK_PALETTE.length];
    }
    return UNPLACED_COLOR;
  }
  const digitMatch = /^(\d)/.exec(code);
  if (digitMatch) {
    const family = Number(digitMatch[1]);
    if (LEVEL_FAMILY_COLORS[family]) return LEVEL_FAMILY_COLORS[family];
  }
  let hash = 0;
  for (let i = 0; i < code.length; i++) hash = (hash * 31 + code.charCodeAt(i)) >>> 0;
  return FALLBACK_PALETTE[hash % FALLBACK_PALETTE.length];
}

/** Semantic tone for attendance percentages across lists, badges, and Excel exports. */
export function attendanceTone(rate: number | null | undefined): 'good' | 'bad' | 'wait' | 'none' {
  if (rate == null || Number.isNaN(rate)) return 'none';
  if (rate < 0.7) return 'bad';
  if (rate < 0.8) return 'wait';
  return 'good';
}

/** True when a dynamic level is Level 3 or higher (e.g. 3A, 3B, 4A, 5, 6B) — study-abroad candidate. */
export function isReadyForAbroadLevel(levelCode?: string | null): boolean {
  const m = /^(\d+)/.exec((levelCode || '').trim());
  return !!m && Number(m[1]) >= 3;
}
