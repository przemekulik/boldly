# Set up your machine

For developers and presenters: what your computer needs before the [quick start](../../README.md#quick-start) works.
Back to [all pages](../README.md).

Boldly is developed and tested on **macOS (Apple silicon) with zsh**. Linux should work as is; on Windows, use WSL2.
Commands below are for zsh; for other systems and shells, the linked tool pages cover the differences.

## 1. Docker
Install a Docker-compatible app: Docker Desktop, Rancher Desktop, OrbStack, … It must be running whenever you use
`task up` or `task test`.

## 2. mise
[mise](https://mise.jdx.dev/getting-started.html) installs every other tool (Go, Task, Buf, …) at the version written
in [mise.toml](../../mise.toml) (Go's own version is in `go.mod`), so every machine uses the same versions. mise
itself must be at least the `min_version` in that file; `mise self-update` gets the newest.

After installing it, turn it on in your shell:
- **Terminal:** add `eval "$(mise activate zsh)"` to `~/.zshrc`, then open a new terminal.
- **Editor** (e.g. VS Code): editors need mise's "shims" (small stand-ins for each tool) on `PATH`. Add
  `eval "$(mise activate zsh --shims)"` to `~/.zprofile` and restart the editor. Other setups:
  [mise IDE integration](https://mise.jdx.dev/ide-integration.html).

## 3. The secret check before each commit
Only if you will commit to Boldly. In your clone, run once:
```sh
task setup:hooks
```
From then on, git refuses a commit that contains a secret (a key, token or password), before it can enter the
history: in a public repository, a secret that was ever pushed counts as leaked, even if it is deleted later.

## 4. Your own settings (optional)
Everything works with the defaults. To change one on your machine only, see
[Configuration](../reference/configuration.md).
