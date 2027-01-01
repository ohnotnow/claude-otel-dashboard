import { useCallback, useEffect, useState } from 'react';

import { fetchJson } from '../lib/api';
import { usePath } from '../lib/router';
import type { BridgePage, SessionPage } from '../types';

type Page = BridgePage | SessionPage | { problem: string };

/** The data for the current address. The last page stays up while the next one loads. */
export function usePage() {
    const path = usePath();
    const [shown, setShown] = useState<{ path: string; page: Page } | null>(null);
    const [version, setVersion] = useState(0);

    useEffect(() => {
        const request = new AbortController();

        fetchJson<Page>(path.replace(/^\/(?=\?|$)/, '/projects'), request.signal)
            .then((page) => setShown({ path, page }))
            .catch((error: Error) => {
                if (request.signal.aborted) return;

                const problem = error.message === '404' ? 'Not found' : "Couldn't load this page";

                // When a refresh fails, keep showing what we have...
                setShown((current) => (current?.path === path ? current : { path, page: { problem } }));
            });

        return () => request.abort();
    }, [path, version]);

    const reload = useCallback(() => setVersion((current) => current + 1), []);

    return { page: shown?.page, reload };
}
