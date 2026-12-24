-- An admin can keep a frame out of its owner's settings until they're ready
-- for it to be theirs to change; it still shows their nights.
alter table devices add column hidden integer not null default 0;
