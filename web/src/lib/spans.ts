import type { TelemetrySpan } from '../types';

interface Row {
    span: TelemetrySpan;
    depth: number;
}

const LONG_WAIT_US = 1_000_000;

export const startOf = (span: TelemetrySpan) => Date.parse(span.started_at);

/** Every step worth a row, in order, with how deeply each is nested. */
export function nest(spans: TelemetrySpan[]): Row[] {
    const known = new Set(spans.map((span) => span.span_id));
    const children = Map.groupBy(
        spans.toSorted((a, b) => startOf(a) - startOf(b) || a.id - b.id),
        // A parent is exported when it finishes, which can be long after its children...
        (span) => (span.parent_span_id && known.has(span.parent_span_id) ? span.parent_span_id : 'root'),
    );

    const descend = (parent: string, depth: number): Row[] =>
        (children.get(parent) ?? []).flatMap((span) =>
            deservesRow(span)
                ? [{ span, depth }, ...descend(span.span_id, depth + 1)]
                : // Tools can run other tools, so what's inside a folded step moves up a level...
                  descend(span.span_id, depth),
        );

    return descend('root', 0);
}

/** Every tool call has a span for its approval and another for running. Usually neither adds anything. */
function deservesRow(span: TelemetrySpan): boolean {
    if (span.name === 'tool.blocked_on_user') return span.duration_us >= LONG_WAIT_US;
    // Claude Code marks a failure here, and not on the tool call itself...
    if (span.name === 'tool.execution') return span.failed;

    return true;
}
