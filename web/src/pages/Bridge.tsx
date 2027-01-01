import { useState } from 'react';

import { Bars } from '../components/bars';
import { ClearData } from '../components/clear-data';
import { Console, Panel, projectColour } from '../components/console';
import { FailuresDrawer } from '../components/failures';
import { Feed } from '../components/feed';
import { Inspector, type Subject } from '../components/inspector';
import { Captured } from '../components/streamer';
import { useLiveEvents } from '../hooks/use-live-events';
import { count, dollars, duration, time } from '../lib/format';
import { Link } from '../lib/router';
import type { BridgePage, Usage } from '../types';

const PERIODS = [
    { hours: 1, label: '1 hour' },
    { hours: 3, label: '3 hours' },
    { hours: 24, label: '1 day' },
    { hours: 168, label: '7 days' },
];

/** How many sessions to list until asked for the rest. */
const FEW_SESSIONS = 12;

export default function Bridge(page: BridgePage & { reload: () => void }) {
    const { project, projects, hours, usage, sessions, reload } = page;
    const [subject, setSubject] = useState<Subject | null>(null);
    // Which failures are open: a tool's, or '' for all of them. The period is fixed on opening, so it can't shift...
    const [failures, setFailures] = useState<{ tool: string; since: string } | null>(null);
    const [showAll, setShowAll] = useState(false);
    const showFailures = (tool: string) => setFailures({ tool, since: usage.buckets[0].starts_at });
    const { events, connected } = useLiveEvents(
        page.events,
        (event) => !project || event.project_id === project.id,
        reload,
    );

    const { totals } = usage;
    const promptTokens = totals.input_tokens + totals.cache_read_tokens + totals.cache_creation_tokens;
    const path = project ? `/projects/${project.id}` : '/';
    const names = new Map(projects.map(({ id, name }) => [id, name]));

    return (
        <Console
            title={project?.name ?? 'Bridge'}
            connected={connected}
            events={events}
            projects={projects}
            current={project}
            query={`?hours=${hours}`}
        >
            <title>{project?.name ?? 'Bridge'}</title>

            <div className="flex flex-wrap justify-between gap-2">
                <nav aria-label="Period" className="flex flex-wrap gap-2">
                    {PERIODS.map((period) => (
                        <Link
                            key={period.hours}
                            href={`${path}?hours=${period.hours}`}
                            aria-current={period.hours === hours ? 'true' : undefined}
                            className={`rounded-full px-5 py-2 font-display text-xl font-bold uppercase ${period.hours === hours ? 'bg-cream text-ink' : 'bg-panel hover:bg-edge'}`}
                        >
                            {period.label}
                        </Link>
                    ))}
                </nav>
                {projects.length > 0 && (
                    <ClearData
                        path={project ? `/projects/${project.id}` : '/projects'}
                        label={project ? 'Clear this project' : 'Clear all data'}
                        question={project ? `Clear ${project.name}?` : 'Clear every project?'}
                    >
                        This deletes every session, prompt and cost recorded for{' '}
                        {project ? 'this project' : 'all projects'}, not only the period shown.
                    </ClearData>
                )}
            </div>

            <dl className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
                <Tile label="Spend" value={dollars(totals.cost_micros)} colour="bg-amber" />
                <Tile label="Prompts" value={count(totals.prompts)} colour="bg-peach" />
                <Tile label="API calls" value={count(totals.requests)} colour="bg-violet" />
                <Tile label="Tool calls" value={count(totals.tool_calls)} colour="bg-cyan" />
                <Tile label="Cache hits" value={percentage(totals.cache_read_tokens, promptTokens)} colour="bg-lime" />
                <Tile
                    label="Failures"
                    value={count(totals.failures)}
                    colour={totals.failures ? 'bg-alert' : 'bg-sky'}
                    onOpen={totals.failures ? () => showFailures('') : undefined}
                />
            </dl>

            <div className="grid gap-3 xl:grid-cols-2">
                <Panel title="Spend">
                    <Bars
                        caption="Spend over time"
                        buckets={usage.buckets}
                        format={dollars}
                        series={[{ label: 'Spend', colour: 'bg-amber', value: (bucket) => bucket.cost_micros }]}
                    />
                </Panel>
                <Panel title="Output tokens">
                    <Bars
                        caption="Output tokens over time"
                        buckets={usage.buckets}
                        format={count}
                        series={[
                            { label: 'Output tokens', colour: 'bg-violet', value: (bucket) => bucket.output_tokens },
                        ]}
                    />
                </Panel>
                <Panel
                    title="Sessions"
                    aside={
                        sessions.length > FEW_SESSIONS && (
                            <button
                                type="button"
                                onClick={() => setShowAll(!showAll)}
                                className="cursor-pointer rounded-full bg-edge px-5 py-2 font-display text-xl font-bold uppercase hover:bg-cream hover:text-ink"
                            >
                                {showAll ? `Show newest ${FEW_SESSIONS}` : `Show all ${sessions.length}`}
                                <span className="sr-only"> sessions</span>
                            </button>
                        )
                    }
                >
                    {sessions.length === 0 && <p>No sessions yet.</p>}
                    <ul className="relative max-h-[42rem] space-y-1 overflow-y-auto">
                        {sessions.slice(0, showAll ? undefined : FEW_SESSIONS).map((session) => (
                            <li key={session.id}>
                                <Link
                                    href={`/sessions/${session.id}`}
                                    className="flex items-center gap-4 rounded-lg px-2 py-2 text-lg hover:bg-edge"
                                >
                                    <span
                                        aria-hidden="true"
                                        className={`h-7 w-3 shrink-0 rounded-sm ${projectColour(session.project_id)}`}
                                    />
                                    <span className="shrink-0 font-semibold">{names.get(session.project_id)}</span>
                                    <span className="min-w-0 grow truncate text-cream/80">
                                        {session.last_prompt ? (
                                            <Captured text={session.last_prompt} />
                                        ) : (
                                            'No prompts yet'
                                        )}
                                    </span>
                                    <span className="shrink-0 font-mono text-base">{time(session.last_seen_at)}</span>
                                </Link>
                            </li>
                        ))}
                    </ul>
                </Panel>
                <Panel title="Tools">
                    <Tools tools={usage.tools.slice(0, 10)} onOpen={showFailures} />
                </Panel>
            </div>

            <Feed events={events} projects={projects} project={project} onInspect={setSubject} />

            {failures && (
                <FailuresDrawer
                    {...failures}
                    projects={projects}
                    project={project}
                    onInspect={setSubject}
                    onClose={() => setFailures(null)}
                />
            )}
            {subject && <Inspector subject={subject} onClose={() => setSubject(null)} />}
        </Console>
    );
}

