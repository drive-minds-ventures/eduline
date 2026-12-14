import type { PostKind } from '../../shared/appapi';

/**
 * Example posts staff can start from (the post editor's «Загвар» menu). Each shows the formatting the app
 * draws: headings, bold, lists, a table, a quote, a link. Sample text only: staff replace it with the real
 * facts. Mongolian is what students read; English is for staff working in English (Korean falls back to it).
 */
export type PostTemplate = { id: string; kind: PostKind; name: string; hint: string; title: string; summary: string; body: string };

const mn: PostTemplate[] = [
  {
    id: 'news',
    kind: 'news',
    name: 'Мэдээ, зарлал',
    hint: 'Шинэ мэдээ, хугацаа, хийх алхмууд',
    title: 'Өвлийн ээлжийн бүртгэл эхэллээ',
    summary: 'Бүртгэл 1-р сарын 10 хүртэл үргэлжилнэ.',
    body: `Хамгийн чухал мэдээллээ **эхний өгүүлбэрт** бичнэ: юу болж байгаа, хэнд хамаатай вэ.

## Гол мэдээлэл

- **Огноо:** 2027.01.15
- **Байршил:** Eduline оффис, Улаанбаатар
- **Хэнд:** Хэлний бэлтгэлийн оюутнууд

## Юу хийх вэ

1. Аппын **Сургалт** хэсгийг нээнэ.
2. Ангиа сонгоно.
3. Бүртгүүлэх хүсэлт илгээнэ.

> Анхаар: бүртгэл 1-р сарын 10-нд хаагдана.

Дэлгэрэнгүйг [Eduline-ийн сайтаас](https://eduline.mn) уншаарай.`,
  },
  {
    id: 'guide',
    kind: 'blog',
    name: 'Заавар, зөвлөгөө',
    hint: 'Алхам алхмаар тайлбар, хүснэгт',
    title: 'D-2 визийн бичиг баримтаа хэрхэн бэлдэх вэ?',
    summary: 'Ямар баримт хэрэгтэй, хаанаас авах, юуг анхаарах вэ.',
    body: `Энэ зааварт визийн бичиг баримтаа **алхам алхмаар** бэлдэхийг тайлбарлана.

## Танд хэрэгтэй зүйлс

| Бичиг баримт | Хаанаас авах |
| --- | --- |
| Гадаад паспорт | Иргэний бүртгэлийн газар |
| Дүнгийн хуулбар | Төгссөн сургууль |
| Санхүүгийн баталгаа | Банк |

## Алхмууд

1. **Баримтаа цуглуулна.** Хуулбарыг нотариатаар баталгаажуулна.
2. **Өргөдлөө бөглөнө.** Паспорт дээрх шигээ латинаар бичнэ.
3. **Зөвлөхтэйгөө шалгуулна.** Аппын **Чат**-аар илгээнэ.

## Зөвлөгөө

- _Эрт эхлээрэй:_ баримт бүрдүүлэхэд 2–3 долоо хоног болно.
- Бүх баримтаа нэг хавтсанд хадгална.

> Шаардлага элчин сайдын яамнаас хамаарч өөрчлөгдөж болно.`,
  },
  {
    id: 'event',
    kind: 'news',
    name: 'Арга хэмжээ',
    hint: 'Огноо, хөтөлбөр, бүртгүүлэх',
    title: 'EDU POP-UP: сургуулиа сонгох семинар',
    summary: 'Үнэгүй семинар · 1-р сарын 20 · Улаанбаатар',
    body: `**Огноо:** 2027.01.20
**Цаг:** 14:00–16:00
**Байршил:** Eduline оффис, Улаанбаатар
**Оролцох:** үнэгүй, урьдчилан бүртгүүлнэ

## Хөтөлбөр

| Цаг | Сэдэв |
| --- | --- |
| 14:00 | Танилцуулга |
| 14:30 | Сургуулиудын ялгаа, тэтгэлэг |
| 15:30 | Асуулт, хариулт |

## Хэрхэн бүртгүүлэх вэ

1. Аппын **Чат**-аар зөвлөхдөө «Семинар» гэж бичнэ.
2. Зөвлөх тань суудлыг баталгаажуулна.

> Суудал хязгаартай тул эрт бүртгүүлээрэй.`,
  },
];

