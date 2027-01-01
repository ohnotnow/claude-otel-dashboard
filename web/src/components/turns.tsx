import { useEffect, useState } from 'react';

import { fetchJson } from '../lib/api';
import { count, dollars, duration, time } from '../lib/format';
import type { Failure, Project, TelemetryEvent, TelemetrySpan, Turn } from '../types';
import { FailureList } from './failures';
import type { Subject } from './inspector';
import { Captured } from './streamer';
import { Waterfall } from './waterfall';

interface Props {
    session: number;
    project: Project;
    turns: Turn[];
    onInspect: (subject: Subject) => void;
}

/** A session as one line per prompt. Opening a line shows what was said and where the time went. */
export function Turns({ session, project, turns, onInspect }: Props) {
    const [open, setOpen] = useState<string | null>(null);

    return (
        <ol>
            {turns.map((turn, index) => {
                const isOpen = open === turn.trace_id;

                return (
                    <li key={turn.trace_id} className="border-t border-edge first:border-t-0">
                        <button
                            type="button"
                            aria-expanded={isOpen}
                            onClick={() => setOpen(isOpen ? null : turn.trace_id)}
                            className="grid w-full cursor-pointer grid-cols-[auto_minmax(0,1fr)] items-baseline gap-x-4 gap-y-1 rounded-lg px-2 py-3 text-left hover:bg-edge md:grid-cols-[auto_6rem_minmax(0,1fr)_auto]"
                        >
                            <span aria-hidden="true" className={`text-amber ${isOpen ? 'rotate-90' : ''}`}>
                                ▶
                            </span>
                            <time dateTime={turn.started_at} className="font-mono text-base text-cream/80">
                                {time(turn.started_at)}
                            </time>
                            <span className="col-span-2 min-w-0 truncate text-lg font-semibold md:col-span-1">
                                {turn.prompt ? <Captured text={turn.prompt} /> : 'No prompt recorded'}
                            </span>
                            <span className="col-span-2 flex flex-wrap gap-x-5 font-mono text-base md:col-span-1">
                                {turn.failures > 0 && <span className="text-alert">{turn.failures} failed</span>}
                                <span>{plural(turn.tool_calls, 'tool call')}</span>
                                <span>
                                    {duration(Date.parse(turn.last_seen_at) - Date.parse(turn.started_at))}
                                    {index === 0 && !turn.finished && ' so far'}
                                </span>
                                <span className="text-amber">{dollars(turn.cost_micros)}</span>
                            </span>
                        </button>
                        {isOpen && <Details session={session} project={project} turn={turn} onInspect={onInspect} />}
                    </li>
                );
            })}
        </ol>
    );
}

interface TurnDetails {
    messages: TelemetryEvent[];
    failures: Failure[];
    spans: TelemetrySpan[];
}

function Details({ session, project, turn, onInspect }: Omit<Props, 'turns'> & { turn: Turn }) {
    const [details, setDetails] = useState<TurnDetails | null>(null);
    const [failed, setFailed] = useState(false);

    useEffect(() => {
        const request = new AbortController();

        fetchJson<TurnDetails>(`/sessions/${session}/turns/${turn.trace_id}`, request.signal)
            .then((found) => {
                setDetails(found);
                setFailed(false);
            })
            .catch(() => request.signal.aborted || setFailed(true));

        return () => request.abort();
        // The last two change as a turn goes on, so an open one keeps up...
    }, [session, turn.trace_id, turn.last_seen_at, turn.finished]);

    if (!details) return <p role="status">{failed ? "Couldn't load this prompt." : 'Loading…'}</p>;

    return (
        <div className="space-y-5 px-2 pt-2 pb-6">
            <ul>
                {details.messages.map((message) => (
                    <li key={message.id}>
                        <button
                            type="button"
                            onClick={() =>
                                onInspect({ kind: 'events', id: message.id, title: speaker(message).toLowerCase() })
                            }
                            className="grid w-full cursor-pointer grid-cols-[5rem_minmax(0,1fr)] gap-x-4 rounded-lg px-2 py-2 text-left hover:bg-edge"
                        >
                            <span className="font-display text-lg font-bold text-amber uppercase">
                                {speaker(message)}
                            </span>
                            <span className="line-clamp-4 break-words whitespace-pre-line">
                                <Captured text={message.summary ?? ''} />
                            </span>
                        </button>
                    </li>
                ))}
            </ul>
            {details.failures.length > 0 && (
                <section aria-label="Failures">
                    <h3 className="mb-1 px-2 font-display text-lg font-bold text-alert uppercase">What failed</h3>
                    <FailureList
                        failures={details.failures}
                        projects={[project]}
                        project={project}
                        onInspect={onInspect}
                    />
                </section>
            )}
            {details.spans.length > 0 ? (
                <Waterfall spans={details.spans} project={project} onInspect={onInspect} />
            ) : (
                <p>No timings for this prompt yet.</p>
            )}
        </div>
    );
}

const speaker = (message: TelemetryEvent) => (message.name === 'user_prompt' ? 'You' : 'Claude');

export const plural = (amount: number, thing: string) => `${count(amount)} ${thing}${amount === 1 ? '' : 's'}`;
