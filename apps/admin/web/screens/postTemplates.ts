import type { PostKind } from '../../shared/appapi';

/**
 * Example posts staff can start from (the post editor's «Загвар» menu). Each shows the formatting the app
 * draws: headings, bold, lists, a table, a quote, a link. A fact only staff know (a date, a place, a price, a document) is
 * a blank like [огноо], never an example that looks real: a post can't be published while one is left (blanksIn). Mongolian is what students read; English is for staff working in English (Korean falls back to it).
 */
export type PostTemplate = { id: string; kind: PostKind; name: string; hint: string; title: string; summary: string; body: string };

const mn: PostTemplate[] = [
  {
    id: 'news',
    kind: 'news',
    name: 'Мэдээ, зарлал',
    hint: 'Шинэ мэдээ, хугацаа, хийх алхмууд',
    title: '[юуны] бүртгэл эхэллээ',
    summary: 'Бүртгэл [дуусах огноо] хүртэл үргэлжилнэ.',
    body: `**[Хамгийн чухал мэдээлэл: юу болж байгаа, хэнд хамаатай]**

## Гол мэдээлэл

- **Огноо:** [огноо]
- **Байршил:** [байршил]
- **Хэнд:** [хэнд]

## Юу хийх вэ

1. [эхний алхам]
2. [дараагийн алхам]

> Анхаар: бүртгэл [дуусах огноо]-нд хаагдана.

Дэлгэрэнгүйг [Eduline-ийн сайтаас](https://eduline.mn) уншаарай.`,
  },
  {
    id: 'guide',
    kind: 'blog',
    name: 'Заавар, зөвлөгөө',
    hint: 'Алхам алхмаар тайлбар, хүснэгт',
    title: '[юуг] хэрхэн бэлдэх вэ?',
    summary: 'Юу хэрэгтэй, хаанаас авах, юуг анхаарах вэ.',
    body: `Энэ зааварт [юуг] **алхам алхмаар** бэлдэхийг тайлбарлана.

## Танд хэрэгтэй зүйлс

| Бичиг баримт | Хаанаас авах |
| --- | --- |
| [бичиг баримт] | [хаанаас] |
| [бичиг баримт] | [хаанаас] |

## Алхмууд

1. **[эхний алхам]** [тайлбар]
2. **[дараагийн алхам]** [тайлбар]

## Зөвлөгөө

- _Эрт эхлээрэй:_ бэлдэхэд [хэдэн хоног] болно.
- [зөвлөгөө]

> Асуух зүйл байвал аппын **Чат**-аар зөвлөхөөсөө асуугаарай.`,
  },
  {
    id: 'event',
    kind: 'news',
    name: 'Арга хэмжээ',
    hint: 'Огноо, хөтөлбөр, бүртгүүлэх',
    title: '[арга хэмжээний нэр]',
    summary: '[огноо] · [байршил]',
    body: `**Огноо:** [огноо]
**Цаг:** [цаг]
**Байршил:** [байршил]
**Оролцох:** [үнэтэй эсэх, хэрхэн бүртгүүлэх]

## Хөтөлбөр

| Цаг | Сэдэв |
| --- | --- |
| [цаг] | [сэдэв] |
| [цаг] | [сэдэв] |

## Хэрхэн бүртгүүлэх вэ

1. [эхний алхам]
2. [дараагийн алхам]`,
  },
];

