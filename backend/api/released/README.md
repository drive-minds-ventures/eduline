# Contracts of the app builds students have

One file per app build that is still supported: `<app version>.yaml`, a copy of `backend/api/openapi.yaml` from the
commit that build was made from. CI (`npm run api:compat`) fails a pull request that would break any of them.

- **When a build goes to the stores:** `cp backend/api/openapi.yaml backend/api/released/<version>.yaml` on the
  commit the build was made from, in the same pull request that bumps the app version.
- **When a build is no longer supported** (the server's minimum version is above it): delete its file.

These files are never edited. See "Old app versions" in the root `AGENTS.md`.
