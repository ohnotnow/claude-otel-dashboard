import { useEffect, useRef, useState } from 'react';

import type { TelemetryEvent } from '../types';

const FEED_LENGTH = 300;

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
        let source: EventSource;
        let retry: ReturnType<typeof setTimeout>;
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
            source = new EventSource(`/events?after=${latest.current.id}`);
            source.addEventListener('open', () => setConnected(true));
            source.addEventListener('update', receive);
            source.addEventListener('error', () => {
                source.close();
                setConnected(false);
                retry = setTimeout(connect, 2000);
            });
        };

        connect();

        return () => {
            source.close();
            [retry, soon, later].forEach(clearTimeout);
        };
    }, []);

    return { events, connected };
}
