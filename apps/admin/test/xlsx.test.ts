import { describe, it, expect } from 'vitest';
import { writeFileSync } from 'node:fs';
import { unzipSync, strFromU8 } from 'fflate';
import { buildXlsx } from '../web/xlsx';

describe('Excel download', () => {
  it('writes a workbook with a title, a frozen header, numbers as numbers and coloured answers', () => {
    const data = buildXlsx({
      title: 'Элчин сайдын яаманд (виз)',
      table: [['№', 'Surname', 'Given name', 'Passport', 'Scholarship'], ['1', 'ERDENEBAYAR', 'ANKHBAYAR <&>', 'E3116337', '30'], ['2', 'GAADAMBA', 'BADAMLYANKHUA', '', '']],
      tones: [['none', 'none', 'none', 'none', 'good'], ['none', 'none', 'none', 'none', 'none']],
      numeric: [true, false, false, false, true], freezeCols: 2,
    }, 'Хэлний бэлтгэл · 2 мөр');
    writeFileSync('/tmp/et-test.xlsx', data);
    const files = unzipSync(data);
    expect(Object.keys(files)).toEqual(expect.arrayContaining(['[Content_Types].xml', 'xl/workbook.xml', 'xl/worksheets/sheet1.xml', 'xl/styles.xml']));
    const ws = strFromU8(files['xl/worksheets/sheet1.xml']);
    expect(ws).toContain('ANKHBAYAR &lt;&amp;&gt;');
    expect(ws).toContain('<c r="E4" s="3"><v>30</v></c>');
    expect(ws).toContain('state="frozen"');
    expect(ws).toContain('<autoFilter ref="A3:E5"/>');
  });
});
