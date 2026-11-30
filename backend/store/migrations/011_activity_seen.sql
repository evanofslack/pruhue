-- When someone last opened their activity (reactions and replies to them),
-- so the header can show what's new since.
alter table users add column activity_seen_at text;
