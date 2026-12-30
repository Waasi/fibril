# Publish the documentation from this repository

**Context**: the README grew to about 400 lines and is hard to navigate. From ERI-69.

**Options**

- Starlight, built on Astro.
- VitePress, built on Vue.
- Keep everything in the README.

**Choice**: VitePress, in `docs/`, published to GitHub Pages at https://gofibril.dev when `main` changes. VitePress is the only direct dependency, and it is only in `docs/package.json`.

**Why**: both generators have search, a sidebar, dark mode and edit links. The owner chose VitePress. With the docs in this repository, a change and its docs land together, and tests can compare them. `llms.txt` and `llms-full.txt` are written by our own script, because the plugin for them adds 83 packages and leaves out the home page.

Vite is pinned to 6.4.6 in `overrides`, although VitePress 1.6.4 asks for Vite 5, because `npm audit` reports a critical problem in the development server of Vite 5. Remove the override when a stable VitePress uses a fixed Vite.

**Revisit when**: VitePress 2 is stable, or the docs need more than one version at a time.

**Enforcement**

- `docs/.vitepress/pages.mts` stops the build if a page has no summary, isn't in the sidebar or has Go, templ or JSON that no test covers. `docs/.vitepress/output.mts` stops it if decisions are published.
- `docs/.vitepress/dependencies.test.mts` checks that VitePress is the only direct dependency and that the repository's root has no `package.json`.
- `verify/examples.sh` compares the examples with a generated project and runs them. The `TestDocs` tests compare the reference pages with the code.
