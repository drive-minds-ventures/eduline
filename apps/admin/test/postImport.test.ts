import { describe, expect, it } from 'vitest';

import { linesOf, markdownFromPages, pickCover, type PdfItem } from '../web/screens/postImportCore';

/** A text piece as pdf.js gives it: size from the transform, y growing upwards. */
const t = (str: string, x: number, y: number, size = 11): PdfItem => ({ str, transform: [size, 0, 0, size, x, y], width: str.length * size * 0.5, height: size });

/** Lines of one size set from the top, `lead` apart. */
function page(rows: [string, number?, number?][]): PdfItem[] {
  let y = 800;
  return rows.flatMap(([str, size = 11, gapAfter]) => {
    const it = t(str, 72, y, size);
    y -= gapAfter ?? size * 1.3;
    return [it];
  });
}

describe('PDF to a post', () => {
  it('joins pieces on one line with spaces and orders lines top to bottom', () => {
    const lines = linesOf([t('дэлхий', 140, 700), t('Сайн', 72, 720), t('Сайн уу', 72, 700.5)]);
    expect(lines.map((l) => l.text)).toEqual(['Сайн', 'Сайн уу дэлхий']);
  });

  it('finds the title, headings, paragraphs and lists, and drops page numbers and repeated footers', () => {
    const p1 = page([
      ['Элсэлтийн заавар 2027', 22, 34],
      ['Энэ заавар нь Солонгосын их сургуульд', 11],
      ['элсэх алхмуудыг тайлбарлана.', 11, 26],
      ['Бүрдүүлэх бичиг баримт', 15, 22],
      ['• Гадаад паспорт', 11],
      ['• Дипломын хуулбар ба', 11],
      ['дүнгийн хуудас', 11],
      ['• 4 хувь цээж зураг', 11, 26],
      ['1', 9],
      ['Eduline · eduline.mn', 9],
    ]);
    const p2 = page([
      ['Хугацаа', 15, 22],
      ['1. Өргөдөл илгээх: 3-р сар', 11],
      ['2. Ярилцлага: 4-р сар', 11, 26],
      ['Асуух зүйл байвал зөвлөхтэйгөө', 11],
      ['холбогдоорой.', 11, 26],
      ['2', 9],
      ['Eduline · eduline.mn', 9],
    ]);
    const p3 = page([['Гэрээний нөхцөл энд бичигдэнэ.', 11, 26], ['3', 9], ['Eduline · eduline.mn', 9]]);
    const r = markdownFromPages([linesOf(p1), linesOf(p2), linesOf(p3)]);
    expect(r.title).toBe('Элсэлтийн заавар 2027');
    expect(r.summary).toBe('Энэ заавар нь Солонгосын их сургуульд элсэх алхмуудыг тайлбарлана.');
    expect(r.body).toBe([
      'Энэ заавар нь Солонгосын их сургуульд элсэх алхмуудыг тайлбарлана.',
      '',
      '### Бүрдүүлэх бичиг баримт',
      '',
      '- Гадаад паспорт',
      '- Дипломын хуулбар ба дүнгийн хуудас',
      '- 4 хувь цээж зураг',
      '',
      '### Хугацаа',
      '',
      '1. Өргөдөл илгээх: 3-р сар',
      '2. Ярилцлага: 4-р сар',
      '',
      'Асуух зүйл байвал зөвлөхтэйгөө холбогдоорой.',
      '',
      'Гэрээний нөхцөл энд бичигдэнэ.',
    ].join('\n'));
  });

  it('keeps a scanned page as its picture and mends words broken across lines', () => {
    const r = markdownFromPages([
      linesOf(page([['Оюутны виз авахад шаард-', 11], ['лагатай зүйлс жагсаав.', 11]])),
      { scan: 'posts/a/b.jpg' },
    ]);
    expect(r.body).toBe('Оюутны виз авахад шаардлагатай зүйлс жагсаав.\n\n![Хуудас 2](posts/a/b.jpg)');
  });
});

describe('Word to a post', () => {
  it('turns bold short lines into headings, takes the first as the title, and keeps lists together', async () => {
    const { joinBlocks, refineBlocks } = await import('../web/screens/postImportCore');
    const r = refineBlocks(['**Элсэлтийн заавар 2027**', 'Энэ заавар **дэлгэрэнгүй** тайлбарлана.', '**Бүрдүүлэх бичиг баримт**',
      '- Гадаад паспорт', '- Цээж зураг', '**Анхаар: энэ бол бүтэн өгүүлбэр.**']);
    expect(r.title).toBe('Элсэлтийн заавар 2027');
    expect(joinBlocks(r.blocks)).toBe('Энэ заавар **дэлгэрэнгүй** тайлбарлана.\n\n### Бүрдүүлэх бичиг баримт\n\n- Гадаад паспорт\n- Цээж зураг\n\n**Анхаар: энэ бол бүтэн өгүүлбэр.**');
  });
});

