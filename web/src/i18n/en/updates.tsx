import type { ReactNode } from 'react'

// The words of Updates.tsx: Settings → Updates, and the dialog that installs
// a new release. A version is as Swarble names it: "v0.2.0".
export const updates = {
  title: 'Updates',
  about: 'Which version of Swarble runs here, and whether a newer one is out.',
  thisSwarble: 'This Swarble',
  isOut: (version: string) => `${version} is out`,
  upToDate: 'Up to date',
  updateToButton: (version: string) => `Update to ${version}…`,
  command: 'The command',
  /** ago is when, as "3 min ago". */
  checked: (ago: string) => `Checked ${ago}`,
  notChecked: 'Not checked yet',
  checkNow: 'Check now',
  checkDaily: 'Check for new versions every day',
  checkDailyAbout:
    'When an admin opens Swarble, it asks GitHub which release is the latest, at most once a day. It sends nothing about this Swarble or the company. Turned off, it asks only when you press Check now.',

  // What the check found, in a sentence.
  noRelease: 'No release of Swarble is out yet: this is the newest there is.',
  /** error is why, as the server says it. */
  checkFailed: (error: string) => `Couldn’t check for a new version: ${error}`,
  notCheckedYet: 'Swarble hasn’t checked for a new version yet.',
  whatsNew: 'What’s new',
  /** version is the new release, in bold. */
  swarbleIsOut: (version: ReactNode) => <>Swarble {version} is out.</>,
  latestIs: (version: string) => `The latest release is ${version}.`,
  /** base is the release this Swarble is built after, ahead how many changes after. */
  builtAfter: (base: string, ahead: number) =>
    ahead === 1 ? `Built from Swarble’s code, 1 change after ${base}.` : `Built from Swarble’s code, ${ahead} changes after ${base}.`,
  isLatest: 'This is the latest release.',

  // The dialog that installs the latest release.
  install: {
    title: (version: string) => `Update to ${version}?`,
    backTitle: (version: string) => `Swarble ${version} is running`,
    inPlace: (version: string) => `Swarble ${version} is in place: restart Swarble where it runs to start it.`,
    notBack: 'Swarble hasn’t come back within two minutes. Its log says why: swarble logs.',
    load: 'Load the new version',
    downloading: 'Downloading…',
    restarting: 'Restarting…',
    button: (version: string) => `Update to ${version}`,
    back: 'Swarble updated and restarted. Load the page again for the new version’s screens.',
    /** latest is the release it installs, current the one that runs now. */
    about: (latest: string, current: string) =>
      `Swarble downloads ${latest} from GitHub, puts it in place of ${current}, and restarts with it. It takes a minute or less. Runs going now stop; queued ones start once it is back.`,
    keeps: 'Everything Swarble keeps stays as it is: people, agents, runs, memory and files.',
  },

  // Swarble for Mac, the app that runs Swarble on this Mac: its card, and
  // the dialog that puts a new one in its place.
  app: {
    title: 'Swarble for Mac',
    devBuild: 'Built in Xcode',
    /** latest is the app that goes with this Swarble, in bold. */
    isOut: (latest: ReactNode) => <>Swarble for Mac {latest} goes with this Swarble.</>,
    current: 'This is the app that goes with this Swarble.',
    dev: 'This app was built in Xcode, so it has no updates: build it again for a newer one.',
    updateButton: (version: string) => `Update the app to ${version}…`,
    download: (version: string) => `Download Swarble for Mac ${version}`,
    install: {
      title: (version: string) => `Update Swarble for Mac to ${version}?`,
      about: (latest: string, current: string) =>
        `Swarble downloads the app of ${latest} from GitHub, checks that Swarble signed it, and puts it in place of ${current}. If the app is open, it closes and opens again as the new one.`,
      keeps: 'If the app is open, Swarble restarts with it, as it does whenever the app opens: runs going now stop, and queued ones start once it is back.',
      button: (version: string) => `Update to ${version}`,
      downloading: 'Downloading…',
      reopens: (version: string) => `Swarble for Mac ${version} is in place. The app opens again with it in a few seconds, and restarts Swarble.`,
      inPlace: (version: string) => `Swarble for Mac ${version} is in place: it opens with it next time.`,
    },
  },
}
