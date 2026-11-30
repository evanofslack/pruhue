-- Reactions are emoji on someone's sighting, like Slack's: one row per person
-- per emoji. They go when the sighting does. emoji is a key from the server's
-- fixed set (server/reactions.go), never free text.
create table reactions (
    owner_id   integer not null, -- whose sighting
    date       text    not null,
    user_id    integer not null references users (id) on delete cascade,
    emoji      text    not null,
    created_at text    not null,
    primary key (owner_id, date, user_id, emoji),
    foreign key (owner_id, date) references sightings (user_id, date) on delete cascade
);
