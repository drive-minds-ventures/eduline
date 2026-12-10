-- +goose Up
alter table app.messages add column client_message_id text;
create unique index messages_client_id_idx on app.messages (conversation_id, sender_id, client_message_id)
    where client_message_id is not null;
create index messages_retention_idx on app.messages (created_at, id);

-- +goose StatementBegin
create function app.queue_chat_attachment_deletion() returns trigger language plpgsql as $$
begin
    insert into app.jobs (kind, payload)
    select 'chat.attachment.delete', jsonb_build_object('conversationId', old.conversation_id,
        'id', file->>'id', 'mime', file->>'mime')
    from jsonb_array_elements(old.attachments) as file
    where file->>'id' is not null;
    return old;
end;
$$;
-- +goose StatementEnd

create trigger chat_attachment_deletion after delete on app.messages
    for each row execute function app.queue_chat_attachment_deletion();

-- +goose Down
drop trigger chat_attachment_deletion on app.messages;
drop function app.queue_chat_attachment_deletion();
drop index app.messages_retention_idx;
drop index app.messages_client_id_idx;
alter table app.messages drop column client_message_id;
