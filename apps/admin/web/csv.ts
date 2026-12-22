/** Minimal RFC 4180 CSV parser (handles UTF-8 BOM, CRLF/LF, quotes, escaped quotes, embedded newlines). */
export function parseCSV(input: string, maxRows = 500): { rows: string[][]; truncated: boolean } {
  const src = input.charCodeAt(0) === 0xfeff ? input.slice(1) : input;
  const rows: string[][] = [];
  let row: string[] = [];
  let field = '';
  let inQuotes = false;
  let truncated = false;

  const pushRow = (r: string[]) => {
    if (!r.some((c) => c !== '')) return true;
    if (rows.length >= maxRows) {
      truncated = true;
      return false;
    }
    rows.push(r);
    return true;
  };

  for (let i = 0; i < src.length; i++) {
    const ch = src[i];
    if (inQuotes) {
      if (ch === '"') {
        if (src[i + 1] === '"') { field += '"'; i++; }
        else inQuotes = false;
      } else {
        field += ch;
      }
      continue;
    }
    if (ch === '"' && field === '') {
      inQuotes = true;
    } else if (ch === ',') {
      row.push(field);
      field = '';
    } else if (ch === '\r' || ch === '\n') {
      if (ch === '\r' && src[i + 1] === '\n') i++;
      row.push(field);
      field = '';
      if (!pushRow(row)) break;
      row = [];
    } else {
      field += ch;
    }
  }
  if (!truncated && (field !== '' || row.length > 0)) {
    row.push(field);
    pushRow(row);
  }
  return { rows, truncated };
}
