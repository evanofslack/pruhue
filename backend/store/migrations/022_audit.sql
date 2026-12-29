-- Every /api request, for the admins' audit page (plans/audit.md). Kept 30 days
-- and at most the newest 500k (store/audit.go); left out of backups.
create table requests (
    id         integer primary key,
    at         text    not null, -- when it was answered
    user_id    integer references users (id) on delete cascade,    -- null: signed out
    device_id  integer references devices (id) on delete set null, -- the frame asking
    method     text    not null,
    route      text    not null, -- the pattern, "(unmatched)" when no route took it
    path       text    not null default '', -- the pattern filled in, secrets left as {name}
    status     integer not null,
    dur_ms     integer not null default 0,
    bytes      integer not null default 0,
    ip         text    not null default '',
    country    text    not null default '', -- Cloudflare's guess from the ip
    region     text    not null default '',
    city       text    not null default '',
    user_agent text    not null default ''
);
create index requests_at on requests (at);
create index requests_user on requests (user_id, at);
create index requests_ip on requests (ip, at);
create index requests_device on requests (device_id);
