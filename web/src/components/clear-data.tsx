import { useRef, useState } from 'react';

import type { Project } from '../types';

/** Deletes everything recorded for a project, or for all of them, after asking. */
export function ClearData({ project }: { project: Project | null }) {
    const dialog = useRef<HTMLDialogElement>(null);
    const [state, setState] = useState<'asking' | 'clearing' | 'failed'>('asking');

    const clear = async () => {
        setState('clearing');

        try {
            const response = await fetch(`/api/projects${project ? `/${project.id}` : ''}`, { method: 'DELETE' });
            if (!response.ok) throw new Error(String(response.status));

            // A full reload, as everything on the page has just gone...
            location.assign('/');
        } catch {
            setState('failed');
        }
    };

    return (
        <>
            <button
                type="button"
                onClick={() => {
                    setState('asking');
                    dialog.current?.showModal();
                }}
                className="cursor-pointer rounded-full bg-panel px-5 py-2 font-display text-xl font-bold text-alert uppercase hover:bg-edge"
            >
                {project ? 'Clear this project' : 'Clear all data'}
            </button>
            <dialog
                ref={dialog}
                aria-labelledby="clear-title"
                aria-describedby="clear-details"
                className="m-auto max-w-xl rounded-3xl bg-panel p-6 text-cream backdrop:bg-black/70"
            >
                <h2 id="clear-title" className="font-display text-3xl font-extrabold break-words text-alert uppercase">
                    {project ? `Clear ${project.name}?` : 'Clear every project?'}
                </h2>
                <p id="clear-details" className="mt-4 text-lg">
                    This deletes every session, prompt and cost recorded for {project ? 'this project' : 'all projects'}
                    , from the whole history and not only the period shown. It can&apos;t be undone. Any session still
                    running will carry on reporting.
                </p>
                {state === 'failed' && (
                    <p role="alert" className="mt-4 text-lg font-semibold text-alert">
                        That didn&apos;t work. The dashboard&apos;s own output should say why.
                    </p>
                )}
                <div className="mt-6 flex flex-wrap justify-end gap-3 font-display text-xl font-bold uppercase">
                    <button
                        type="button"
                        onClick={() => dialog.current?.close()}
                        className="cursor-pointer rounded-full bg-edge px-5 py-2 hover:bg-cream hover:text-ink"
                    >
                        Keep it
                    </button>
                    <button
                        type="button"
                        disabled={state === 'clearing'}
                        onClick={() => void clear()}
                        className="cursor-pointer rounded-full bg-alert px-5 py-2 text-ink disabled:opacity-60"
                    >
                        {state === 'clearing' ? 'Clearing…' : 'Clear it'}
                    </button>
                </div>
            </dialog>
        </>
    );
}
