-- Comments are replies under someone's sighting: flat, oldest first. They go
-- when the sighting does, or when their writer's account does.
create table comments (
    id         integer primary key,
    owner_id   integer not null, -- whose sighting
    date       text    not null,
    user_id    integer not null references users (id) on delete cascade,
    body       text    not null,
    created_at text    not null,
    edited_at  text,
    foreign key (owner_id, date) references sightings (user_id, date) on delete cascade
);
create index comments_sighting on comments (owner_id, date);
