import './app.css';
import { createRoot } from 'react-dom/client';

import { StreamerProvider } from './components/streamer';
import { usePage } from './hooks/use-page';
import { Link } from './lib/router';
import Bridge from './pages/Bridge';
import Session from './pages/Session';

function App() {
    const { page, reload } = usePage();

    if (!page)
        return (
            <p role="status" className="p-6">
                Loading…
            </p>
        );

    if ('problem' in page) {
        return (
            <main className="space-y-6 p-6">
                <h1 className="font-display text-4xl font-extrabold text-alert uppercase">{page.problem}</h1>
                <Link
                    href="/"
                    className="inline-block rounded-full bg-amber px-5 py-2 font-display text-xl font-bold text-ink uppercase"
                >
                    Back to the bridge
                </Link>
            </main>
        );
    }

    return 'session' in page ? (
        <Session key={page.session.id} {...page} reload={reload} />
    ) : (
        // A fresh key per project, so one project's live feed never leaks into another's...
        <Bridge key={page.project?.id ?? 'all'} {...page} reload={reload} />
    );
}

createRoot(document.getElementById('app')!).render(
    <StreamerProvider>
        <App />
    </StreamerProvider>,
);
