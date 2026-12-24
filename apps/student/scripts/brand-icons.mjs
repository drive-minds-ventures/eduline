// Builds the app icons, the splash image and the in-app logo mark from the designer's logo.
//
//   npm run brand-icons                        (from apps/student)
//   npm run brand-icons -- path/to/logo.png    (a new export: navy + green mark on a white square)
//
// The source is assets/brand/logo.png (1024, white background). assets/brand/logo-lime.png is the designer's alternative
// (navy on lime, gradient cap), kept for marketing; nothing is generated from it.
//
// Writes, in assets/images:
//   icon.png                     1024, the logo as drawn on white, no alpha channel (App Store rule)
//   android-icon-foreground.png  1024, transparent mark inside Android's safe zone (centre 66%)
//   android-icon-background.png  1024, white
//   android-icon-monochrome.png  1024, white silhouette (Android 13 themed icons)
//   notification-icon.png        96, white with a gap around the cap (Android's status bar and notification icon)
//   splash-icon.png              transparent mark (on white, see app.json)
//   logo-mark.png                216, transparent mark cropped square: the one in <Logo />
import { Buffer } from 'node:buffer';
import { writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { crc32, deflateSync } from 'node:zlib';

const require = createRequire(import.meta.url);
const Jimp = require('jimp-compact'); // ships with Expo (@expo/image-utils)

const app = path.join(path.dirname(fileURLToPath(import.meta.url)), '..');
const img = (f) => path.join(app, 'assets/images', f);
const source = process.argv[2] ? path.resolve(process.argv[2]) : path.join(app, 'assets/brand/logo.png');
const SIZE = 1024;
const WHITE = 0xffffffff;

/**
 * Writes an image as an RGB PNG with no alpha channel (the App Store refuses icons with one). Jimp can't: its
 * rgba(false) labels the file RGB but still writes four bytes a pixel, which scrambles the picture. Any transparency
 * is flattened onto white first.
 */
async function writeOpaquePng(image, file) {
  const { width, height, data } = image.bitmap;
  const raw = Buffer.alloc((width * 3 + 1) * height);
  for (let y = 0; y < height; y++) {
    const row = y * (width * 3 + 1); // each row starts with filter type 0 (none)
    for (let x = 0; x < width; x++) {
      const i = (y * width + x) * 4;
      const a = data[i + 3] / 255;
      for (let c = 0; c < 3; c++) raw[row + 1 + x * 3 + c] = Math.round(data[i + c] * a + 255 * (1 - a));
    }
  }
  const chunk = (type, body) => {
    const head = Buffer.alloc(8);
    head.writeUInt32BE(body.length);
    head.write(type, 4, 'ascii');
    const crc = Buffer.alloc(4);
    crc.writeUInt32BE(crc32(Buffer.concat([head.subarray(4), body])));
    return Buffer.concat([head, body, crc]);
  };
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(height, 4);
  ihdr.set([8, 2, 0, 0, 0], 8); // 8-bit, colour type 2 (RGB), no interlace
  const png = Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(raw, { level: 9 })),
    chunk('IEND', Buffer.alloc(0)),
  ]);
  await writeFile(file, png);
}

const logo = await Jimp.read(source);
logo.resize(SIZE, SIZE, Jimp.RESIZE_BICUBIC);

/**
 * The mark without its white background. Edge pixels are blends of a mark colour and white: alpha is how far a
 * pixel is from white, compared with the darkest channel of the colour it blends with (navy 6, green 22).
 */
