import { expect, it } from 'vite-plus/test';

import type { TelemetrySpan } from '../types';
import { nest } from './spans';

let id = 0;

const span = (span_id: string, parent: string | null, name: string, extra: Partial<TelemetrySpan> = {}) => ({
    id: ++id,
    trace_id: 'trace',
    span_id,
    parent_span_id: parent,
    name,
    summary: null,
    failed: false,
    started_at: '2027-01-01T18:00:00.000Z',
    duration_us: 5000,
    ...extra,
});

const rows = (spans: TelemetrySpan[]) => nest(spans).map(({ span, depth }) => `${depth} ${span.span_id}`);

it('folds quick approvals and successful runs into their tool call', () => {
    expect(
        rows([
            span('turn', null, 'interaction'),
            span('outer', 'turn', 'tool'),
            span('outer-wait', 'outer', 'tool.blocked_on_user'),
            span('outer-run', 'outer', 'tool.execution'),
            span('inner', 'outer-run', 'tool'),
            span('inner-run', 'inner', 'tool.execution'),
            span('model', 'turn', 'llm_request'),
        ]),
    ).toEqual(['0 turn', '1 outer', '2 inner', '1 model']);
});

it('keeps long waits and failures', () => {
    expect(
        rows([
            span('tool', null, 'tool'),
            span('wait', 'tool', 'tool.blocked_on_user', { duration_us: 1_000_000 }),
            span('run', 'tool', 'tool.execution', { failed: true }),
        ]),
    ).toEqual(['0 tool', '1 wait', '1 run']);
});

it('shows steps whose parent has not finished yet', () => {
    expect(rows([span('tool', 'unfinished-turn', 'tool'), span('run', 'tool', 'tool.execution')])).toEqual(['0 tool']);
});
