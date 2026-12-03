# Expo web dev server for `docker compose up student`. Native iOS/Android: run `npx expo start` on the host.
# Built from the repo root (npm workspaces: one lockfile, shared packages/).
FROM node:24-bookworm-slim

WORKDIR /app
COPY package.json package-lock.json ./
COPY apps/student/package.json apps/student/
COPY packages/api/package.json packages/api/
RUN npm ci
COPY packages packages
COPY apps/student apps/student

WORKDIR /app/apps/student
EXPOSE 8081
CMD ["npm", "run", "web", "--", "--host", "lan", "--port", "8081"]
