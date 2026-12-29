import type { ReactNode } from 'react'

// The words of Auth.tsx: setting up a new Swarble, signing in, and joining
// by an invite link.
export const auth = {
  steps: 'Steps',
  stepCompany: 'Company',
  stepAdmin: 'Admin',
  stepAI: 'AI',
  stepAgent: 'First agent',
  setupTitle: 'Set up Swarble',
  setupCode: 'Setup code',
  setupCodeHelp:
    'Swarble asks for it when it’s set up from another computer than its own. It wrote it in its log when it started, and in the file setup-code in its data folder: on a server, sudo cat /var/lib/swarble/setup-code; in Docker, docker compose logs swarble.',
  setupAbout: 'This server is new. Start with your company. Everything you enter stays on this server.',
  companyName: 'Company name',
  companyExample: 'e.g. Acme',
  companyHelp: 'On the office wall. Every agent is told who it works for.',
  language: 'Language',
  languageHelp: 'Swarble’s screens are in it, and agents write in it. You can change it later in Settings → Company.',
  yourName: 'Your name',
  email: 'Email',
  password: 'Password',
  passwordHelp: 'At least 8 characters.',
  next: 'Next',
  back: 'Back',
  adminTitle: 'Your admin account',
  /** company is the company's name, from the step before. */
  adminAbout: (company: string) => `You become the owner of ${company}: you invite your team, and run Swarble for them.`,
  createAdmin: 'Create the admin account',
  aiTitle: 'Choose what your agents think with',
  aiAbout: 'Pick the AI, then sign in with a plan of yours or add the company’s API key. You can add more later, in Settings → AI.',

  signIn: 'Sign in',
  signInTo: (company: string) => `Sign in to ${company}`,
  signInAbout: 'Your office of AI agents.',
  forgot: 'Forgot your password?',
  /** command is the command an admin types on the server. */
  forgotHelp: (command: ReactNode) => (
    <>
      Ask an admin for a new invite link: Swarble doesn’t send email. An admin who forgot theirs gets a new one on the server, in
      a terminal: {command}.
    </>
  ),

  linkBroken: 'This link doesn’t work',
  signInInstead: 'Sign in instead',
  openingInvite: 'Opening the invite…',
  join: (company: string) => `Join ${company}`,
  anAdmin: 'An admin',
  /** role is said as in a sentence: "an admin". */
  invitedYou: (by: string, role: string) => `${by} invited you as ${role}.`,
  choosePassword: 'Choose a password',
  createAccount: 'Create my account',
  haveAccount: 'I have an account: sign in',
}
