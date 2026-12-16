#!/bin/sh
set -eu

: "${SENTRY_AUTH_TOKEN:?Set SENTRY_AUTH_TOKEN before publishing an update}"
: "${SENTRY_ORG:?Set SENTRY_ORG before publishing an update}"
: "${SENTRY_PROJECT:?Set SENTRY_PROJECT before publishing an update}"
eas update "$@"
sentry-expo-upload-sourcemaps dist
