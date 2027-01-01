import { createContext, type ReactNode, useContext, useState } from 'react';

import { redact } from '../lib/redact';

const StreamerContext = createContext({ streaming: false, toggle: () => {} });

export const useStreamer = () => useContext(StreamerContext);

export function StreamerProvider({ children }: { children: ReactNode }) {
    const [streaming, setStreaming] = useState(() => localStorage.getItem('streamer') === 'on');

    const toggle = () => {
        localStorage.setItem('streamer', streaming ? 'off' : 'on');
        setStreaming(!streaming);
    };

    return <StreamerContext value={{ streaming, toggle }}>{children}</StreamerContext>;
}

/** Text from a session. Streamer mode covers it, and masks known secrets even once revealed. */
export function Captured({ text, revealed = false }: { text: string; revealed?: boolean }) {
    const { streaming } = useStreamer();

    if (!streaming) return text;
    if (revealed) return redact(text);

    return (
        <>
            <span className="sr-only">Hidden by streamer mode</span>
            <span aria-hidden="true" className="tracking-tighter text-cream/30 select-none">
                {text.slice(0, 48).replaceAll(/\S/g, '█')}
            </span>
        </>
    );
}
