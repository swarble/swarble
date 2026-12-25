// The words of Restart.tsx: restarting Swarble, once an admin confirms it,
// and waiting until it is back.
export const restart = {
  button: 'Restart Swarble',
  ask: 'Restart Swarble?',
  about:
    'It stops and starts again in a few seconds, reading its settings again. Runs going now stop; queued ones start once it is back.',
  restart: 'Restart',
  restarting: 'Restarting…',
  back: 'Swarble is back',
  backAbout: 'It restarted, and read its settings again.',
  /** log and dockerLog are the commands that show Swarble's log: by itself, and in Docker. */
  notBack: (log: string, dockerLog: string) => `Swarble hasn’t come back within a minute. Its log says why: ${log}, or ${dockerLog} in Docker.`,
}
