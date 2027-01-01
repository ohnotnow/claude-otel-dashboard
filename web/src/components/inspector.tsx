import { useEffect, useState } from 'react';

import { fetchJson } from '../lib/api';
import { words } from '../lib/format';
import { isPersonal } from '../lib/redact';
import { Drawer } from './drawer';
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
    const [details, setDetails] = useState<Details | null>(null);
    const [failed, setFailed] = useState(false);

    useEffect(() => {
        const request = new AbortController();

        fetchJson<Details>(`/${subject.kind}/${subject.id}`, request.signal)
            .then(setDetails)
            .catch(() => request.signal.aborted || setFailed(true));

        return () => request.abort();
    }, [subject]);

    return (
        <Drawer title={subject.title} onClose={onClose}>
            {failed && <p role="alert">Couldn&apos;t load the details. Close this and try again.</p>}
            {!details && !failed && <p role="status">Loading…</p>}
            {details && <Fields attributes={details.attributes} />}
            {details?.events?.map((event, index) => (
                <section key={index} className="mt-8">
                    <h3 className="mb-3 font-display text-2xl font-bold text-cyan uppercase">{words(event.name)}</h3>
                    <Fields attributes={event.attributes} />
                </section>
            ))}
        </Drawer>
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
