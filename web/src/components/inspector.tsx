import { useEffect, useRef, useState } from 'react';

import { words } from '../lib/format';
import { isPersonal } from '../lib/redact';
import { Captured, useStreamer } from './streamer';

export interface Subject {
    kind: 'events' | 'spans';
    id: number;
    title: string;
}

type Attributes = Record<string, unknown>;

interface Details {
    attributes: Attributes;
    events?: { name: string; attributes: Attributes }[];
}

const HEADLINES = [
    'prompt',
    'user_prompt',
    'response',
    'full_command',
    'tool_parameters',
    'tool_input',
    'output',
    'content',
    'diff',
    'error',
];

/** Everything Claude Code sent about one event or span. */
export function Inspector({ subject, onClose }: { subject: Subject; onClose: () => void }) {
    const dialog = useRef<HTMLDialogElement>(null);
    const [details, setDetails] = useState<Details | null>(null);
    const [failed, setFailed] = useState(false);

    useEffect(() => dialog.current?.showModal(), []);

    useEffect(() => {
        const request = new AbortController();

        fetch(`/api/${subject.kind}/${subject.id}`, {
            headers: { Accept: 'application/json' },
            signal: request.signal,
        })
            .then((response) => (response.ok ? response.json() : Promise.reject(new Error(response.statusText))))
            .then(setDetails)
            .catch(() => request.signal.aborted || setFailed(true));

        return () => request.abort();
    }, [subject]);

    return (
        <dialog
            ref={dialog}
            onClose={onClose}
            onClick={(event) => event.target === dialog.current && dialog.current.close()}
            aria-labelledby="inspector-title"
            className="m-0 ml-auto h-full max-h-none w-full max-w-4xl bg-panel text-cream backdrop:bg-black/70"
        >
            <div className="min-h-full p-6">
                <div className="scanlines mb-6 flex items-center justify-between gap-4 rounded-3xl bg-amber px-6 py-3 text-ink">
                    <h2 id="inspector-title" className="font-display text-3xl font-extrabold uppercase">
                        {subject.title}
                    </h2>
                    <button
                        type="button"
                        onClick={() => dialog.current?.close()}
                        className="cursor-pointer rounded-full bg-ink px-5 py-2 font-display text-xl font-bold text-cream uppercase"
                    >
                        Close
                    </button>
                </div>
                {failed && <p role="alert">Couldn&apos;t load the details. Close this and try again.</p>}
                {!details && !failed && <p role="status">Loading…</p>}
                {details && <Fields attributes={details.attributes} />}
                {details?.events?.map((event, index) => (
                    <section key={index} className="mt-8">
                        <h3 className="mb-3 font-display text-2xl font-bold text-cyan uppercase">
                            {words(event.name)}
                        </h3>
                        <Fields attributes={event.attributes} />
                    </section>
                ))}
            </div>
        </dialog>
    );
}

function Fields({ attributes }: { attributes: Attributes }) {
    const rank = (key: string) => (HEADLINES.includes(key) ? HEADLINES.indexOf(key) : HEADLINES.length);
    const entries = Object.entries(attributes).toSorted(([a], [b]) => rank(a) - rank(b) || a.localeCompare(b, 'en-GB'));

    return (
        <dl className="space-y-4">
            {entries.map(([name, value]) => (
                <Field key={name} name={name} text={readable(value)} />
            ))}
        </dl>
    );
}

function Field({ name, text }: { name: string; text: string }) {
    const { streaming } = useStreamer();
    const [revealed, setRevealed] = useState(false);
    const isContent = HEADLINES.includes(name) || isPersonal(name) || text.length > 60 || /[\s/\\@]/.test(text);

    return (
        <div>
            <dt className="flex items-center gap-4 font-display text-lg font-semibold tracking-wide text-amber">
                {name}
                {streaming && isContent && !isPersonal(name) && (
                    <button
                        type="button"
                        onClick={() => setRevealed(!revealed)}
                        className="cursor-pointer rounded-full bg-violet px-3 text-base text-ink"
                    >
                        {revealed ? 'Hide' : 'Reveal'}
                        <span className="sr-only"> {name}</span>
                    </button>
                )}
            </dt>
            <dd className="font-mono text-base break-words whitespace-pre-wrap">
                <Captured text={text} revealed={revealed || !isContent} />
            </dd>
        </div>
    );
}

/** Tool inputs arrive as JSON inside a string, so lay those out too. */
function readable(value: unknown): string {
    if (typeof value !== 'string') return JSON.stringify(value, null, 2);
    if (!/^[[{]/.test(value)) return value;

    try {
        return JSON.stringify(JSON.parse(value), null, 2);
    } catch {
        return value;
    }
}
