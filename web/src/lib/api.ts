/** Fetches JSON from the dashboard. A failure's message is the HTTP status. */
export async function fetchJson<T>(path: string, signal: AbortSignal): Promise<T> {
    const response = await fetch(`/api${path}`, { signal });

    if (!response.ok) throw new Error(String(response.status));

    return response.json() as Promise<T>;
}
