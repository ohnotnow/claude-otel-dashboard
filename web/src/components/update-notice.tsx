import { useEffect, useState } from 'react';

import { fetchJson } from '../lib/api';
import { fullDate } from '../lib/format';
import type { UpdateNotice as Notice } from '../types';

/** Says when there's a newer release. Nothing appears otherwise. */
export function UpdateNotice() {
    const [notice, setNotice] = useState<Notice | null>(null);

    useEffect(() => {
        const request = new AbortController();

        fetchJson<Notice | null>('/update', request.signal)
            .then(setNotice)
            // It isn't worth interrupting anyone over...
            .catch(() => {});

        return () => request.abort();
    }, []);

    if (!notice) return null;

    return (
        <details className="rounded-3xl bg-panel px-6 py-3 text-lg">
            <summary className="cursor-pointer font-semibold">
                {notice.version} is available, released on {fullDate(notice.released_at)}
            </summary>
            <div className="space-y-3 pt-3 pb-2">
                <p>
                    <a
                        href={notice.notes}
                        target="_blank"
                        rel="noreferrer"
                        className="text-cyan underline underline-offset-4"
                    >
                        See what&apos;s new
                    </a>
                    , then update with:
                </p>
                <pre className="overflow-x-auto rounded-lg bg-ink p-3 font-mono text-base">{notice.update}</pre>
                <p>Restart the dashboard to use it. If it&apos;s set up to run in the background:</p>
                <pre className="overflow-x-auto rounded-lg bg-ink p-3 font-mono text-base">{notice.restart}</pre>
            </div>
        </details>
    );
}
