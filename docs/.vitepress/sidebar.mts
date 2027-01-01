import type { Section } from './pages.mts'

export const sidebar: Section[] = [
  {
    text: 'Getting started',
    items: [
      { text: 'Install', link: '/start/install' },
      { text: 'Your first project', link: '/start/first-project' },
      { text: 'What was generated', link: '/start/tour' },
    ],
  },
  {
    text: 'Concepts',
    items: [
      { text: 'Project layout', link: '/concepts/layout' },
      { text: 'Dependencies', link: '/concepts/dependencies' },
      { text: 'Handlers and views', link: '/concepts/handlers' },
      { text: 'View formats', link: '/concepts/formats' },
      { text: 'Errors', link: '/concepts/errors' },
    ],
  },
  {
    text: 'Guides',
    items: [
      { text: 'Routes and access', link: '/guides/routes' },
      { text: 'Models and pages', link: '/guides/models' },
      { text: 'Queries', link: '/guides/queries' },
      { text: 'Migrations', link: '/guides/migrations' },
      { text: 'Emails', link: '/guides/emails' },
      { text: 'File storage', link: '/guides/storage' },
      { text: 'Sign-in', link: '/guides/sign-in' },
      { text: 'Passwords', link: '/guides/passwords' },
      { text: 'Sign-in for apps', link: '/guides/sign-in-apps' },
      { text: 'Sign-in with Clerk', link: '/guides/clerk' },
      { text: 'Switch sign-in providers', link: '/guides/switch-sign-in' },
      { text: 'Tests', link: '/guides/tests' },
      { text: 'Working with coding agents', link: '/guides/agents' },
    ],
  },
  {
    text: 'Reference',
    items: [
      { text: 'Commands', link: '/reference/commands' },
      { text: 'Field types', link: '/reference/fields' },
      { text: 'fibril.json', link: '/reference/config' },
      { text: 'Environment variables', link: '/reference/settings' },
      { text: 'fibrillint rules', link: '/reference/fibrillint' },
    ],
  },
  {
    text: 'Upgrading',
    items: [
      { text: 'Upgrade a project', link: '/upgrading/' },
      { text: 'v0.7.0', link: '/upgrading/v0.7.0' },
      { text: 'v0.6.0', link: '/upgrading/v0.6.0' },
      { text: 'v0.5.0', link: '/upgrading/v0.5.0' },
      { text: 'v0.4.0', link: '/upgrading/v0.4.0' },
      { text: 'v0.1.1', link: '/upgrading/v0.1.1' },
      { text: 'Not in v1', link: '/upgrading/not-in-v1' },
    ],
  },
]
