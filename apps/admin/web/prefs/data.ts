/** A student (or other record) the person starred. The name is kept so the list shows without asking the server. */
export interface Star { et: number; id: number; name: string }
/** A place in the dashboard kept in the sidebar: a student, a spreadsheet view, a report, a folder. */
export interface Pin { path: string; label: string; kind: 'student' | 'view' | 'report' | 'folder' | 'page' }

export interface DataPrefs {
  /** Private: never part of a look (see PRIVATE in applyLook.ts). */
  stars?: Star[];
  pins?: Pin[];
  notes?: import('../home/marks').HomeNote[];
  checks?: import('../home/marks').Check[];
}
