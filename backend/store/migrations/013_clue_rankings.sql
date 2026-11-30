-- Prudle's clue rankings (backend/clue): an LLM's order of the palette for a
-- night, most likely first, from its cause and never its colors. Clue par is
-- worked out from it when scoring. Each night is ranked once and kept; a cause
-- changed while the night is ahead gets its own row. A null ranking is a night
-- the model failed twice: it plays at lights par until its cause changes.
create table clue_rankings (
    date       text not null, -- 2026-12-12, Boston
    cause      text not null,
    ranking    text,          -- json color keys, every palette key once
    model      text not null,
    created_at text not null,
    primary key (date, cause)
);
