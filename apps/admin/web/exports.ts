// Taking a list out of the dashboard (Excel, CSV, a copied table). The server is asked first: it refuses everyone but
// managers and admins (accountants: their finance reports) and writes down who took what (backend crm/exports.go).
import { useQuery } from '@tanstack/react-query';
import { canExport } from '../shared/perms';
import { api, ApiError } from './api';
import { useToast } from './components/ui';
import { useCustomersText } from './customersText';
import { saveXlsx } from './finance';
import { useMe } from './lib';

export type ExportFormat = 'xlsx' | 'csv' | 'copy' | 'json';

/** finance: a report accountants make too. `run` makes the file only after the server's yes. */
export function useExport(finance = false) {
  const persona = useMe().data?.persona;
  const toast = useToast();
  const x = useCustomersText();
  const allowed = !!persona && canExport(persona, finance);
  const run = async (what: string, format: ExportFormat, rows: number, make: () => unknown): Promise<boolean> => {
    try {
      await api.post('/api/exports', { what, format, rows, finance });
      await make();
      return true;
    } catch (e) {
      toast(e instanceof ApiError && e.code === 'export_forbidden' ? x.downloads.refused : (e as Error).message, 'error');
      return false;
    }
  };
  /** saveXlsx, asked about first. The table's first row is its head. */
  const save: (...args: Parameters<typeof saveXlsx>) => Promise<boolean> = (file, title, subtitle, table) =>
    run([title, subtitle].filter(Boolean).join(' · '), 'xlsx', Math.max(0, table.length - 1), () => saveXlsx(file, title, subtitle, table));
  return { allowed, run, save };
}

export interface ExportRow { at: string; by: string; what: string; format: ExportFormat; rows: number }
export const useExports = () => useQuery({ queryKey: ['exports'], queryFn: () => api.get<{ items: ExportRow[] }>('/api/exports') });