interface TileProps {
    label: string;
    value: string;
    colour: string;
    /** Makes the whole tile a button. */
    onOpen?: () => void;
}

function Tile({ label, value, colour, onOpen }: TileProps) {
    return (
        <div
            className={`scanlines relative flex flex-col-reverse justify-end rounded-3xl px-5 py-4 text-ink ${colour} ${onOpen ? 'focus-within:outline-3 focus-within:outline-offset-3 focus-within:outline-cream hover:brightness-115' : ''}`}
        >
            <dt className="font-display text-xl font-bold uppercase">
                {label}
                {onOpen && <span aria-hidden="true"> ▸</span>}
            </dt>
            <dd className="font-display text-5xl font-extrabold">
                {onOpen ? (
                    <button
                        type="button"
                        aria-label={`${value} ${label.toLowerCase()}: show them`}
                        onClick={onOpen}
                        className="cursor-pointer outline-none after:absolute after:inset-0 after:rounded-3xl"
                    >
                        {value}
                    </button>
                ) : (
                    value
                )}
            </dd>
        </div>
    );
}

function Tools({ tools, onOpen }: { tools: Usage['tools']; onOpen: (tool: string) => void }) {
    if (tools.length === 0) return <p>No tool calls in this period.</p>;

    const most = Math.max(...tools.map((tool) => tool.calls));

    return (
        <ul className="space-y-3">
            {tools.map((tool) => (
                <li key={tool.name}>
                    <div className="flex flex-wrap justify-between gap-x-4 text-lg">
                        <span className="min-w-0 font-semibold break-words">{tool.name}</span>
                        <span className="font-mono text-base">
                            {tool.failures > 0 && (
                                <button
                                    type="button"
                                    onClick={() => onOpen(tool.name)}
                                    className="mr-4 cursor-pointer text-alert underline underline-offset-4 hover:text-cream"
                                >
                                    {tool.failures} failed
                                    <span className="sr-only"> {tool.name} calls: show them</span>
                                </button>
                            )}
                            {count(tool.calls)} × {duration(tool.duration_ms / tool.calls)}
                        </span>
                    </div>
                    <div aria-hidden="true" className="mt-1 h-3 rounded-sm bg-ink">
                        <div className="h-full rounded-sm bg-cyan" style={{ width: `${(tool.calls / most) * 100}%` }} />
                    </div>
                </li>
            ))}
        </ul>
    );
}

const percentage = (part: number, whole: number) => (whole ? `${Math.round((part / whole) * 100)}%` : 'n/a');
