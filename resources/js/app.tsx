import '../css/app.css';
import { createInertiaApp, router } from '@inertiajs/react';

import { StreamerProvider } from './components/streamer';

void createInertiaApp({
    serverHead: true,
    withApp: (app) => <StreamerProvider>{app}</StreamerProvider>,
    progress: {
        color: '#F53003',
    },
});

if (import.meta.env.DEV && typeof document !== 'undefined') {
    document.addEventListener('laravel:restarted', (event) => {
        event.preventDefault();
        router.reload();
    });
}