const en: PostTemplate[] = [
  {
    id: 'news',
    kind: 'news',
    name: 'News, announcement',
    hint: 'What happened, the dates, what to do',
    title: 'Winter term registration is open',
    summary: 'Registration is open until 10 January.',
    body: `Put the most important fact in **the first sentence**: what is happening, and who it is for.

## Key facts

- **Date:** 2027.01.15
- **Where:** Eduline office, Ulaanbaatar
- **For:** language preparation students

## What to do

1. Open **Training** in the app.
2. Pick your class.
3. Send the registration request.

> Note: registration closes on 10 January.

Read more on [Eduline's website](https://eduline.mn).`,
  },
  {
    id: 'guide',
    kind: 'blog',
    name: 'Guide, how-to',
    hint: 'Step by step, with a table',
    title: 'How to prepare your D-2 visa documents',
    summary: 'Which documents you need, where to get them, what to watch for.',
    body: `This guide walks through your visa documents **step by step**.

## What you need

| Document | Where to get it |
| --- | --- |
| Passport | Civil registration office |
| Transcript copy | Your school |
| Proof of funds | Your bank |

## Steps

1. **Collect the documents.** Have the copies notarised.
2. **Fill in the application.** Write your name as in your passport.
3. **Have your consultant check it.** Send it through **Chat** in the app.

## Tips

- _Start early:_ gathering documents takes 2–3 weeks.
- Keep everything in one folder.

> Requirements can change; the embassy decides.`,
  },
  {
    id: 'event',
    kind: 'news',
    name: 'Event',
    hint: 'Date, programme, how to join',
    title: 'EDU POP-UP: choosing your school',
    summary: 'Free seminar · 20 January · Ulaanbaatar',
    body: `**Date:** 2027.01.20
**Time:** 14:00–16:00
**Where:** Eduline office, Ulaanbaatar
**Joining:** free, register first

## Programme

| Time | Topic |
| --- | --- |
| 14:00 | Welcome |
| 14:30 | How schools differ, scholarships |
| 15:30 | Questions |

## How to register

1. Write «Seminar» to your consultant in **Chat**.
2. Your consultant confirms your seat.

> Seats are limited: register early.`,
  },
];

export function postTemplates(lang: string): PostTemplate[] {
  return lang === 'mn' ? mn : en;
}

/** The cheat sheet under «Тусламж»: what to type, and the app shows it like the preview next to it. */
export const markdownCheats: { mn: string; en: string; md: string }[] = [
  { mn: 'Гарчиг', en: 'Heading', md: '## Гарчиг' },
  { mn: 'Дэд гарчиг', en: 'Subheading', md: '### Дэд гарчиг' },
  { mn: 'Тод, налуу', en: 'Bold, italic', md: '**тод** ба _налуу_' },
  { mn: 'Цэгтэй жагсаалт', en: 'Bulleted list', md: '- нэг\n- хоёр' },
  { mn: 'Дугаартай жагсаалт', en: 'Numbered list', md: '1. эхлээд\n2. дараа нь' },
  { mn: 'Ишлэл, анхааруулга', en: 'Quote, note', md: '> Анхаар: хугацаа дуусна.' },
  { mn: 'Холбоос', en: 'Link', md: '[Eduline](https://eduline.mn)' },
  { mn: 'Хүснэгт', en: 'Table', md: '| Цаг | Сэдэв |\n| --- | --- |\n| 14:00 | Танилцуулга |' },
];

/**
 * Ready-made blocks (the editor's «Блок» panel): drag one into the text, or click to add it where the cursor
 * is. `upload` blocks open the image or PDF picker instead of inserting text.
 */
export type PostBlock = { id: string; name: string; hint: string; md?: string; upload?: 'image' | 'pdf' };

