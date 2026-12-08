# The student app's web preview for the Pi (compose.pi.yaml `web`): a static Expo web build served by Caddy,
# which also passes the API's paths to the backend. Built from the repo root (npm workspaces).
FROM node:24-bookworm-slim AS build
WORKDIR /app
COPY package.json package-lock.json ./
COPY apps/student/package.json apps/student/
COPY packages/api/package.json packages/api/
RUN npm ci --no-audit --no-fund
COPY packages packages
COPY apps/student apps/student

WORKDIR /app/apps/student
# The API address is baked into the bundle at build time.
ARG EXPO_PUBLIC_API_URL
ENV EXPO_PUBLIC_API_URL=$EXPO_PUBLIC_API_URL EXPO_NO_TELEMETRY=1
# app.json has web.output "server"; nothing in the app needs a server, so build a single-page app here.
RUN node -e 'const fs=require("fs");const j=JSON.parse(fs.readFileSync("app.json"));j.expo.web.output="single";fs.writeFileSync("app.json",JSON.stringify(j,null,2))' \
 && npx expo export --platform web --output-dir /out

FROM caddy:2-alpine
COPY deploy/pi/Caddyfile /etc/caddy/Caddyfile
COPY --from=build /out /srv
