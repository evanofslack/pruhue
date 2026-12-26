-- Sign-ins, account changes and everything admins do, for the audit page
-- (plans/audit.md). Kept a year, the ip 30 days. The names are as they were: a
-- removed person's id goes (sqlite can give it to someone new), their name stays.
create table audit_events (
    id           integer primary key,
    at           text    not null,
    kind         text    not null, -- server/audittypes.go
    actor_id     integer references users (id) on delete set null, -- who did it
    actor_name   text    not null default '',
    subject_id   integer references users (id) on delete set null, -- whom it's about, when not themselves
    subject_name text    not null default '',
    detail       text    not null default '{}', -- json
    ip           text    not null default '',
    country      text    not null default '',
    region       text    not null default '',
    city         text    not null default '',
    user_agent   text    not null default ''
);
create index audit_events_at on audit_events (at);
create index audit_events_actor on audit_events (actor_id, at);
create index audit_events_subject on audit_events (subject_id, at);
