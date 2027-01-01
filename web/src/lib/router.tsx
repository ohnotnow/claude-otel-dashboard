import { type ComponentProps, type MouseEvent, useSyncExternalStore } from 'react';

function subscribe(changed: () => void) {
    addEventListener('popstate', changed);

    return () => removeEventListener('popstate', changed);
}

/** The address of the page being shown, such as /projects/2?hours=24. */
export const usePath = () => useSyncExternalStore(subscribe, () => location.pathname + location.search);

/** A link that changes page without reloading. Opening it in a new tab still works. */
export function Link({ href, children, ...props }: ComponentProps<'a'> & { href: string }) {
    const follow = (event: MouseEvent) => {
        if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;

        event.preventDefault();
        history.pushState(null, '', href);
        // The browser only announces its own back and forward...
        dispatchEvent(new PopStateEvent('popstate'));
        scrollTo(0, 0);
    };

    return (
        <a href={href} onClick={follow} {...props}>
            {children}
        </a>
    );
}
