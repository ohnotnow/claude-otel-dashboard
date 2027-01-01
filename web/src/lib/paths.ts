const HOME = /(?<![\w.~-])\/(?:Users|home)\/[^/\s"']+/g;

/**
 * A summary with its home folders as ~. If all of it is a path, and it's inside the project, it
 * becomes relative to the project. Claude Code doesn't say which folder a session is in, so
 * this relies on the folder having the project's name.
 */
export function shortenPaths(text: string, project = ''): string {
    const short = text.replaceAll(HOME, '~');

    if (!project || !isPath(text)) return short;

    const folder = `/${project.toLowerCase()}/`;
    const start = short.toLowerCase().indexOf(folder);

    return start === -1 ? short : short.slice(start + folder.length);
}

export const isPath = (text: string) => /^\/\S*$/.test(text);
