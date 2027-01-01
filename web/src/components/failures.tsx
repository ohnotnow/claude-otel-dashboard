import { useEffect, useState } from 'react';

import { fetchJson } from '../lib/api';
import { shortenPaths } from '../lib/paths';
import type { Failure, Project } from '../types';
import { Drawer } from './drawer';
import { EventRow } from './feed';
import type { Subject } from './inspector';
import { Captured } from './streamer';

/** All Claude Code says about a shell command that failed. */
const NO_REASON = 'Shell command failed';

interface ListProps {
    failures: Failure[];
    projects: Project[];
    /** Set when every failure is from one project, so there's no need to name it. */
    project?: Project | null;
    onInspect: (subject: Subject) => void;
}

/** What went wrong, and why where that's known. */
export function FailureList({ failures, projects, project, onInspect }: ListProps) {
    const names = new Map(projects.map(({ id, name }) => [id, name]));

    return (
        <>
            <ul>
                {failures.map((failure) => (
                    <li key={failure.id}>
                        <EventRow
                            event={failure}
                            name={names.get(failure.project_id)}
                            named={!project}
                            onInspect={onInspect}
                        >
                            {failure.error && failure.error !== NO_REASON && failure.error !== failure.summary && (
                                <span className="col-span-full line-clamp-3 font-mono text-base break-words text-alert">
                                    <Captured text={shortenPaths(failure.error)} />
                                </span>
                            )}
                        </EventRow>
                    </li>
                ))}
            </ul>
            {failures.some(({ error }) => error === NO_REASON) && (
                <p className="mt-3 px-2 text-base text-cream/80">
                    Claude Code says when a shell command fails, but not what it printed.
                </p>
            )}
        </>
    );
}

interface DrawerProps extends Omit<ListProps, 'failures'> {
    since: string;
    /** Only this tool's failures. */
    tool?: string;
    onClose: () => void;
}

/** Everything that went wrong in the period shown. */
export function FailuresDrawer({ since, tool, onClose, ...list }: DrawerProps) {
    const [failures, setFailures] = useState<Failure[] | null>(null);
    const [failed, setFailed] = useState(false);
    const project = list.project?.id;

    useEffect(() => {
        const request = new AbortController();
        const query = new URLSearchParams({ since });
        if (project) query.set('project', String(project));
        if (tool) query.set('tool', tool);

        fetchJson<Failure[]>(`/failures?${query}`, request.signal)
            .then(setFailures)
            .catch(() => request.signal.aborted || setFailed(true));

        return () => request.abort();
    }, [since, project, tool]);

    return (
        <Drawer title={tool ? `${tool} failures` : 'Failures'} onClose={onClose}>
            {failed && <p role="alert">Couldn&apos;t load the failures. Close this and try again.</p>}
            {!failures && !failed && <p role="status">Loading…</p>}
            {failures && <FailureList failures={failures} {...list} />}
        </Drawer>
    );
}
