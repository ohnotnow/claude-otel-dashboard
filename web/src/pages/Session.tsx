import { useState } from 'react';

import { Console, Panel } from '../components/console';
import { Feed } from '../components/feed';
import { Inspector, type Subject } from '../components/inspector';
import { Waterfall } from '../components/waterfall';
import { useLiveEvents } from '../hooks/use-live-events';
import type { SessionPage } from '../types';

export default function Session(page: SessionPage & { reload: () => void }) {
    const { session, project, projects, spans, reload } = page;
    const [subject, setSubject] = useState<Subject | null>(null);
    const { events, connected } = useLiveEvents(page.events, (event) => event.claude_session_id === session.id, reload);

    const turns = [...Map.groupBy(spans, (span) => span.trace_id).entries()];
    const title = `${project.name} ${session.session_uuid.slice(0, 8)}`;

    return (
        <Console title={title} connected={connected} failing={false} projects={projects} current={project}>
            <title>{title}</title>

            <Panel title="Turns" aside={<span className="font-mono text-base">{session.model}</span>}>
                {turns.length === 0 && (
                    <p className="text-lg">No traces for this session. They need tracing switched on in Claude Code.</p>
                )}
                {turns.map(([traceId, turn]) => (
                    <Waterfall key={traceId} spans={turn} onInspect={setSubject} />
                ))}
            </Panel>

            <Panel title="Activity">
                <Feed events={events} onInspect={setSubject} />
            </Panel>

            {subject && <Inspector subject={subject} onClose={() => setSubject(null)} />}
        </Console>
    );
}
