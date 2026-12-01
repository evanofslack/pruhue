-- Practice rounds are built ahead now: every past night worth playing, five in a
-- row in date order, numbered as they're added and never changed. The rounds
-- dealt on demand (and the games of them) are dropped; nobody needs them.
-- A night is in one round, ever.
drop table practice_games;
drop table practice_rounds;

create table practice_rounds (
    round      integer not null,
    slot       integer not null, -- 0 to 4, in date order
    date       text not null unique, -- the past night, Boston
    cause      text not null,
    answer     text not null,    -- json color keys
    tier       text not null check (tier in ('easy', 'medium', 'hard')),
    created_at text not null,
    primary key (round, slot)
);

-- A finished practice game; the first finished result stands. It keeps the
-- night's answer and tier as played.
create table practice_games (
    user_id     integer not null references users (id) on delete cascade,
    round       integer not null,
    slot        integer not null,
    date        text not null,
    answer      text not null,   -- json color keys
    tier        text not null,
    guesses     text not null,   -- json, as in prudle_games
    status      text not null check (status in ('won', 'lost', 'passed')),
    finished_at text not null,
    primary key (user_id, round, slot)
);
