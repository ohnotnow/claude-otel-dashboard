import { type ReactNode, useEffect, useState } from 'react';

import { time } from '../lib/format';
import { Link } from '../lib/router';
import type { Project, TelemetryEvent } from '../types';
import { useStreamer } from './streamer';
import { UpdateNotice } from './update-notice';

const RAIL_COLOURS = ['bg-cyan', 'bg-violet', 'bg-peach', 'bg-sky', 'bg-lime'];

const RECENT = 2 * 60 * 1000;

export const projectColour = (id: number) => RAIL_COLOURS[id % RAIL_COLOURS.length];

interface Props {
    title: ReactNode;
    connected: boolean;
    /** Newest first. */
    events: TelemetryEvent[];
    projects: Project[];
    current?: Project | null;
    query?: string;
    children: ReactNode;
}

/** The LCARS frame around every page. */
export function Console({ title, connected, events, projects, current, query = '', children }: Props) {
    const { streaming, toggle } = useStreamer();

    return (
        <div className="mx-auto grid min-h-screen max-w-[120rem] grid-rows-[auto_auto_1fr] gap-3 p-3 lg:grid-cols-[14rem_minmax(0,1fr)] lg:grid-rows-[auto_1fr]">
            <header className="flex flex-wrap items-stretch gap-3 lg:col-span-2">
                <div className="scanlines flex grow flex-wrap items-center justify-between gap-x-6 gap-y-1 rounded-3xl bg-amber px-6 py-4 text-ink lg:rounded-bl-none">
                    <h1 className="font-display text-4xl font-extrabold tracking-wide uppercase">{title}</h1>
                    <p className="flex items-center gap-3 font-mono text-lg font-semibold">
                        <Status connected={connected} latest={events[0]?.occurred_at} />
                    </p>
                </div>
                <RedAlert events={events} />
                <button
                    type="button"
                    aria-pressed={streaming}
                    onClick={toggle}
                    className={`cursor-pointer rounded-3xl px-6 py-3 font-display text-2xl font-extrabold uppercase ${streaming ? 'scanlines bg-violet text-ink' : 'bg-panel text-cream hover:bg-edge'}`}
                >
                    Streamer {streaming ? 'on' : 'off'}
                </button>
            </header>

            <nav aria-label="Projects" className="flex gap-2 overflow-x-auto lg:-mt-3 lg:flex-col lg:overflow-visible">
                <RailLink href={`/${query}`} colour="bg-amber lg:rounded-t-none lg:pt-10" active={!current}>
                    All projects
                </RailLink>
                {projects.map((project) => (
                    <RailLink
                        key={project.id}
                        href={`/projects/${project.id}${query}`}
                        colour={projectColour(project.id)}
                        active={current?.id === project.id}
                    >
                        {project.name}
                    </RailLink>
                ))}
                <div aria-hidden="true" className="hidden grow rounded-b-3xl rounded-l-md bg-panel lg:block" />
            </nav>

            <main className="flex min-w-0 flex-col gap-3">
                <UpdateNotice />
                {children}
            </main>
        </div>
    );
}

function RailLink(props: { href: string; colour: string; active: boolean; children: ReactNode }) {
    return (
        <Link
            href={props.href}
            aria-current={props.active ? 'page' : undefined}
            className={`scanlines block shrink-0 rounded-md px-4 py-3 text-right font-display text-xl font-bold break-words text-ink uppercase ${props.colour} ${props.active ? 'border-r-12 border-cream' : 'opacity-80 hover:opacity-100'}`}
        >
            {props.children}
        </Link>
    );
}

export function Panel({ title, aside, children }: { title: string; aside?: ReactNode; children: ReactNode }) {
    return (
        <section aria-label={title} className="min-w-0 rounded-3xl bg-panel p-5">
            <div className="mb-4 flex flex-wrap items-baseline justify-between gap-3">
                <h2 className="font-display text-2xl font-bold tracking-wide text-amber uppercase">{title}</h2>
                {aside}
            </div>
            {children}
        </section>
    );
}

/** The time, and whether anything is happening. Claude can think for a while between events. */
function Status({ connected, latest }: { connected: boolean; latest?: string }) {
    const now = useNow();
    const active = latest !== undefined && now.getTime() - Date.parse(latest) < RECENT;
    const [label, colour] = !connected
        ? ['Reconnecting', 'bg-alert']
        : active
          ? ['Live', 'bg-lime']
          : ['Idle', 'bg-sky'];

    return (
        <>
            <time dateTime={now.toISOString()}>{time(now)}</time>
            <span className="rounded-full bg-ink px-3 py-1 text-base text-cream">
                <span aria-hidden="true" className={`mr-2 inline-block size-3 rounded-full ${colour}`} />
                {label}
            </span>
        </>
    );
}

/** Only there when something is wrong: Claude Code's calls to the API have been failing. */
function RedAlert({ events }: { events: TelemetryEvent[] }) {
    const now = useNow();
    const failing = events.some(
        (event) =>
            event.name.startsWith('api_') && event.failed && now.getTime() - Date.parse(event.occurred_at) < RECENT,
    );

    return (
        <div role="alert" className="contents">
            {failing && (
                <p className="scanlines flex items-center rounded-3xl bg-alert px-6 font-display text-2xl font-extrabold text-ink uppercase motion-safe:animate-pulse">
                    Red alert: API errors
                </p>
            )}
        </div>
    );
}

function useNow(): Date {
    const [now, setNow] = useState(() => new Date());

    useEffect(() => {
        const timer = setInterval(() => setNow(new Date()), 1000);

        return () => clearInterval(timer);
    }, []);

    return now;
}
