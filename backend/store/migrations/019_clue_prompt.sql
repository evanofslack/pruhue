-- Clue rankings by prompt version (backend/clue's Prompt). Prompt 1 showed the
-- night's own cause among the examples, so a cause back from last year was
-- ranked from last year's answer; prompt 2 leaves it out. A night keeps a row
-- per prompt, so the nights that played at prompt 1 keep their tiers.
create table clue_rankings_new (
    date       text not null, -- 2026-12-12, Boston
    cause      text not null,
    prompt     integer not null default 1,
    ranking    text,          -- json color keys, every palette key once
    model      text not null,
    created_at text not null,
    primary key (date, cause, prompt)
);
insert into clue_rankings_new (date, cause, prompt, ranking, model, created_at)
    select date, cause, 1, ranking, model, created_at from clue_rankings;
drop table clue_rankings;
alter table clue_rankings_new rename to clue_rankings;
