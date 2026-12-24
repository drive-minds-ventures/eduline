# Landing page (app.eduline.mn)

The student app's landing page: plain HTML, CSS and JavaScript, no build step and no dependencies. It uses the app's
colours and type (the brandbook's dark blue `#06284B`, forest green `#2E8B3A` and lime `#C5E600`, Montserrat and Inter from Google Fonts), the mascots and
real screenshots of the app.

```
index.html   the page, written in Mongolian
main.js      the English text, the MN/EN switch, small scroll effects
privacy.html, terms.html, support.html   the store's privacy, terms and support pages; both languages in the page (legal.js)
styles.css
img/         logo (logo.svg, a copy of apps/student/assets/brand/logo-lime.svg) and icons, mascots (copies from apps/student/assets/images), screens/ (cropped app screenshots)
```

**Language.** Mongolian by default. The EN/MN button switches, and `?lang=en` opens the English version (for links
in English). The choice is remembered in the browser. To change a text, edit it in `index.html` (Mongolian) and under
the same key in `main.js` (English).

**Store buttons** say "Тун удахгүй / Coming soon". When the app is out, turn the two `<span class="store">` in
`index.html` into links (`<a class="store" href="https://apps.apple.com/...">`) and drop the "soon" line.

## Look at it

```bash
cd apps/landing-page && python3 -m http.server 4173   # http://localhost:4173
```

## Hosting

Any static host works: copy the folder as it is. On the production server, Caddy can serve it next to the other
addresses: add an A record `app` → the server, mount the folder into the `web` container
(`./apps/landing-page:/srv/landing:ro` in `compose.prod.yaml`) and add to `deploy/prod/Caddyfile`:

```
app.eduline.mn {
	import common
	root * /srv/landing
	file_server
}
```

Screenshots: replace a file in `img/screens/` with a new one at 640 px wide, the status bar cropped off.
