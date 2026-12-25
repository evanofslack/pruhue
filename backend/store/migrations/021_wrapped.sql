-- Pruhue Wrapped, kept: each person's December as it stood once its last night
-- could no longer be logged. data is the json the api sends (wrapped.Wrapped);
-- built once per year for everyone, so a later take-back changes nothing. It
-- goes with the person.
create table wrapped (
    year     integer not null,
    user_id  integer not null references users (id) on delete cascade,
    data     text    not null,
    built_at text    not null,
    primary key (year, user_id)
);
create index wrapped_user on wrapped (user_id);
