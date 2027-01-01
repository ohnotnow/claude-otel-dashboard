import { type ReactNode, useEffect, useId, useRef } from 'react';

/** A panel that slides over the right of the page. Escape or a click outside closes it. */
export function Drawer({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
    const dialog = useRef<HTMLDialogElement>(null);
    const titleId = useId();

    useEffect(() => dialog.current?.showModal(), []);

    return (
        <dialog
            ref={dialog}
            onClose={onClose}
            onClick={(event) => event.target === dialog.current && dialog.current.close()}
            aria-labelledby={titleId}
            className="m-0 ml-auto h-full max-h-none w-full max-w-4xl bg-panel text-cream backdrop:bg-black/70"
        >
            <div className="min-h-full p-6">
                <div className="scanlines mb-6 flex items-center justify-between gap-4 rounded-3xl bg-amber px-6 py-3 text-ink">
                    <h2 id={titleId} className="font-display text-3xl font-extrabold uppercase">
                        {title}
                    </h2>
                    <button
                        type="button"
                        onClick={() => dialog.current?.close()}
                        className="cursor-pointer rounded-full bg-ink px-5 py-2 font-display text-xl font-bold text-cream uppercase"
                    >
                        Close
                    </button>
                </div>
                {children}
            </div>
        </dialog>
    );
}
