-- Who a reply mentions. The reply's body carries each as <@id>; a row here
-- is a mention the server let through (the writer and the person see each
-- other, and the person sees the sighting). It goes with the reply or the
-- person, and an edit rewrites the set, keeping when each was first made.
create table comment_mentions (
    comment_id integer not null references comments (id) on delete cascade,
    user_id    integer not null references users (id) on delete cascade,
    created_at text not null,
    primary key (comment_id, user_id)
);
create index comment_mentions_user on comment_mentions (user_id);
