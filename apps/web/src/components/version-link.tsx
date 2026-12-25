import { VERSION } from "../version";

// The running version, at the end of the sidebar's title line, leading to its release notes
export const VersionLink = () => (
  <a
    href={`https://github.com/0xfurai/peekaping/releases/tag/${VERSION}`}
    target="_blank"
    rel="noopener noreferrer"
    className="absolute top-1/2 right-2 -translate-y-1/2 text-xs text-muted-foreground tabular-nums select-none hover:text-foreground hover:underline"
  >
    v{VERSION}
  </a>
);
