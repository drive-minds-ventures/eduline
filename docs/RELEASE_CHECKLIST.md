# Release checklist

One release = one commit: the server, the store build and the tag all come from it. Go top to bottom; the order matters.
The reasons are in `deploy/prod/README.md` ("Every deploy", "App versions") and `apps/student/AGENTS.md`
("Over-the-air updates").

Replace `1.4.0` with the new version.

## 1. Release PR (before any build or tag)

- [ ] Everything for this release is merged to `main`
- [ ] New branch from `main`; raise `expo.version` in `apps/student/app.json`
- [ ] Save the API contract, last, so it matches the final code:
  ```bash
  cp backend/api/openapi.yaml backend/api/released/1.4.0.yaml
  npm run api:compat
  ```
- [ ] If the app collects something new: update `apps/landing-page/privacy.html`, its date, and `PRIVACY.version` in
  `apps/student/src/features/legal.tsx`
- [ ] CI is green, PR merged. Note the merge commit: this is the **release commit**

## 2. Server first

- [ ] New settings from `deploy/prod/env.example` are in the server's `.env`
- [ ] Deploy the release commit, on the server:
  ```bash
  cd ~/eduline && deploy/prod/deploy.sh <release commit>
  ```
- [ ] It ends with `smoke check passed`
- [ ] Routes the new app needs answer something other than 404

If it goes wrong: `deploy/prod/deploy.sh previous`

## 3. Build

- [ ] Build from the release commit, with no local changes:
  ```bash
  git fetch && git switch --detach <release commit> && git status
  npm ci
  cd apps/student
  eas build --platform ios --profile production --auto-submit
  ```
  Android: the same with `--platform android` (leave out `--auto-submit` until Play submission is set up)
- [ ] The build shows the right version and commit: `eas build:list --limit 2`

## 4. Test on a real phone (TestFlight)

- [ ] Icon and version are right; no demo account buttons
- [ ] Sign up with a new e-mail; the code arrives
- [ ] Sign out, sign in, reset the password
- [ ] Schools, journey, document upload, chat, a push notification
- [ ] Delete account (on the new test account, never the reviewer's)
- [ ] Give staff the Bitrix24 IDs of the test records so they can delete them

Found a bug? Fix it on `main`, copy the contract again, and start over from step 2 with the new commit.

## 5. Tag (only once this build is the one going to the store)

- [ ] ```bash
  git tag -a app-v1.4.0 <release commit> -m "iOS 1.4.0 (<build number>)"
  git push origin app-v1.4.0
  git show app-v1.4.0:backend/api/released/1.4.0.yaml | head -3   # the contract is inside the tag
  ```

## 6. App Store Connect

- [ ] The version number matches the build; the right build is attached
- [ ] What's New, screenshots and description are up to date
- [ ] App Privacy answers match the privacy policy
- [ ] The reviewer login works in this build
- [ ] "Manually release this version" is chosen
- [ ] Submit, then release once approved

## 7. After it is live

- [ ] In the server's `.env` set `APP_LATEST_VERSION_IOS` (and `APP_STORE_URL_IOS` the first time), then
  `deploy/prod/deploy.sh HEAD backend`
- [ ] Watch Sentry and Grafana for a day
- [ ] A month later: raise `APP_MIN_VERSION_IOS`, after checking how many students that would stop, and delete the
  contracts of older versions

## Over-the-air update (between store releases)

Only JavaScript, text and images. Anything native, or a change to `app.json`, needs a store build.

- [ ] Start from what phones run now (the version's tag, or its latest `-update` tag) plus the fix, not from `main`
- [ ] The server already has every route the update needs. If not, deploy it **first**
- [ ] If the fix is server and app: the contract in `backend/api/released/` covers the routes the update uses
- [ ] Publish:
  ```bash
  cd apps/student
  eas update --channel production --environment production --message "what it fixes"
  ```
- [ ] Open the app, close it fully, open it again, and test
- [ ] Tag it: `git tag -a app-v1.4.0-update1 -m "what it fixes" && git push origin app-v1.4.0-update1`
- [ ] The fix is on `main` too

If it goes wrong: `eas update:rollback`
