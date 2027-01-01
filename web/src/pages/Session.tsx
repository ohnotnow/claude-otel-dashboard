import { useState } from 'react';

import { ClearData } from '../components/clear-data';
import { Console, Panel } from '../components/console';
import { Inspector, type Subject } from '../components/inspector';
import { plural, Turns } from '../components/turns';
import { useLiveEvents } from '../hooks/use-live-events';
import { dollars } from '../lib/format';
import type { SessionPage } from '../types';

export default function Session(page: SessionPage & { reload: () => void }) {
    const { session, project, projects, turns, background, reload } = page;
    const [subject, setSubject] = useState<Subject | null>(null);
    const { events, connected } = useLiveEvents(page.events, (event) => event.claude_session_id === session.id, reload);

    const title = `${project.name} ${session.session_uuid.slice(0, 8)}`;
    const spend = turns.reduce((sum, turn) => sum + turn.cost_micros, background.cost_micros);

    return (
        <Console title={title} connected={connected} events={events} projects={projects} current={project}>
            <title>{title}</title>

            <Panel
                title="Prompts"
                aside={
                    <div className="flex flex-wrap items-baseline gap-x-5 gap-y-2 font-mono text-base">
                        <span>{session.model}</span>
                        <span className="text-amber">{dollars(spend)}</span>
                        <ClearData
                            path={`/sessions/${session.id}`}
                            label="Clear this session"
                            question="Clear this session?"
                        >
                            This deletes every prompt, reply and cost recorded for this session.
                        </ClearData>
                    </div>
                }
            >
                {turns.length === 0 && (
                    <p className="text-lg">No prompts yet. They need tracing switched on in Claude Code.</p>
                )}
                <Turns session={session.id} project={project} turns={turns} onInspect={setSubject} />
                {background.requests > 0 && (
                    <p className="mt-4 border-t border-edge px-2 pt-4 text-base text-cream/80">
                        Claude Code also made {plural(background.requests, 'model call')} of its own, such as for
                        summaries, costing {dollars(background.cost_micros)}.
                    </p>
                )}
            </Panel>

            {subject && <Inspector subject={subject} onClose={() => setSubject(null)} />}
        </Console>
    );
}