const blocksMn: PostBlock[] = [
  { id: 'heading', name: 'Гарчиг', hint: 'Шинэ хэсэг эхлүүлэх', md: '## Гарчиг' },
  { id: 'text', name: 'Догол мөр', hint: 'Энгийн текст', md: 'Энд текстээ бичнэ. **Чухал үгийг** тодруулж болно.' },
  { id: 'facts', name: 'Гол мэдээлэл', hint: 'Огноо, байршил, хэнд', md: '- **Огноо:** 2027.01.15\n- **Байршил:** Eduline оффис\n- **Хэнд:** Бүх оюутан' },
  { id: 'steps', name: 'Алхмууд', hint: 'Дугаартай заавар', md: '1. **Эхний алхам.** Тайлбар.\n2. **Хоёр дахь алхам.** Тайлбар.\n3. **Гурав дахь алхам.** Тайлбар.' },
  { id: 'list', name: 'Жагсаалт', hint: 'Цэгтэй мөрүүд', md: '- Нэг\n- Хоёр\n- Гурав' },
  { id: 'note', name: 'Анхааруулга', hint: 'Ногоон хүрээтэй тэмдэглэл', md: '> **Анхаар:** бүртгэл 1-р сарын 10-нд хаагдана.' },
  { id: 'schedule', name: 'Хөтөлбөр', hint: 'Цаг ба сэдэв', md: '| Цаг | Сэдэв |\n| --- | --- |\n| 14:00 | Танилцуулга |\n| 15:00 | Асуулт, хариулт |' },
  { id: 'table', name: 'Хүснэгт', hint: '2 багана', md: '| Гарчиг | Гарчиг |\n| --- | --- |\n| Мөр | Мөр |' },
  { id: 'link', name: 'Холбоос', hint: 'Дэлгэрэнгүй унших', md: 'Дэлгэрэнгүйг [эндээс](https://eduline.mn) уншаарай.' },
  { id: 'rule', name: 'Зураас', hint: 'Хэсгүүдийг тусгаарлах', md: '---' },
  { id: 'image', name: 'Зураг', hint: 'Файл сонгоно', upload: 'image' },
  { id: 'pdf', name: 'PDF', hint: 'Файл хавсаргана', upload: 'pdf' },
];

const blocksEn: PostBlock[] = [
  { id: 'heading', name: 'Heading', hint: 'Start a new section', md: '## Heading' },
  { id: 'text', name: 'Paragraph', hint: 'Plain text', md: 'Write your text here. You can make **key words** bold.' },
  { id: 'facts', name: 'Key facts', hint: 'Date, place, who', md: '- **Date:** 2027.01.15\n- **Where:** Eduline office\n- **For:** all students' },
  { id: 'steps', name: 'Steps', hint: 'Numbered instructions', md: '1. **First step.** Details.\n2. **Second step.** Details.\n3. **Third step.** Details.' },
  { id: 'list', name: 'List', hint: 'Bulleted lines', md: '- One\n- Two\n- Three' },
  { id: 'note', name: 'Note', hint: 'Green boxed note', md: '> **Note:** registration closes on 10 January.' },
  { id: 'schedule', name: 'Programme', hint: 'Time and topic', md: '| Time | Topic |\n| --- | --- |\n| 14:00 | Welcome |\n| 15:00 | Questions |' },
  { id: 'table', name: 'Table', hint: '2 columns', md: '| Heading | Heading |\n| --- | --- |\n| Row | Row |' },
  { id: 'link', name: 'Link', hint: 'Read more', md: 'Read more [here](https://eduline.mn).' },
  { id: 'rule', name: 'Divider', hint: 'Separate sections', md: '---' },
  { id: 'image', name: 'Image', hint: 'Pick a file', upload: 'image' },
  { id: 'pdf', name: 'PDF', hint: 'Attach a file', upload: 'pdf' },
];

export function postBlocks(lang: string): PostBlock[] {
  return lang === 'mn' ? blocksMn : blocksEn;
}
