import type { ReactNode } from 'react'

// The words of ArtifactPage.tsx: an artifact's page, the bar above it, and
// its details: where its data comes from, and its versions.
export const artifactPage = {
  // The bar above the page.
  allArtifacts: 'All artifacts',
  /** The version shown, in the line under the title: "Ann · version 3 · …". */
  version: (n: number) => `version ${n}`,
  refreshTitle: 'Fetch its data again now',
  refreshing: 'Refreshing…',
  refresh: 'Refresh',
  detailsTitle: 'Where its data comes from, and its versions',
  details: 'Details',
  postTitle: 'The post it was published in',
  post: 'Post',
  deleteIt: 'Delete it',

  // A source whose data couldn't be fetched again.
  /** name is the source's name; error is what went wrong, as the server says it. */
  notFetched: (name: ReactNode, error: string) => (
    <>
      {name} couldn’t be fetched again: {error}
    </>
  ),
  /** when is how long ago it was fetched: "5 min ago". */
  showsFrom: (when: string) => `The page shows what it gave ${when}.`,
  hasNone: 'The page has none of its data.',

  // Deleting it.
  /** The artifact's title, as the question whether to delete it names it. */
  deleteName: (title: string) => `“${title}”`,
  deleteWhat: 'It goes for everyone, with every version and its data. The posts it was published in stay.',

  // How fresh the data shown is, in the line under the title.
  /** when is how long ago: "5 min ago". */
  published: (when: string) => `published ${when}`,
  fetching: 'fetching its data…',
  noData: 'no data yet',
  /** when is how long ago it was fetched; every is how often it is fetched again: "15 min". */
  dataFrom: (when: string, every: string) => `data from ${when}, fresh every ${every}`,

  // Details: where its data comes from, and its versions.
  itsData: 'Its data',
  noSources: 'None: the page shows what its files hold.',
  /** older is how old its data may be: "15 min". */
  fetchedWhen: (older: string) =>
    `Fetched again when the page is opened and its data is older than ${older}, by Swarble itself, without AI.`,
  versions: 'Versions',
  versionTitle: (n: number) => `Version ${n}`,
  shown: 'shown',
  itsPost: 'Its post',
  goingBack: 'Going back…',
  goBack: 'Go back to it',
  goBackAbout: 'Going back makes a new version of the one you pick, for everyone. The others stay.',

  // Where a source's data comes from, in a line.
  webSource: 'An address on the web',
  /** tool is the integration's tool, integration its name. */
  toolSource: (tool: string, integration: string) => `${tool} of the integration ${integration}`,
  fileSource: (path: string) => `The company’s file ${path}`,
}
