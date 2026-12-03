/**
 * University Finder dataset (generated into src/data/universities/ by scripts/import-universities.mjs).
 * Screens go through the hooks in ./hooks.ts; this file only loads and caches the JSON.
 */
import { detailLoaders } from './universities/details';
import { banners, logos } from './universities/images';
import type { UniField, University, UniversityDetail, UniProgram } from './types';

// require() keeps TypeScript from inferring types for the large JSON literals.
const index = require('./universities/index.json') as { generated: string; universities: University[] };
export const uniFields = require('./universities/fields.json') as Record<string, UniField>;

export const universities = index.universities;
/** Date the guide data was compiled ("2026-10-22"). */
export const universitiesUpdated = index.generated;

const byId = new Map(universities.map((u) => [u.id, u]));
export const findUniversity = (id: string | undefined) => (id ? (byId.get(id) ?? null) : null);

const details = new Map<string, UniversityDetail>();

/** Parses a university's detail file on first use, then caches it. */
export function loadUniversityDetail(id: string | undefined): UniversityDetail | null {
  if (!id) return null;
  const hit = details.get(id);
  if (hit) return hit;
  const load = detailLoaders[id];
  if (!load) return null;
  const d = load() as UniversityDetail;
  details.set(id, d);
  return d;
}

/** Program ids are `${universityId}~${index}`. */
export function findProgram(programId: string | undefined): { program: UniProgram; university: University } | null {
  if (!programId) return null;
  const [uid, i] = programId.split('~');
  const university = findUniversity(uid);
  const program = loadUniversityDetail(uid)?.programs[Number(i)];
  return university && program ? { program, university } : null;
}

export const universityLogo = (slug: string): number | undefined => logos[slug];
export const universityBanner = (slug: string): number | undefined => banners[slug];
