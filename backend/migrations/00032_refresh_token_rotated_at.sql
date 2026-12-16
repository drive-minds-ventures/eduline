-- +goose Up
-- rotated_at: when this refresh token was spent on a new pair (revoked_at is also set then). A token that comes back
-- soon after it was rotated is most likely the same device retrying (the response was lost on a bad connection, or
-- two dashboard tabs refreshed at once), not a thief: authn.rotate gives it a new pair instead of ending the
-- sign-in. A token revoked any other way (logout, password reset, reuse) has rotated_at null.
alter table app.refresh_tokens add column rotated_at timestamptz;

-- +goose Down
alter table app.refresh_tokens drop column rotated_at;
