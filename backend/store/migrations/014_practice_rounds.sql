-- Practice Prudle's rounds: five past nights ramped by size (backend/prudle's
-- Ramp), dealt the first time anyone reaches a round and kept, so a round is
-- the same for everyone. The night's cause, colors and tier are kept as dealt.
-- A slot whose cause December then lists is swapped for another night.
create table practice_rounds (
    round      integer not null,
    slot       integer not null, -- 0 to 4
    date       text not null,    -- the past night, Boston
    cause      text not null,
    answer     text not null,    -- json color keys
    tier       text not null check (tier in ('easy', 'medium', 'hard')),
    created_at text not null,
    primary key (round, slot)
);

-- A finished practice game. It keeps the night it was of, so a swap later
-- doesn't move it; the first finished result stands.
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
