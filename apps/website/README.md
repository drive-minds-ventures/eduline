# Company website (eduline.mn)

ЭДҮЛАЙН ХХК's website: one page in Mongolian, plain HTML and CSS with no build step and no dependencies. Its content
comes from the earlier Bitrix24 page: the three programs, the team photo, the social links and the office address.
The program cards still link to the registration forms on Bitrix24 Sites.

```
index.html            the page (styles inline)
img/                  logo C (resized from the original artwork, never redrawn), the team photo, the sharing image
fonts/                Rubik and Inter, self-hosted (SIL Open Font License); cyrillic-ext covers Ө and Ү
favicon-32.png, apple-touch-icon.png
```

Colours are logo C's own: navy `#06284B` and green `#169756`, with lime `#C5E600` as a small accent on navy only.

## Look at it

```bash
cd apps/website && python3 -m http.server 4174   # http://localhost:4174
```

## Hosting

Caddy serves the folder at `SITE_DOMAIN` (`eduline.mn`): it is mounted into the `web` container at `/srv/site`
(`compose.prod.yaml`), so merging a change and running `deploy/prod/deploy.sh` publishes it, no rebuild.

To change a registration link, edit the `href` of its program card in `index.html`.
