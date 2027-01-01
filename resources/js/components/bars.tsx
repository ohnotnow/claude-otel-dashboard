import { useState } from 'react';

import { dayTime, shortTime } from '../lib/format';
import type { Bucket } from '../types';

interface Series {
    label: string;
    colour: string;
    value: (bucket: Bucket) => number;
}

interface Props {
    caption: string;
    buckets: Bucket[];
    series: Series[];
    format: (value: number) => string;
}

/** Stacked bars over time, first series at the bottom. */
export function Bars({ caption, buckets, series, format }: Props) {
    const [selected, setSelected] = useState<number | null>(null);

    const heights = buckets.map((bucket) => series.reduce((sum, { value }) => sum + value(bucket), 0));
    const peak = Math.max(...heights);
    const spansDays = Date.parse(buckets.at(-1)!.starts_at!) - Date.parse(buckets[0].starts_at!) > 86_400_000 / 2;
    const label = (bucket: Bucket) => (spansDays ? dayTime : shortTime)(bucket.starts_at!);
    const shown = selected === null ? null : buckets[selected];

    return (
        <figure>
            <div className="mb-2 flex min-h-7 flex-wrap items-center justify-between gap-x-5 text-base">
                <span className="text-cream/80">{shown ? label(shown) : `Peak ${format(peak)}`}</span>
                <span className="flex flex-wrap gap-x-5">
                    {(series.length > 1 || shown) &&
                        series.map((item) => (
                            <span key={item.label} className="flex items-center gap-2">
                                <span aria-hidden="true" className={`size-3 rounded-sm ${item.colour}`} />
                                {item.label}
                                {shown && <strong className="font-mono">{format(item.value(shown))}</strong>}
                            </span>
                        ))}
                </span>
            </div>
            <div
                aria-hidden="true"
                className="flex h-36 items-stretch border-b border-cream/30"
                onPointerLeave={() => setSelected(null)}
            >
                {buckets.map((bucket, index) => (
                    <div
                        key={bucket.starts_at}
                        className={`flex min-w-0 grow basis-0 flex-col-reverse gap-px px-px ${selected === index ? 'bg-cream/15' : ''}`}
                        onPointerEnter={() => setSelected(index)}
                    >
                        {series.map((item) => {
                            const value = item.value(bucket);

                            return value > 0 ? (
                                <div
                                    key={item.label}
                                    className={`min-h-0.5 shrink-0 last:rounded-t-sm ${item.colour}`}
                                    style={{ height: `calc(${(value / peak) * 100}% - 1px)` }}
                                />
                            ) : null;
                        })}
                    </div>
                ))}
            </div>
            <div aria-hidden="true" className="mt-1 flex justify-between font-mono text-base text-cream/80">
                <span>{label(buckets[0])}</span>
                <span>now</span>
            </div>
            <details className="mt-2 text-base">
                <summary className="cursor-pointer text-cream/80 hover:text-cream">Show as a table</summary>
                <table className="mt-2 w-full text-left font-mono">
                    <caption className="sr-only">{caption}</caption>
                    <thead>
                        <tr>
                            <th scope="col">From</th>
                            {series.map((item) => (
                                <th key={item.label} scope="col">
                                    {item.label}
                                </th>
                            ))}
                        </tr>
                    </thead>
                    <tbody>
                        {buckets
                            .filter((_, index) => heights[index] > 0)
                            .map((bucket) => (
                                <tr key={bucket.starts_at}>
                                    <td>{label(bucket)}</td>
                                    {series.map((item) => (
                                        <td key={item.label}>{format(item.value(bucket))}</td>
                                    ))}
                                </tr>
                            ))}
                    </tbody>
                </table>
            </details>
        </figure>
    );
}
