import Link from "next/link";

// PersonLink is someone's name in bold, opening their page (/person?id=).
export function PersonLink({ id, name }: { id: number; name: string }) {
    return (
        <Link href={`/person?id=${id}`} className="font-bold underline-offset-4 hover:underline">
            {name}
        </Link>
    );
}
