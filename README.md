# Pachim CLI

Deploy projects from your terminal to sites on [Pachim](https://pachim.sh).

The CLI packages your local project, uploads it to Pachim, and monitors the deployment. It supports **multiple sites per project**, **automatic target selection by git branch**, and **git-merge uploads** (incremental deploys instead of full replacements).

## Installation

### Quick install (recommended)

**Linux / macOS**

```bash
curl -fsSL https://mirrors.pachim.app/cli/install.sh | sh
```

**Windows (PowerShell)**

```powershell
irm https://mirrors.pachim.app/cli/install.ps1 | iex
```

Install scripts try **mirrors.pachim.app** first, then fall back to **GitHub** if the mirror is unavailable.

**Windows (MSI)** — download `pachim_windows_amd64.msi` from [GitHub Releases](https://github.com/pachimsh/pachim-cli/releases). Installs to `C:\Program Files\Pachim` and adds it to `PATH`.

### Package managers

| Platform | Command                                                                                      |
| -------- | -------------------------------------------------------------------------------------------- |
| Homebrew | `brew install pachimsh/homebrew-tap/pachim`                                                  |
| Scoop    | `scoop bucket add pachimsh https://github.com/pachimsh/scoop-bucket && scoop install pachim` |
| WinGet   | `winget install Pachim.PachimCLI`                                                            |

### Build from source

```bash
git clone https://github.com/pachimsh/pachim-cli.git
cd pachim-cli
go build -o pachim .
```

---

### Signing in

`pachim login` opens your browser; approve the confirmation code shown in the terminal. No password is typed in the CLI.

- Headless / SSH: `pachim login --no-browser` prints the link instead.
- CI and servers: create a workspace API key in the panel, then `pachim login --token <key>` or set `PACHIM_TOKEN` (nothing is written to disk). The key needs `sites:read` and `deployments:write`.

## Quick start

```bash
# 1. Authenticate
pachim login

# 2. Link this project to your Pachim site(s)
pachim init

# 3. Sync branch mappings (first time, or after upgrading CLI)
pachim link sync

# 4. Deploy
pachim push
```

---

## Typical workflow

### Single site

```bash
pachim init          # pick your site
pachim link sync     # set deploy_branch (or pull from Pachim)
pachim push          # package, upload, watch deployment
```

### Staging + production (one repo, multiple branches)

Map each git branch to a site in `.pachim.json`. After that, **`pachim push` picks the target from your current branch** — no need to re-run `init` or switch configs manually.

```bash
git checkout develop
pachim push          # → staging (e.g. dapi.example.com)

git checkout main
pachim push          # → production (e.g. api.example.com)
```

Preview before deploying:

```bash
pachim status
# or
pachim push --dry-run
```

---

## Commands

### Authentication & accounts

| Command           | Description                                     |
| ----------------- | ----------------------------------------------- |
| `pachim login`    | Sign in via your browser (token stored in `~/.pachim/profiles/`) |
| `pachim logout`   | Remove stored credentials                       |
| `pachim whoami`   | Show the logged-in user and active workspace      |
| `pachim profiles` | List saved profiles                               |

### Workspaces

Team accounts scope sites and servers by **workspace**. The CLI sends `X-Workspace-Id` on every authenticated request so `pachim sites`, `init`, and `push` see the same resources as the dashboard.

| Command                    | Description                                              |
| -------------------------- | -------------------------------------------------------- |
| `pachim workspace list`    | List workspaces you can access                           |
| `pachim workspace use <id\|slug>` | Pin the active workspace for this profile         |
| `pachim workspace use personal`   | Reset to your personal workspace (default)        |
| `pachim workspace current` | Show selected and API-resolved workspace context         |

```bash
pachim workspace list
pachim workspace use my-team-slug
pachim sites          # sites from that workspace
pachim init           # link sites from that workspace
```

Priority for workspace selection:

1. `--workspace <id|slug>` global flag
2. `PACHIM_WORKSPACE_ID` or `PACHIM_WORKSPACE` environment variable
3. `workspace_id` in `.pachim.json` (saved by `pachim init`; accepts id or slug)
4. Profile preference from `pachim workspace use`
5. Personal workspace (API default when nothing is set)

Use multiple accounts with `--profile` or `PACHIM_PROFILE`:

```bash
pachim --profile work login
pachim --profile work push
```

### Project setup

| Command              | Description                                                                                                             |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| `pachim init`        | Link the current directory to one or more Pachim sites; creates `.pachim.json`                                          |
| `pachim link sync`   | Sync sites with Pachim (remove deleted sites, pull `deploy_branch` from server, interactive setup for missing mappings) |
| `pachim link show`   | Show configured sites, branch mappings, and which site matches the current git branch                                   |
| `pachim use [alias]` | Set the default site alias in `.pachim.json`                                                                            |

### Deploy

| Command              | Description                                      |
| -------------------- | ------------------------------------------------ |
| `pachim push`        | Package, upload, and deploy to the resolved site |
| `pachim status`      | Show the deploy plan without uploading           |
| `pachim deployments` | List recent deployments for a site               |
| `pachim rollback`    | Go back to an earlier deployment                 |

### Site management

| Command            | Description                                        |
| ------------------ | -------------------------------------------------- |
| `pachim sites`     | List all sites on your Pachim account              |
| `pachim git-merge` | View or toggle git-merge mode for the default site |

### Day-to-day operations

| Command                      | Description                                                         |
| ---------------------------- | ------------------------------------------------------------------- |
| `pachim logs`                | Tail the site's application log (`--type`, `-n`)                    |
| `pachim rollback [id]`       | Re-deploy an earlier deployment (default: the one before the latest) |
| `pachim down` / `pachim up`  | Show / hide the maintenance page                                    |
| `pachim run <command>`       | Run one command in the site directory (needs approval, see below)  |
| `pachim env pull`            | Download the server's `.env` to a private local file (needs approval) |
| `pachim approve`             | Approve sensitive actions for this login, once                      |
| `pachim sessions`            | List devices logged in with `pachim login`; `sessions revoke <id>`   |
| `pachim setup agent`         | Register the Pachim MCP server in an AI coding agent                |

Commands that change or execute something (`rollback`, `run`, `env pull`, `down`, `up`) never guess the
site: with several sites in `.pachim.json` you must pass `--site <alias>`.

`pachim run` runs in the site root (`--dir <sub>` for a sub-directory). The server only reports that a command *finished*, not its exit code, so `pachim run` exits 0 even when the command itself printed an error; check the output in scripts.

#### One-time approval for sensitive actions

`pachim run` and `pachim env pull` can read secrets or run code on a server, so a browser login must approve them
**once** in the Pachim panel (`pachim approve`, or automatically the first time you use them). The approval belongs to
that login: it stays while you use it (7 days without use, 30 days at most) and disappears when you run
`pachim sessions revoke`. Workspace API keys (CI) skip this; they use the permissions chosen when the key was created.

#### `pachim setup agent`

```bash
pachim setup agent --agent claude-code     # claude-code | cursor | codex | copilot | opencode | grok | pi | antigravity | devin | print
pachim setup agent --agent cursor --scope project
pachim setup agent --agent print           # just show the endpoint and a generic config
```

The MCP endpoint is `https://api.pachim.sh/mcp/pachim` and it authenticates with a **workspace API key**
(workspace settings > API keys). The key is never written to a config file: the agent reads it from the environment
variable `PACHIM_API_KEY` (`--env-var` to change). Existing config files are merged, never replaced, and an existing
entry is only overwritten with `--force`. Use `--dry-run` to see the change first. Antigravity cannot expand variables,
so its file gets a placeholder you replace by hand; Devin is only printed (its remote-server fields are not verified).

### Maintenance

| Command              | Description                          |
| -------------------- | ------------------------------------ |
| `pachim self-update` | Update the CLI to the latest release |

### Global flags

| Flag               | Description                                               |
| ------------------ | --------------------------------------------------------- |
| `--profile <name>` | Use a specific credentials profile                        |
| `--workspace <id\|slug>` | Override active workspace for this command                |
| `--verbose`        | Show sync details, branch matching, and extra deploy info |
| `--quiet`          | Minimal output (errors and final results only)            |
| `--json`           | Machine-readable JSON on stdout; all other output goes to stderr. Supported by `push`, `status`, `deployments`, `sites`, `whoami`, `workspace list/current`, `link show`, `git-merge` |

### Exit codes

| Code  | Meaning                                                                 |
| ----- | ----------------------------------------------------------------------- |
| `0`   | Success (for `push`: the deployment finished)                           |
| `1`   | Error, cancelled, or project not initialized                            |
| `2`   | Bad flags/arguments, or a confirmation is needed and there is no terminal (pass `--yes` / `--force`) |
| `3`   | Not logged in, token rejected, or no access (HTTP 401/403)              |
| `4`   | The deployment ran and **failed** on the server                         |
| `5`   | Timed out waiting (`--timeout`) or lost contact with Pachim             |
| `130` | Interrupted with Ctrl+C (the deployment keeps running on the server)    |

### Non-interactive mode

Without a terminal on stdin (CI, pipes), or when `CI` / `PACHIM_NON_INTERACTIVE` is set, or with `--json`, the CLI never prompts:

- anything that needs a confirmation fails with exit code `2` and says which flag to pass;
- optional offers (enable git merge, `git push`, save branch mapping) are skipped;
- `.pachim.json` is never rewritten to remove sites;
- the automatic update check is skipped.

---

## `pachim push`

Packages the project, uploads a zip, and streams deployment logs until finished.

### What gets uploaded

- **Git projects:** what `git ls-files --cached --others --exclude-standard` lists, so `.gitignore` applies. The `.git` directory is included only when the site uses **git merge** (the server needs it to merge); full-replace uploads leave it out.
- **Other projects:** every file, filtered by any `.gitignore` files in the tree, plus `node_modules/`, `.DS_Store` and `Thumbs.db`.
- **Always excluded:** `.env` and `.env.*` (except `.env.example`). The server keeps its own `.env`; uploading yours would overwrite it on full-replace deploys. If a `.env` is tracked in git, push tells you it was skipped.
- **`.pachimignore`** (gitignore syntax, project root) is applied last. Add patterns to exclude more, or `!pattern` to re-include something the rules above dropped (for example `!.env` or `!.git/`).

Check before uploading:

```bash
pachim push --dry-run --list-files
```

### Target selection

Priority order:

1. `--site <alias>` — explicit override
2. **Git branch mapping** — if current branch matches exactly one site's `deploy_branch`
3. Single site in config — used automatically
4. Interactive site picker — when ambiguous

### Flags

| Flag              | Description                                                                          |
| ----------------- | ------------------------------------------------------------------------------------ |
| `--site <alias>`  | Deploy to a specific site                                                            |
| `--branch <name>` | Branch metadata sent to Pachim (defaults to mapped / current branch)                 |
| `--save-branch`   | Save the deploy branch as the site default on Pachim                                 |
| `-y`, `--yes`     | Skip deploy confirmation (for CI); still respects production safety unless `--force` |
| `--dry-run`       | Print the deploy plan and exit                                                       |
| `--list-files`    | With `--dry-run`: list every file that would be uploaded, and what was excluded      |
| `--include <path>`| Also upload a file or directory that `.gitignore` hides (repeatable), e.g. CI build output; `.env*` is still never uploaded |
| `--force`         | Allow deploy with production branch + uncommitted local changes                      |
| `--timeout <dur>` | How long to wait for the deployment (default `30m`); exit code `5` when exceeded      |
| `--no-wait`       | Start the deployment and exit without waiting                                        |

### Deploy plan

When confirmation is needed, the CLI shows a single **deploy plan** instead of multiple separate prompts:

- Target site and domain
- Branch and commit
- Git state (clean / uncommitted changes)
- Git-merge vs full-replace mode
- Active deployment on server (watch, queue, or cancel)

On a **happy path** (branch match, clean tree, git-merge on, no active deploy), push runs with one line:

```text
→ Deploying api.example.com (main @ a1b2c3d)...
```

### Production safety

Deploying a production branch (`main`, `master`, `production`, `prod`) with **uncommitted changes** triggers an extra confirmation. Use `--force` only when you intend to upload local changes to production.

### CI example

```yaml
# GitHub Actions
- name: Deploy
  env:
    PACHIM_TOKEN: ${{ secrets.PACHIM_TOKEN }}   # workspace API key: sites:read + deployments:write
  run: pachim push --site production --branch "$GITHUB_REF_NAME" --yes --timeout 20m
```

The job fails when the deployment fails (exit code `4`), the key is rejected (`3`), or it times out (`5`).
Ensure `.pachim.json` with branch mappings is available in the job (run `pachim link sync` once in a terminal and commit or provide the file).

**Key permissions:** `sites:read`, `deployments:read` and `deployments:write`. A missing one fails with exit code `3` and names the ability.

**Building in CI.** Only files git tracks (plus untracked, non-ignored ones) are uploaded, so output of `composer install` or `npm run build` is skipped when `.gitignore` lists it. Name it explicitly:

```yaml
- run: composer install --no-dev --optimize-autoloader && npm ci && npm run build
- name: Deploy
  env:
    PACHIM_TOKEN: ${{ secrets.PACHIM_TOKEN }}
  run: pachim push --site production --include vendor --include public/build --yes
```

A missing `--include` path fails the push (exit code `1`) instead of deploying without it. If the server builds your site itself, you do not need `--include`.

**Branch detection.** On a detached checkout the CLI reads the branch from `GITHUB_REF_NAME` (branch refs only), `CI_COMMIT_BRANCH`, `BITBUCKET_BRANCH` or `CIRCLE_BRANCH`. On tags and pull requests none is set: pass `--site <alias>` explicitly. With git merge enabled on the server, check out with full history (`fetch-depth: 0`).

---

## Git merge

When **git merge** is enabled on a site, uploads are merged with existing code on the server (similar to `git push`). When disabled, each upload **replaces** all code.

- During push, you can enable git merge from the deploy plan
- After the first successful deploy, the CLI may offer to enable it
- Manage manually: `pachim git-merge`, `pachim git-merge --enable`, `pachim git-merge --disable`

---

## Configuration

### Credentials

Stored at `~/.pachim/profiles/<name>.json` (mode `0600`). **Never commit this file.**

### Project config — `.pachim.json`

Created by `pachim init`. Automatically added to `.gitignore` when inside a git repo.

```json
{
  "workspace_id": "01abc...",
  "default": "production",
  "sites": {
    "staging": {
      "site_id": "01abc...",
      "domain": "dapi.example.com",
      "deploy_branch": "develop",
      "label": "Staging API"
    },
    "production": {
      "site_id": "01xyz...",
      "domain": "api.example.com",
      "deploy_branch": "main",
      "label": "Production API"
    }
  }
}
```

| Field           | Description                                                       |
| --------------- | ----------------------------------------------------------------- |
| `workspace_id`  | Optional workspace scope for this project (id or slug; set by `pachim init`) |
| `default`       | Fallback site alias (used when branch mapping does not match)     |
| `site_id`       | Pachim site ID                                                    |
| `domain`        | Site domain                                                       |
| `deploy_branch` | Git branch mapped to this site; drives automatic target selection |
| `label`         | Optional display name in CLI prompts                              |

### Keeping config in sync

On each `pachim push`:

- Sites deleted from Pachim are offered for **removal** from `.pachim.json` (in a terminal only). Sites in a workspace your token cannot see — for example when using a workspace API key — are never treated as deleted.
- Missing `deploy_branch` values are **pulled from Pachim** when available

If mappings are still incomplete:

```bash
pachim link sync
```

### Upgrading from an older CLI

If your `.pachim.json` has sites but no `deploy_branch`:

```bash
pachim link sync
```

The CLI pulls branches from Pachim first, then asks only for sites that still need a mapping.

---

## Environment variables

| Variable              | Description                                              |
| --------------------- | -------------------------------------------------------- |
| `PACHIM_PROFILE`      | Default profile name                                     |
| `PACHIM_WORKSPACE_ID` | Active workspace id or slug for CLI requests               |
| `PACHIM_WORKSPACE`    | Alias for workspace slug (used when `PACHIM_WORKSPACE_ID` is unset) |
| `PACHIM_API_URL`      | Override API base URL (default: `https://api.pachim.sh`) |
| `PACHIM_TOKEN`        | Workspace API key to use instead of a saved login (nothing written to disk) |
| `PACHIM_NON_INTERACTIVE` | Never prompt, even in a terminal (same as running in CI) |
| `PACHIM_SKIP_UPDATE`  | Set to `1` to disable the automatic update check          |

---

## Development

### Custom API URL

```bash
export PACHIM_API_URL=http://localhost:8000
pachim login

# or per command
pachim --api-url http://localhost:8000 login
```

### Build

```bash
go build -o pachim .

# cross-compile
GOOS=linux GOARCH=amd64 go build -o pachim-linux .
GOOS=darwin GOARCH=arm64 go build -o pachim-mac .
GOOS=windows GOARCH=amd64 go build -o pachim.exe .
```

### Release

Tags trigger GoReleaser via GitHub Actions:

```bash
git tag v0.4.0
git push origin v0.4.0
```

For mirror deployment to `mirrors.pachim.app`, see [docs/DEPLOY.md](docs/DEPLOY.md).

---

## License

See [LICENSE](LICENSE).
