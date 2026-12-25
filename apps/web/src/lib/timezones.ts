const fallbackTimezones = [
  "UTC",
  "Europe/London",
  "Europe/Paris",
  "America/New_York",
  "Asia/Tokyo",
  "Australia/Sydney",
];

function getSupportedTimezones(): string[] {
  if (
    typeof Intl !== "undefined" &&
    "supportedValuesOf" in Intl &&
    typeof (Intl as { supportedValuesOf?: unknown }).supportedValuesOf ===
      "function"
  ) {
    // @ts-expect-error: supportedValuesOf is not yet in TS types
    return Intl.supportedValuesOf("timeZone");
  }
  return fallbackTimezones;
}

function getTimezoneOffsetMinutes(timezone: string): number {
  try {
    const now = new Date();
    const tzDate = new Date(
      now.toLocaleString("en-US", { timeZone: timezone })
    );
    const utcDate = new Date(now.toLocaleString("en-US", { timeZone: "UTC" }));
    return (tzDate.getTime() - utcDate.getTime()) / 60000; // in minutes
  } catch {
    return 0;
  }
}

export function getTimezoneOffsetLabel(timezone: string): string {
  try {
    const now = new Date();
    const tzDate = new Date(now.toLocaleString('en-US', { timeZone: timezone }));
    const utcDate = new Date(now.toLocaleString('en-US', { timeZone: 'UTC' }));
    const diff = (tzDate.getTime() - utcDate.getTime()) / 60000; // in minutes
    const sign = diff >= 0 ? '+' : '-';
    const absDiff = Math.abs(diff);
    const hours = Math.floor(absDiff / 60);
    const minutes = absDiff % 60;
    if (diff === 0) return 'UTC±0';
    return `UTC${sign}${hours}${minutes ? ':' + String(minutes).padStart(2, '0') : ''}`;
  } catch {
    return 'UTC';
  }
}

let sortedTimezones: string[] | undefined;

// The time zones from the furthest behind UTC to the furthest ahead. Working out one offset is slow
// and there are over 400 zones, so the list is made when something first shows it, not while the app
// starts, and each zone's offset is worked out once.
export function getSortedTimezones(): string[] {
  sortedTimezones ??= getSupportedTimezones()
    .map((timezone) => ({ timezone, offset: getTimezoneOffsetMinutes(timezone) }))
    .sort((a, b) => a.offset - b.offset)
    .map(({ timezone }) => timezone);
  return sortedTimezones;
}
