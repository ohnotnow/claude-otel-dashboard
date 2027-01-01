import { isPath, shortenPaths } from '../lib/paths';
import { Captured, useStreamer } from './streamer';

/** One line on what an event or span was about. A path too long to fit keeps its filename. */
export function Summary({ text, project }: { text: string; project?: string }) {
    const { streaming } = useStreamer();
    const short = shortenPaths(text, project);
    const filename = short.lastIndexOf('/') + 1;

    if (streaming || !isPath(text)) {
        return (
            <span className="min-w-0 truncate">
                <Captured text={short} />
            </span>
        );
    }

    return (
        <span className="flex min-w-0">
            <span className="truncate">{short.slice(0, filename)}</span>
            <span className="max-w-full shrink-0 truncate">{short.slice(filename)}</span>
        </span>
    );
}
