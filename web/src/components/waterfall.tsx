import { duration, time, words } from '../lib/format';
import type { TelemetrySpan } from '../types';
import type { Subject } from './inspector';
import { Captured } from './streamer';

const COLOURS: Record<string, string> = {
    interaction: 'bg-amber',
    llm_request: 'bg-violet',
    tool: 'bg-cyan',
    'tool.blocked_on_user': 'bg-peach',
    'tool.execution': 'bg-sky',
};

const LABELS: Record<string, string> = {
    interaction: 'whole turn',
    llm_request: 'model call',
    'tool.blocked_on_user': 'waiting for approval',
    'tool.execution': 'running',
};

const labelOf = (span: TelemetrySpan) => LABELS[span.name] ?? words(span.name);

/** One turn, from prompt to answer, with every span nested under its parent. */
export function Waterfall({ spans, onInspect }: { spans: TelemetrySpan[]; onInspect: (subject: Subject) => void }) {
    const rows = nest(spans);
    const start = Math.min(...spans.map(startOf));
    const end = Math.max(...spans.map((span) => startOf(span) + span.duration_us / 1000));
    const length = Math.max(end - start, 1);
    const turn = spans.find((span) => span.name === 'interaction');

    return (
        <article className="border-t border-edge py-5 first:border-t-0 first:pt-0">
            <h3 className="mb-3 flex flex-wrap items-baseline gap-x-4 text-lg">
                <span className="font-mono text-cream/80">{time(new Date(start))}</span>
                <span className="min-w-0 grow truncate font-semibold">
                    {turn ? <Captured text={turn.summary ?? 'Turn'} /> : 'Turn in progress'}
                </span>
                <span className="font-mono">{duration(length)}</span>
            </h3>
            <ol>
                {rows.map(({ span, depth }) => (
                    <li key={span.id}>
                        <button
                            type="button"
                            onClick={() => onInspect({ kind: 'spans', id: span.id, title: labelOf(span) })}
                            className="grid w-full cursor-pointer grid-cols-[minmax(0,2fr)_minmax(0,3fr)_5rem] items-center gap-3 rounded-md px-1 py-1 text-left hover:bg-edge"
                        >
                            <span
                                className="truncate font-mono text-base"
                                style={{ paddingLeft: `${depth * 1.25}rem` }}
                            >
                                {span.failed && <strong className="text-alert">Failed </strong>}
                                {span.name === 'tool' && span.summary ? (
                                    <Captured text={span.summary} />
                                ) : (
                                    labelOf(span)
                                )}
                            </span>
                            <span aria-hidden="true" className="relative h-4 rounded-sm bg-ink">
                                <span
                                    className={`absolute inset-y-0 min-w-1 rounded-sm ${span.failed ? 'bg-alert' : (COLOURS[span.name] ?? 'bg-cream/70')}`}
                                    style={{
                                        left: `${((startOf(span) - start) / length) * 100}%`,
                                        width: `${(span.duration_us / 1000 / length) * 100}%`,
                                    }}
                                />
                            </span>
                            <span className="text-right font-mono text-base">{duration(span.duration_us / 1000)}</span>
                        </button>
                    </li>
                ))}
            </ol>
        </article>
    );
}

const startOf = (span: TelemetrySpan) => Date.parse(span.started_at);

function nest(spans: TelemetrySpan[]): { span: TelemetrySpan; depth: number }[] {
    const known = new Set(spans.map((span) => span.span_id));
    const children = Map.groupBy(
        spans.toSorted((a, b) => startOf(a) - startOf(b) || a.id - b.id),
        // A parent is exported when it finishes, which can be long after its children...
        (span) => (span.parent_span_id && known.has(span.parent_span_id) ? span.parent_span_id : 'root'),
    );

    const descend = (parent: string, depth: number): { span: TelemetrySpan; depth: number }[] =>
        (children.get(parent) ?? []).flatMap((span) => [{ span, depth }, ...descend(span.span_id, depth + 1)]);

    return descend('root', 0);
}
