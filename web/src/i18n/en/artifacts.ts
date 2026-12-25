// The words of Artifacts.tsx: the Artifacts page, an artifact's card, and
// the chips of the artifacts a post published.
export const artifacts = {
  title: 'Artifacts',
  about:
    'Pages agents published for you to open again and again: reports, dashboards, a feed’s news. Each shows its data as it is when you open it: Swarble fetches it again by itself, without AI, once it is older than the page allows. Everyone signed in sees them.',
  empty:
    'No artifacts yet. Ask an agent for a report or a page to keep, like “Make a page of the news in our industry’s RSS feed”, and it publishes one here.',
  /** The version shown, on a card: "Ann · version 3 · 5 min ago". */
  version: (n: number) => `version ${n}`,

  // Where an artifact's data comes from, in a few words.
  noSources: 'A page as it is',
  /** n is its number of sources; every is how often their data is fetched again: "15 min". */
  sources: (n: number, every: string) => `${n === 1 ? '1 source' : `${n} sources`} · fresh every ${every}`,

  // A number of minutes as people read it: "15 min", "2 h", "2 h 30 min", "day", "3 days".
  minutes: (m: number) => `${m} min`,
  hours: (h: number) => `${h} h`,
  hoursMinutes: (h: number, m: number) => `${h} h ${m} min`,
  /** A number of days, as in "fresh every day", "fresh every 3 days". */
  days: (n: number) => (n === 1 ? 'day' : `${n} days`),

  // A chip of an artifact, in a post.
  /** title is the artifact's title. */
  open: (title: string) => `Open ${title}`,
  /** The latest version a post made: "v2". */
  versionShort: (n: number) => `v${n}`,
}