function cutOut(src) {
  const out = src.clone();
  const d = out.bitmap.data;
  let [minX, minY, maxX, maxY] = [SIZE, SIZE, 0, 0];
  out.scan(0, 0, SIZE, SIZE, (x, y, i) => {
    const [r, g, b] = [d[i], d[i + 1], d[i + 2]];
    const low = Math.min(r, g, b);
    const ink = g > r + 40 ? 22 : 6; // green blends keep a strong green channel
    const a = Math.min(1, (255 - low) / (255 - ink));
    if (a < 0.02) {
      d[i + 3] = 0;
      return;
    }
    for (let c = 0; c < 3; c++) d[i + c] = Math.max(0, Math.min(255, Math.round((d[i + c] - 255 * (1 - a)) / a)));
    d[i + 3] = Math.round(a * 255);
    [minX, minY, maxX, maxY] = [Math.min(minX, x), Math.min(minY, y), Math.max(maxX, x), Math.max(maxY, y)];
  });
  // Square crop around the mark, so it centres in any box.
  const side = Math.max(maxX - minX, maxY - minY) + 1;
  const square = new Jimp(side, side, 0x00000000);
  square.composite(out.crop(minX, minY, maxX - minX + 1, maxY - minY + 1), Math.round((side - (maxX - minX + 1)) / 2), Math.round((side - (maxY - minY + 1)) / 2));
  return square;
}

/** The mark at `fraction` of a size×size transparent canvas, centred. */
function placed(mark, size, fraction) {
  const s = Math.round(size * fraction);
  const canvas = new Jimp(size, size, 0x00000000);
  canvas.composite(mark.clone().resize(s, s, Jimp.RESIZE_BICUBIC), Math.round((size - s) / 2), Math.round((size - s) / 2));
  return canvas;
}

/**
 * The mark for Android's notification icon, which keeps only the alpha channel and tints it (`color` in app.json).
 * A plain silhouette would be a blob at 24dp, so a thin gap around the green cap separates it from the navy shapes.
 */
function capOutlined(src) {
  const out = src.clone();
  const { width: w, height: h, data: d } = out.bitmap;
  const cap = new Uint8Array(w * h);
  for (let p = 0; p < w * h; p++) cap[p] = d[p * 4 + 1] > 95 && d[p * 4 + 3] > 128 ? 1 : 0; // green channel: navy 40, cap 150
  const gap = Math.round(w * 0.037); // just under 1dp
  const nearCap = new Uint8Array(w * h);
  for (let y = 1; y < h - 1; y++) {
    for (let x = 1; x < w - 1; x++) {
      const p = y * w + x;
      if (!cap[p] || (cap[p - 1] && cap[p + 1] && cap[p - w] && cap[p + w])) continue; // only the cap's edge
      for (let dy = -gap; dy <= gap; dy++) {
        for (let dx = -gap; dx <= gap; dx++) {
          const [nx, ny] = [x + dx, y + dy];
          if (dx * dx + dy * dy <= gap * gap && nx >= 0 && nx < w && ny >= 0 && ny < h) nearCap[ny * w + nx] = 1;
        }
      }
    }
  }
  for (let p = 0; p < w * h; p++) {
    if (nearCap[p] && !cap[p]) d[p * 4 + 3] = 0;
    d.fill(255, p * 4, p * 4 + 3);
  }
  return out;
}

const mark = cutOut(logo);

await writeOpaquePng(new Jimp(SIZE, SIZE, WHITE).composite(logo, 0, 0), img('icon.png'));

const foreground = placed(mark, SIZE, 0.6); // the safe zone is the centre 66%: leave the mark a little air
await foreground.writeAsync(img('android-icon-foreground.png'));
await writeOpaquePng(new Jimp(SIZE, SIZE, WHITE), img('android-icon-background.png'));
const mono = foreground.clone();
mono.scan(0, 0, SIZE, SIZE, (x, y, i) => mono.bitmap.data.fill(255, i, i + 3));
await mono.writeAsync(img('android-icon-monochrome.png'));

await placed(capOutlined(mark), 96, 0.92).writeAsync(img('notification-icon.png')); // 1dp of air on each side

await mark.clone().resize(600, 600, Jimp.RESIZE_BICUBIC).writeAsync(img('splash-icon.png'));
await mark.clone().resize(216, 216, Jimp.RESIZE_BICUBIC).writeAsync(img('logo-mark.png'));

console.log(`from ${path.relative(process.cwd(), source)}: icon.png, android-icon-*.png, notification-icon.png, splash-icon.png, logo-mark.png`);