const en: PostTemplate[] = [
  {
    id: 'news',
    kind: 'news',
    name: 'News, announcement',
    hint: 'What happened, the dates, what to do',
    title: 'Registration is open for [what]',
    summary: 'Registration is open until [closing date].',
    body: `**[The most important fact: what is happening, and who it is for]**

## Key facts

- **Date:** [date]
- **Where:** [place]
- **For:** [who]

## What to do

1. [first step]
2. [next step]

> Note: registration closes on [closing date].

Read more on [Eduline's website](https://eduline.mn).`,
  },
  {
    id: 'guide',
    kind: 'blog',
    name: 'Guide, how-to',
    hint: 'Step by step, with a table',
    title: 'How to prepare [what]',
    summary: 'What you need, where to get it, what to watch for.',
    body: `This guide walks through [what] **step by step**.

## What you need

| Document | Where to get it |
| --- | --- |
| [document] | [where] |
| [document] | [where] |

## Steps

1. **[first step]** [details]
2. **[next step]** [details]

## Tips

- _Start early:_ this takes [how long].
- [tip]

> Questions? Ask your consultant through **Chat** in the app.`,
  },
  {
    id: 'event',
    kind: 'news',
    name: 'Event',
    hint: 'Date, programme, how to join',
    title: '[event name]',
    summary: '[date] · [place]',
    body: `**Date:** [date]
**Time:** [time]
**Where:** [place]
**Joining:** [free or paid, how to register]

## Programme

| Time | Topic |
| --- | --- |
| [time] | [topic] |
| [time] | [topic] |

## How to register

1. [first step]
2. [next step]`,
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
  { id: 'facts', name: 'Гол мэдээлэл', hint: 'Огноо, байршил, хэнд', md: '- **Огноо:** [огноо]\n- **Байршил:** [байршил]\n- **Хэнд:** [хэнд]' },
  { id: 'steps', name: 'Алхмууд', hint: 'Дугаартай заавар', md: '1. **Эхний алхам.** Тайлбар.\n2. **Хоёр дахь алхам.** Тайлбар.\n3. **Гурав дахь алхам.** Тайлбар.' },
  { id: 'list', name: 'Жагсаалт', hint: 'Цэгтэй мөрүүд', md: '- Нэг\n- Хоёр\n- Гурав' },
  { id: 'note', name: 'Анхааруулга', hint: 'Ногоон хүрээтэй тэмдэглэл', md: '> **Анхаар:** бүртгэл [дуусах огноо]-нд хаагдана.' },
  { id: 'schedule', name: 'Хөтөлбөр', hint: 'Цаг ба сэдэв', md: '| Цаг | Сэдэв |\n| --- | --- |\n| [цаг] | [сэдэв] |\n| [цаг] | [сэдэв] |' },
  { id: 'table', name: 'Хүснэгт', hint: '2 багана', md: '| Гарчиг | Гарчиг |\n| --- | --- |\n| Мөр | Мөр |' },
  { id: 'link', name: 'Холбоос', hint: 'Дэлгэрэнгүй унших', md: 'Дэлгэрэнгүйг [эндээс](https://eduline.mn) уншаарай.' },
  { id: 'rule', name: 'Зураас', hint: 'Хэсгүүдийг тусгаарлах', md: '---' },
  { id: 'image', name: 'Зураг', hint: 'Файл сонгоно', upload: 'image' },
  { id: 'pdf', name: 'PDF', hint: 'Файл хавсаргана', upload: 'pdf' },
];

const blocksEn: PostBlock[] = [
  { id: 'heading', name: 'Heading', hint: 'Start a new section', md: '## Heading' },
  { id: 'text', name: 'Paragraph', hint: 'Plain text', md: 'Write your text here. You can make **key words** bold.' },
  { id: 'facts', name: 'Key facts', hint: 'Date, place, who', md: '- **Date:** [date]\n- **Where:** [place]\n- **For:** [who]' },
  { id: 'steps', name: 'Steps', hint: 'Numbered instructions', md: '1. **First step.** Details.\n2. **Second step.** Details.\n3. **Third step.** Details.' },
  { id: 'list', name: 'List', hint: 'Bulleted lines', md: '- One\n- Two\n- Three' },
  { id: 'note', name: 'Note', hint: 'Green boxed note', md: '> **Note:** registration closes on [closing date].' },
  { id: 'schedule', name: 'Programme', hint: 'Time and topic', md: '| Time | Topic |\n| --- | --- |\n| [time] | [topic] |\n| [time] | [topic] |' },
  { id: 'table', name: 'Table', hint: '2 columns', md: '| Heading | Heading |\n| --- | --- |\n| Row | Row |' },
  { id: 'link', name: 'Link', hint: 'Read more', md: 'Read more [here](https://eduline.mn).' },
  { id: 'rule', name: 'Divider', hint: 'Separate sections', md: '---' },
  { id: 'image', name: 'Image', hint: 'Pick a file', upload: 'image' },
  { id: 'pdf', name: 'PDF', hint: 'Attach a file', upload: 'pdf' },
];

export function postBlocks(lang: string): PostBlock[] {
  return lang === 'mn' ? blocksMn : blocksEn;
}

// [огноо], but not a link's text: [эндээс](https://…)
const BLANK = /\[[^\][\n]+\](?!\()/g;
const BLANKS = new Set([...mn, ...en].flatMap((x) => [x.title, x.summary, x.body]).concat([...blocksMn, ...blocksEn].map((x) => x.md || ''))
  .flatMap((x) => x.match(BLANK) || []));

/** The template blanks nobody has filled in yet, each once. Other text in brackets is the writer's own. */
export const blanksIn = (post: { title: string; summary: string; body: string }): string[] =>
  [...new Set([post.title, post.summary, post.body].flatMap((x) => x.match(BLANK) || []))].filter((x) => BLANKS.has(x));
