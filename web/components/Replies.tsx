"use client";

import { useState } from "react";
import { Button } from "@mantine/core";
import { IconMessageCircle, IconPencil, IconTrash } from "@tabler/icons-react";
import type { Comment, CommentRequest, People, PersonName, Sighting } from "@/interfaces/api";
import { api, json, useApi } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { parts, readable, tagged } from "@/lib/mentions";
import { Action } from "./Action";
import { MentionBox } from "./MentionBox";
import { PersonLink } from "./PersonLink";

const SHOWN = 2;
const MAX = 280;

// Replies are the comments under someone's sighting, oldest first: the last
// two, with the rest a tap away, then a quiet "Reply" that opens a box. Your
// own have Edit and Delete; an admin can take down anyone's. Typing @ tags
// someone (MentionBox); a tag shows as a link to their page.
export function Replies({ sighting, onChange }: { sighting: Sighting; onChange: () => void }) {
    const { me } = useAuth();
    // private, you can't reply on others' nights: they couldn't see it
    const locked = !!me?.private && !sighting.mine;
    const comments = sighting.comments ?? [];
    const [all, setAll] = useState(false);
    const [writing, setWriting] = useState(false);
    const [editing, setEditing] = useState<number>();
    const [text, setText] = useState("");
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string>();
    // who you can tag, loaded once you start writing
    const people = useApi<People>(writing || editing !== undefined ? "/people" : null).data?.people ?? [];
    // a reply being changed keeps the people it tagged
    const [kept, setKept] = useState<PersonName[]>([]);

    const run = async (fn: () => Promise<unknown>) => {
        setBusy(true);
        setError(undefined);
        try {
            await fn();
            setWriting(false);
            setEditing(undefined);
            setText("");
            onChange();
        } catch (e) {
            setError((e as Error).message);
        } finally {
            setBusy(false);
        }
    };
    const send = () => {
        const body = tagged(text, [...kept, ...people]);
        return run(() =>
            editing
                ? api<Comment>(`/me/comments/${editing}`, {
                      method: "PUT",
                      body: json<CommentRequest>({ body }),
                  })
                : api<Comment>(`/sightings/${sighting.date}/${sighting.user_id}/comments`, {
                      method: "POST",
                      body: json<CommentRequest>({ body }),
                  }),
        );
    };
    const remove = (c: Comment) =>
        run(() =>
            api<void>(c.mine ? `/me/comments/${c.id}` : `/admin/comments/${c.id}`, { method: "DELETE" }),
        );

    const shown = all ? comments : comments.slice(-SHOWN);
    const box = (
        <div className="flex flex-col gap-2">
            <MentionBox
                label={editing ? "Your reply" : `Reply to ${sighting.mine ? "your night" : sighting.name}`}
                value={text}
                onChange={setText}
                people={people}
                max={MAX}
            />
            <div className="flex flex-wrap items-center gap-2">
                <Button size="md" onClick={send} loading={busy} disabled={text.trim() === ""}>
                    {editing ? "Save" : "Send"}
                </Button>
                <Button
                    variant="subtle"
                    size="md"
                    onClick={() => {
                        setWriting(false);
                        setEditing(undefined);
                        setText("");
                    }}
                >
                    Cancel
                </Button>
                {text.length > MAX - 40 && (
                    <span className="text-sm text-muted">{MAX - text.length} left</span>
                )}
            </div>
        </div>
    );

    return (
        <div className="flex flex-col gap-2">
            {comments.length > SHOWN && !all && (
                <button
                    type="button"
                    onClick={() => setAll(true)}
                    className="min-h-11 self-start text-muted underline-offset-4 hover:text-fg hover:underline"
                >
                    {comments.length - SHOWN === 1
                        ? "1 more reply"
                        : `${comments.length - SHOWN} more replies`}
                </button>
            )}
            {shown.length > 0 && (
                <ul className="flex flex-col gap-1.5 border-l-2 border-line pl-3" aria-label="Replies">
                    {shown.map((c) =>
                        editing === c.id ? (
                            <li key={c.id}>{box}</li>
                        ) : (
                            <li key={c.id} className="break-words">
                                <PersonLink id={c.user_id} name={c.mine ? "You" : c.name} />{" "}
                                <Body comment={c} />
                                {c.edited && <span className="text-sm text-muted"> (edited)</span>}
                                {(c.mine || me?.is_admin) && (
                                    <span className="ml-1 inline-flex align-middle whitespace-nowrap">
                                        {c.mine && (
                                            <Action
                                                compact
                                                icon={<IconPencil size={16} />}
                                                word="Edit"
                                                hint="Change your reply"
                                                onClick={() => {
                                                    setWriting(false);
                                                    setEditing(c.id);
                                                    setKept(c.mentions ?? []);
                                                    setText(readable(c.body, c.mentions));
                                                }}
                                            />
                                        )}
                                        <Action
                                            compact
                                            icon={<IconTrash size={16} />}
                                            word="Delete"
                                            hint={c.mine ? "Delete your reply" : "Take this reply down"}
                                            onClick={() => remove(c)}
                                        />
                                    </span>
                                )}
                            </li>
                        ),
                    )}
                </ul>
            )}
            {writing
                ? box
                : editing === undefined &&
                  !locked && (
                      <button
                          type="button"
                          onClick={() => setWriting(true)}
                          className="inline-flex min-h-9 items-center gap-1.5 self-start rounded-md px-1 text-muted transition-colors hover:text-fg"
                      >
                          <IconMessageCircle size={18} aria-hidden /> Reply
                      </button>
                  )}
            {error && <p className="text-danger">{error}</p>}
        </div>
    );
}

// Body is a reply's words with its tags as links; a tag of someone you don't
// see is a plain @someone.
function Body({ comment: c }: { comment: Comment }) {
    return (
        <>
            {parts(c.body, c.mentions).map((p, i) =>
                typeof p === "string" ? (
                    p
                ) : p.name ? (
                    <PersonLink key={i} id={p.id} name={`@${p.name}`} />
                ) : (
                    <span key={i}>@someone</span>
                ),
            )}
        </>
    );
}
