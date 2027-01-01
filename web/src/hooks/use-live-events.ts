import { useEffect, useRef, useState } from 'react';

import type { TelemetryEvent } from '../types';

// Includes routine events, which the feed usually hides...
const FEED_LENGTH = 2000;

/** The page's events plus any that arrive while it's open, newest first. */
export function useLiveEvents(
    initial: TelemetryEvent[],
    belongs: (event: TelemetryEvent) => boolean,
    refresh: () => void,
) {
    const [events, setEvents] = useState(initial);
    const [connected, setConnected] = useState(false);
    const latest = useRef({ id: initial[0]?.id ?? 0, belongs, refresh });

    useEffect(() => {
        latest.current = { ...latest.current, belongs, refresh };
    });

    useEffect(() => {
        let source: EventSource | undefined;
        let retry: ReturnType<typeof setTimeout> | undefined;
        let soon: ReturnType<typeof setTimeout> | undefined;
        let later: ReturnType<typeof setTimeout> | undefined;

        const receive = (message: MessageEvent<string>) => {
            const event = JSON.parse(message.data) as TelemetryEvent;

            latest.current.id = Math.max(latest.current.id, event.id);

            if (!latest.current.belongs(event)) return;

            setEvents((current) =>
                current.some(({ id }) => id === event.id)
                    ? current
                    : [event, ...current].toSorted((a, b) => b.id - a.id).slice(0, FEED_LENGTH),
            );

            soon ??= setTimeout(() => {
                soon = undefined;
                latest.current.refresh();
            }, 1500);

            // Spans are exported separately, and a turn's last one follows its last event...
            clearTimeout(later);
            later = setTimeout(() => latest.current.refresh(), 8000);
        };

        const connect = () => {
            source = new EventSource(`/api/live?after=${latest.current.id}`);
            source.addEventListener('open', () => setConnected(true));
            source.addEventListener('message', receive);
            source.addEventListener('error', () => {
                disconnect();
                setConnected(false);
                retry = setTimeout(connect, 2000);
            });
        };

        const disconnect = () => {
            source?.close();
            clearTimeout(retry);
        };

        // Browsers allow about six connections to one address, and each open tab would hold one...
        const follow = () => {
            disconnect();
            if (!document.hidden) connect();
        };

        follow();
        document.addEventListener('visibilitychange', follow);

        return () => {
            document.removeEventListener('visibilitychange', follow);
            disconnect();
            [soon, later].forEach(clearTimeout);
        };
    }, []);

    return { events, connected };
}
