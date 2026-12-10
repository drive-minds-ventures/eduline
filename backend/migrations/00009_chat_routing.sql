-- +goose Up
alter table app.conversations add column routing_deal_id bigint;

-- +goose Down
alter table app.conversations drop column routing_deal_id;
