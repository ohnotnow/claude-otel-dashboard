import { Head, Link, router } from '@inertiajs/react';
import { useState } from 'react';

import { Bars } from '../components/bars';
import { Console, Panel, projectColour } from '../components/console';
import { Feed } from '../components/feed';
import { Inspector, type Subject } from '../components/inspector';
import { useLiveEvents } from '../hooks/use-live-events';
import { count, dollars, duration, time } from '../lib/format';
import type { ClaudeSession, Project, TelemetryEvent, Usage } from '../types';

interface Props {
    project: Project | null;
    projects: Project[];
    hours: number;
    usage: Usage;
    sessions: ClaudeSession[];
    events: TelemetryEvent[];
}

const PERIODS = [
    { hours: 1, label: '1 hour' },
    { hours: 3, label: '3 hours' },
    { hours: 24, label: '1 day' },
    { hours: 168, label: '7 days' },
];

const ALERT_WINDOW = 2 * 60 * 1000;

export default function Bridge(props: Props) {
    // A fresh key per project, so one project's live feed never leaks into another's...
    return <ProjectBridge key={props.project?.id ?? 'all'} {...props} />;
}

function ProjectBridge({ project, projects, hours, usage, sessions, events: initial }: Props) {
    const [subject, setSubject] = useState<Subject | null>(null);
    const { events, connected } = useLiveEvents(
        initial,
        (event) => !project || event.project_id === project.id,
        () => router.reload({ only: ['usage', 'sessions', 'projects'] }),
    );

    const { totals } = usage;
    const promptTokens = totals.input_tokens + totals.cache_read_tokens + totals.cache_creation_tokens;
    const path = project ? `/projects/${project.id}` : '/';
    const names = new Map(projects.map(({ id, name }) => [id, name]));
    const failing = events.some(
        (event) => event.name === 'api_error' && Date.now() - Date.parse(event.occurred_at) < ALERT_WINDOW,
    );

    return (
        <Console
            title={project?.name ?? 'Bridge'}
            connected={connected}
            failing={failing}
            projects={projects}
            current={project}
            query={`?hours=${hours}`}
        >
            <Head title={project?.name ?? 'Bridge'} />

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
                <Panel title="Sessions">
                    {sessions.length === 0 && <p>No sessions yet.</p>}
                    <ul className="space-y-1">
                        {sessions.map((session) => (
                            <li key={session.id}>
                                <Link
                                    href={`/sessions/${session.id}`}
                                    className="flex items-center gap-4 rounded-lg px-2 py-2 text-lg hover:bg-edge"
                                >
                                    <span
                                        aria-hidden="true"
                                        className={`h-7 w-3 shrink-0 rounded-sm ${projectColour(session.project_id)}`}
                                    />
                                    <span className="font-semibold">{names.get(session.project_id)}</span>
                                    <span className="min-w-0 grow truncate font-mono text-base text-cream/80">
                                        {session.session_uuid.slice(0, 8)} {session.model}
                                    </span>
                                    <span className="font-mono text-base">{time(session.last_seen_at)}</span>
                                </Link>
                            </li>
                        ))}
                    </ul>
                </Panel>
                <Panel title="Tools">
                    <Tools tools={usage.tools.slice(0, 10)} />
                </Panel>
            </div>

            <Panel title="Activity">
                <Feed events={events} projects={project ? undefined : projects} onInspect={setSubject} />
            </Panel>

            {subject && <Inspector subject={subject} onClose={() => setSubject(null)} />}
        </Console>
    );
}

function Tile({ label, value, colour }: { label: string; value: string; colour: string }) {
    return (
        <div className={`scanlines flex flex-col-reverse justify-end rounded-3xl px-5 py-4 text-ink ${colour}`}>
            <dt className="font-display text-xl font-bold uppercase">{label}</dt>
            <dd className="font-display text-5xl font-extrabold">{value}</dd>
        </div>
    );
}

function Tools({ tools }: { tools: Usage['tools'] }) {
    if (tools.length === 0) return <p>No tool calls in this period.</p>;

    const most = Math.max(...tools.map((tool) => tool.calls));

    return (
        <ul className="space-y-3">
            {tools.map((tool) => (
                <li key={tool.name}>
                    <div className="flex flex-wrap justify-between gap-x-4 text-lg">
                        <span className="min-w-0 font-semibold break-words">{tool.name}</span>
                        <span className="font-mono text-base">
                            {tool.failures > 0 && <span className="mr-4 text-alert">{tool.failures} failed</span>}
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