describe('PDF tables', () => {
  it('reads aligned columns as a table, even with narrow gaps', () => {
    const row = (y: number, a: string, b: string) => [t(a, 40, y, 12), t(b, 130, y, 12)];
    const lines = linesOf([...row(700, 'Сургууль', 'Төлбөр'), ...row(682, 'Seoul National', '₩4,000,000'), ...row(664, 'Hanyang', '₩4,500,000')]);
    expect(markdownFromPages([lines]).body).toBe('| Сургууль | Төлбөр |\n| --- | --- |\n| Seoul National | ₩4,000,000 |\n| Hanyang | ₩4,500,000 |');
  });
});

describe('PDF edge cases', () => {
  it('keeps a number that ends a two-line title, and drops a header repeated on two pages', () => {
    const p1 = page([['Eduline · Гарын авлага', 9, 20], ['Солонгост суралцах заавар', 22, 26], ['2027', 22, 34], ['Энэ бол эхний догол мөр.', 11]]);
    const p2 = page([['Eduline · Гарын авлага', 9, 20], ['Хоёр дахь хуудасны текст.', 11]]);
    const r = markdownFromPages([linesOf(p1), linesOf(p2)]);
    expect(r.title).toBe('Солонгост суралцах заавар 2027');
    expect(r.body).toBe('Энэ бол эхний догол мөр.\n\nХоёр дахь хуудасны текст.');
  });
});

describe('PDF pictures', () => {
  const ops = { save: 1, restore: 2, transform: 3, images: [4] };
  const a4 = { width: 595, height: 842 };
  it('finds a picture from its transform and leaves out icons and backgrounds', async () => {
    const { findImages } = await import('../web/screens/postImportCore');
    const rects = findImages(
      [1, 3, 4, 2, 1, 3, 4, 2, 1, 3, 4, 2],
      [[], [400, 0, 0, 130, 100, 500], [], [], [], [10, 0, 0, 10, 50, 700], [], [], [], [595, 0, 0, 842, 0, 0], [], []],
      ops, a4);
    expect(rects).toEqual([{ x0: 100, y0: 500, x1: 500, y1: 630 }]); // the 10×10 icon and the full-page background are out
  });

  it('drops a logo repeated on every page and puts pictures among the lines by their top', async () => {
    const { dropRepeatedImages, withImages, markdownFromPages } = await import('../web/screens/postImportCore');
    const logo = { x0: 40, y0: 800, x1: 120, y1: 830 };
    const photo = { x0: 100, y0: 500, x1: 500, y1: 700 };
    expect(dropRepeatedImages([[logo, photo], [logo]])).toEqual([[photo], []]);
    const lines = linesOf(page([['Эхний догол мөр.', 11, 300], ['Дараагийн догол мөр.', 11]])); // y 800, then 500
    const body = markdownFromPages([withImages(lines, [{ rect: { ...photo, y1: 650 }, key: 'posts/a/photo.jpg' }])]).body;
    expect(body).toBe('Эхний догол мөр.\n\n![](posts/a/photo.jpg)\n\nДараагийн догол мөр.');
  });
});

describe('cover', () => {
  it('moves a banner that opens the document to the cover', () => {
    expect(pickCover('Эхний догол мөр.\n\n![](posts/a/banner.jpg)\n\n### Гарчиг\n\nТекст.'))
      .toEqual({ cover: 'posts/a/banner.jpg', body: 'Эхний догол мөр.\n\n### Гарчиг\n\nТекст.' });
  });
  it('keeps a picture further down in the text, and skips scanned pages', () => {
    const body = 'Нэг.\n\n### Гарчиг\n\n![](posts/a/photo.jpg)';
    expect(pickCover(body)).toEqual({ cover: 'posts/a/photo.jpg', body });
    const long = 'Нэг.\n\nХоёр.\n\nГурав.\n\nДөрөв.\n\n![](posts/a/photo.jpg)';
    expect(pickCover(long)).toEqual({ cover: 'posts/a/photo.jpg', body: long });
    expect(pickCover('Текст.\n\n![Хуудас 2](posts/a/scan.jpg)')).toEqual({ cover: null, body: 'Текст.\n\n![Хуудас 2](posts/a/scan.jpg)' });
  });
});
