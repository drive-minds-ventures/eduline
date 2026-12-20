/**
 * Reading a label table by a value the server sent (a status, a kind, a relation).
 *
 * The server serves older builds of the app for months and may add a value this build has never heard of
 * ("Old app versions" in the root AGENTS.md). `table[value].label` crashes the screen then; `metaFor` gives the
 * fallback instead. Use it for every table keyed by something from the API.
 */
export function metaFor<V>(table: Record<string, V>, value: string | null | undefined, fallback: V): V {
  return value != null && Object.prototype.hasOwnProperty.call(table, value) ? table[value] : fallback;
}

/** The tag for a status this build doesn't know: shown plainly, never an error. */
export const unknownTag = { label: 'Бусад', tone: 'neutral' } as const;
