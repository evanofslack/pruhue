-- Groups: everyone is in one. Who sees whom is worked out from these when
-- read (store.Viewer), never stored per row. A group's open is the default
-- for its members: open people see, and are seen by, open people of other
-- groups. Family keeps to itself, public is open.
create table groups (
    id         integer primary key,
    slug       text    not null unique,
    name       text    not null,
    open       integer not null default 0,
    created_at text    not null
);
insert into groups (id, slug, name, open, created_at) values
    (1, 'family', 'Family', 0, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
    (2, 'public', 'Public', 1, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'));

-- No references clause: sqlite won't add one with a non-null default. Null
-- reads as family (1); new users always get one.
alter table users add column group_id integer;
update users set group_id = 1;
-- null: the group's default. Family's "Join the public".
alter table users add column open integer;
-- nobody else sees them ("Private"); they still see others
alter table users add column private integer not null default 0;

-- the group a new person joins by this invite; null is family
alter table invites add column group_id integer;
