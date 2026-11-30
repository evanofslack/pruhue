-- An admin's call on a Prudle night's difficulty, for a giveaway or a mispriced
-- night. It beats both pars (backend/prudle).
create table prudle_difficulty (
    date       text primary key, -- 2026-12-12, Boston
    tier       text not null check (tier in ('easy', 'medium', 'hard')),
    set_by     integer references users (id) on delete set null,
    updated_at text not null
);
