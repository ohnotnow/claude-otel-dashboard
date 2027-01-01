import { useState } from 'react';

import { count, dollars, duration, time, words } from '../lib/format';
import type { Project, TelemetryEvent } from '../types';
import { Panel } from './console';
import type { Subject } from './inspector';
import { Captured } from './streamer';

interface Props {
    events: TelemetryEvent[];
    projects?: Project[];
    onInspect: (subject: Subject) => void;
}

/** What happened, newest first. Routine events stay out of the way until asked for. */
export function Feed({ events, projects, onInspect }: Props) {
    const [showRoutine, setShowRoutine] = useState(false);
    const routine = events.filter((event) => event.routine).length;
    const shown = showRoutine ? events : events.filter((event) => !event.routine);
    const names = new Map(projects?.map(({ id, name }) => [id, name]));

    return (
        <Panel
            title="Activity"
            aside={
                routine > 0 && (
                    <button
                        type="button"
                        onClick={() => setShowRoutine(!showRoutine)}
                        className="cursor-pointer rounded-full bg-edge px-5 py-2 font-display text-xl font-bold uppercase hover:bg-cream hover:text-ink"
                    >
                        {showRoutine ? 'Hide' : 'Show'} {routine} routine {routine === 1 ? 'event' : 'events'}
                    </button>
                )
            }
        >
            {shown.length === 0 && (
                <p className="py-8 text-center text-lg">Nothing yet. Events appear here as Claude Code reports them.</p>
            )}
            <ol className="relative max-h-[42rem] overflow-y-auto">
                {shown.map((event) => (
                    <li key={event.id}>
                        <button
                            type="button"
                            onClick={() => onInspect({ kind: 'events', id: event.id, title: words(event.name) })}
                            className="grid w-full cursor-pointer grid-cols-[auto_minmax(0,1fr)] items-center gap-x-4 gap-y-1 rounded-lg px-2 py-2 text-left hover:bg-edge md:grid-cols-[6rem_11rem_minmax(0,1fr)_auto]"
                        >
                            <time dateTime={event.occurred_at} className="font-mono text-base text-cream/80">
                                {time(event.occurred_at)}
                            </time>
                            <span
                                className={`justify-self-start rounded-md px-3 py-0.5 font-display text-lg font-bold text-ink uppercase ${chipColour(event)}`}
                            >
                                {event.failed && 'Failed: '}
                                {event.tool_name ?? words(event.name)}
                            </span>
                            <span className="col-span-2 min-w-0 truncate font-mono text-base md:col-span-1">
                                {projects && <span className="mr-3 text-cyan">{names.get(event.project_id)}</span>}
                                {event.agent_id && <span className="mr-3 text-violet">subagent</span>}
                                {event.name === 'tool_decision' && <span className="mr-3">decision</span>}
                                {event.summary ? <Captured text={event.summary} /> : event.model}
                            </span>
                            <span className="col-span-2 font-mono text-base text-cream/80 md:col-span-1 md:text-right">
                                {measurements(event)}
                            </span>
                        </button>
                    </li>
                ))}
            </ol>
        </Panel>
    );
}

function chipColour(event: TelemetryEvent): string {
    if (event.failed) return 'bg-alert';
    if (event.name === 'user_prompt') return 'bg-amber';
    if (event.name === 'assistant_response') return 'bg-peach';
    if (event.name === 'tool_decision') return 'bg-sky';
    if (event.tool_name) return 'bg-cyan';
    if (event.name.startsWith('api_')) return 'bg-violet';

    return 'bg-cream/70';
}

function measurements(event: TelemetryEvent): string {
    return [
        event.output_tokens !== null && `${count(event.output_tokens)} out`,
        event.cost_micros !== null && dollars(event.cost_micros),
        event.duration_ms !== null && duration(event.duration_ms),
    ]
        .filter(Boolean)
        .join('  ');
}
