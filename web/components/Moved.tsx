"use client";

import { useState } from "react";
import { Alert, Button } from "@mantine/core";
import { IconArrowRight, IconFingerprint } from "@tabler/icons-react";
import type { InviteLink } from "@/interfaces/api";
import { api, useMeta } from "@/lib/api";
import { passkeyError, useAuth } from "@/lib/auth";

// Moved shows on the site's old address (MOVED_FROM; /meta's moved_to). Old
// passkeys only work here, so you sign in here, then "Move my account" makes a
// one-time link that adds a passkey for the new address and opens it there.
export function Moved() {
    const meta = useMeta();
    const { me, signIn } = useAuth();
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string>();
    const to = meta?.moved_to;
    if (!to) return null;
    const host = to.replace(/^https?:\/\//, "");

    const run = async (f: () => Promise<unknown>) => {
        setBusy(true);
        setError(undefined);
        try {
            await f();
        } catch (e) {
            setError(passkeyError(e));
            setBusy(false);
        }
    };
    const move = () =>
        run(async () => {
            const link = await api<InviteLink>("/auth/move", { method: "POST" });
            window.location.href = link.url;
        });
    const signInHere = () =>
        run(async () => {
            await signIn();
            setBusy(false);
        });

    return (
        <section aria-label="We moved" className="mb-8 flex flex-col gap-4 rounded-xl bg-panel p-5">
            <h2 className="text-2xl font-bold">prulights has a new home</h2>
            <p className="text-lg text-muted">
                It&apos;s now at <strong className="text-fg">{host}</strong>.{" "}
                {me
                    ? "Move your account there: you'll make a new passkey, and everything you've logged comes along."
                    : "Sign in here first, then move your account there. Everything you've logged comes along."}
            </p>
            {me ? (
                <Button
                    size="lg"
                    fullWidth
                    className="sm:w-auto sm:self-start"
                    rightSection={<IconArrowRight />}
                    loading={busy}
                    onClick={move}
                >
                    Move my account
                </Button>
            ) : me === null ? (
                <Button
                    size="lg"
                    fullWidth
                    className="sm:w-auto sm:self-start"
                    leftSection={<IconFingerprint />}
                    loading={busy}
                    onClick={signInHere}
                >
                    Sign in
                </Button>
            ) : null}
            {error && (
                <Alert color="red" variant="light">
                    {error}
                </Alert>
            )}
            <a
                href={to}
                className="inline-flex min-h-11 items-center self-start text-base text-muted underline hover:text-fg"
            >
                Just open {host}
            </a>
        </section>
    );
}
