# atlassian-mcp

<img width="960" height="540" alt="demo" src="https://github.com/user-attachments/assets/a6a31145-2772-4017-9dbf-2a99730fbce8" />



A small [MCP](https://modelcontextprotocol.io) server, written in Go, that gives
Claude Code (or any MCP client) tools to work with **Jira**, **Confluence**, and
**Bitbucket** (Cloud & Data Center). Inspired by the Python
[`mcp-atlassian`](https://github.com/sooperset/mcp-atlassian) project, scoped down
to a focused MVP.

Credentials are entered through a tiny **local setup dashboard** (à la Serena) —
no hand-editing of config files required.

## Tools

**Jira** — issues & fields:

| Tool | What it does |
| --- | --- |
| `jira_search` | search issues with JQL |
| `jira_get_issue` | rich issue details (status, dates, labels, components, story points, sprints, …) |
| `jira_create_issue` | create issues with due date, story points, assignee (by email), labels, components, fix versions, parent/epic, priority, and any custom field by name |
| `jira_update_issue` | update any of the above on an existing issue |
| `jira_transition_issue` | change status by name/id, optionally with a comment |
| `jira_delete_issue` | delete an issue (and optionally its subtasks) |
| `jira_get_changelog` | issue change history |
| `jira_list_fields` | discover field names/ids (system + custom) |
| `jira_get_field_options` | allowed values of a select/multi-select field |

**Jira** — comments, time, people:

| Tool | What it does |
| --- | --- |
| `jira_add_comment` / `jira_list_comments` / `jira_edit_comment` | add, read, and edit issue comments (Markdown) |
| `jira_add_worklog` / `jira_get_worklog` | log and read time spent (e.g. "2h 30m") |
| `jira_get_issue_dates` | all date fields (created, updated, due, resolved, custom dates) |
| `jira_list_watchers` / `jira_add_watcher` / `jira_remove_watcher` | manage watchers (by email/name/id) |
| `jira_get_user` | resolve users by email/name to an account id |

**Jira** — attachments:

| Tool | What it does |
| --- | --- |
| `jira_list_attachments` | list an issue's attachments (filename, size, type) |
| `jira_read_attachment` | read a text attachment's content inline (by id or filename) |
| `jira_download_attachment` | download any attachment to a local file, return its path |

**Jira** — agile (boards & sprints):

| Tool | What it does |
| --- | --- |
| `jira_list_boards` | list boards (Scrum/Kanban), optionally by project |
| `jira_get_board_issues` | issues on a board (optional JQL) |
| `jira_list_sprints` / `jira_get_active_sprint` | a Scrum board's sprints / its current sprint |
| `jira_get_sprint_issues` | issues in a sprint (optional JQL) |
| `jira_create_sprint` / `jira_update_sprint` | create a sprint; rename/start/close/reschedule |
| `jira_move_issues_to_sprint` | move issues into a sprint |

**Jira** — projects, versions, components, links:

| Tool | What it does |
| --- | --- |
| `jira_list_projects` | list/search projects |
| `jira_get_project_versions` / `jira_create_version` | list & create versions (releases / milestones) |
| `jira_get_project_components` | list a project's components |
| `jira_list_link_types` | available link types (Blocks, Relates, …) |
| `jira_create_issue_link` / `jira_remove_issue_link` | link / unlink two issues |
| `jira_link_to_epic` | put an issue under an epic (Epic Link or parent) |
| `jira_create_remote_link` | attach a web link to an issue |

**Jira** — reporting:

| Tool | What it does |
| --- | --- |
| `jira_board_report` | board summary: counts by status/assignee/type, done vs remaining, story points |
| `jira_sprint_report` | same, for a sprint |
| `jira_version_report` | same, for a version / milestone (by fix version) |

**Jira** — service management & development:

| Tool | What it does |
| --- | --- |
| `jira_list_service_desks` | list JSM service desks you can access |
| `jira_list_queues` / `jira_get_queue_issues` | a service desk's queues / a queue's issues |
| `jira_get_development_info` | an issue's branches, commits & pull requests (from connected Bitbucket/GitHub/GitLab) |

**Confluence:**

| Tool | What it does |
| --- | --- |
| `confluence_search` | search with CQL |
| `confluence_get_page` | page content |
| `confluence_create_page` | create pages |
| `confluence_update_page` | update pages |
| `confluence_add_comment` | add comments |

**Bitbucket** — pull requests, diffs, comments (Cloud & Data Center):

| Tool | What it does |
| --- | --- |
| `bitbucket_get_pull_request` | full PR details (title, description, state, reviewers, source/dest branches) |
| `bitbucket_list_pull_requests` | list/search PRs on a repo, optionally by state |
| `bitbucket_get_pr_diff` | unified diff of a PR |
| `bitbucket_list_pr_files` | files changed in a PR (added/modified/removed, line counts) |
| `bitbucket_list_pr_comments` | a PR's general + inline comments |
| `bitbucket_add_pr_comment` | add a general or inline (file/line) comment to a PR |
| `bitbucket_approve_pr` / `bitbucket_unapprove_pr` | approve / remove your approval from a PR |
| `bitbucket_decline_pr` | decline a PR (destructive) |
| `bitbucket_merge_pr` | merge a PR (destructive) |
| `bitbucket_create_pull_request` | open a new PR between branches |
| `bitbucket_list_branches` | list a repo's branches |
| `bitbucket_create_branch` | create a branch from a ref |
| `bitbucket_get_commit` | commit details (message, author, date, parents) |
| `bitbucket_get_file` | read a file's content at a ref |

Page/issue bodies accept **Markdown** on input (converted to Jira ADF / Confluence
storage XHTML) and are returned as plain text on read. Markdown support is
rich: headings, paragraphs, **bold**/*italic*/`code`/~~strike~~/links, bullet,
ordered and task lists (`- [ ]`/`- [x]`), tables, fenced code blocks,
blockquotes, and horizontal rules all render natively. Custom fields, story
points, due dates, and assignees can be set by **human name / email** — the
server resolves them to Jira's internal ids.

## Install

```bash
go install github.com/grayjourney/atlassian-mcp/cmd/atlassian-mcp@latest
```

This puts the `atlassian-mcp` binary on your `$GOPATH/bin` (make sure that's on
your `PATH`).

## Use as a Claude Code plugin

The `plugin/` directory is a ready-to-use Claude Code plugin. It registers the
MCP server and adds a `SessionStart` hook that opens the setup dashboard in your
browser the first time you start Claude Code without credentials configured.

1. Install the binary (above).
2. Add the plugin (point Claude Code at this repo's `plugin/` directory, or
   publish it to a plugin marketplace).
3. Start Claude Code. If you're not configured yet, your browser opens at
   `http://127.0.0.1:24285`.

## Setup dashboard

However you run the server, it hosts a loopback-only dashboard at
`http://127.0.0.1:24285` (override with `ATLASSIAN_MCP_DASHBOARD_PORT`).

1. Go to <https://id.atlassian.com/manage-profile/security/api-tokens> and create
   an API token. The same token works for both Jira and Confluence.
2. Open the dashboard and fill in your URL, email, and token for the service(s)
   you want. Confluence URL is usually your Jira URL + `/wiki`.
3. Save. The values are written to `~/.atlassian-mcp/config.json` (`0600`) and
   picked up immediately — no restart needed.

Using Bitbucket too? See [Bitbucket authentication](#bitbucket-authentication)
below for how to create and configure its credentials.

### Alternative: environment variables

If you'd rather not use the dashboard, set these in the MCP server's `env` block
(they override the config file):

```json
{
  "mcpServers": {
    "atlassian-mcp": {
      "command": "atlassian-mcp",
      "env": {
        "JIRA_URL": "https://your-company.atlassian.net",
        "JIRA_USERNAME": "your.email@company.com",
        "JIRA_API_TOKEN": "your_api_token",
        "CONFLUENCE_URL": "https://your-company.atlassian.net/wiki",
        "CONFLUENCE_USERNAME": "your.email@company.com",
        "CONFLUENCE_API_TOKEN": "your_api_token",
        "BITBUCKET_TYPE": "cloud",
        "BITBUCKET_URL": "https://bitbucket.org",
        "BITBUCKET_WORKSPACE": "your-workspace",
        "BITBUCKET_USERNAME": "your.email@company.com",
        "BITBUCKET_APP_PASSWORD": "your_app_password"
      }
    }
  }
}
```

### Bitbucket environment variables

Bitbucket has its own set of `BITBUCKET_*` variables, since it's a separate
product with its own auth model:

| Variable | Purpose |
| --- | --- |
| `BITBUCKET_TYPE` | `cloud` (bitbucket.org) or `datacenter` (self-hosted); selects the REST 2.0 vs. REST 1.0 provider |
| `BITBUCKET_URL` | base URL — `https://bitbucket.org` for Cloud, your server URL for Data Center |
| `BITBUCKET_WORKSPACE` | Cloud workspace slug (not used for Data Center, which addresses repos by project key) |
| `BITBUCKET_USERNAME` | username, paired with `BITBUCKET_APP_PASSWORD` for Basic auth |
| `BITBUCKET_APP_PASSWORD` | Cloud app password (or Data Center HTTP access password) for Basic auth |
| `BITBUCKET_TOKEN` | a personal/repository access token, used for Bearer auth |

Auth auto-resolves at startup: if `BITBUCKET_USERNAME` + `BITBUCKET_APP_PASSWORD`
are both set, the server uses Basic auth; otherwise, if `BITBUCKET_TOKEN` is set,
it uses Bearer auth.

## Bitbucket authentication

The server picks an auth mode automatically from whichever `BITBUCKET_*`
variables are set: **Basic** when both `BITBUCKET_USERNAME` and
`BITBUCKET_APP_PASSWORD` are present, otherwise **Bearer** when
`BITBUCKET_TOKEN` is present. `BITBUCKET_WORKSPACE` is the Cloud workspace
slug or the Data Center default project key. `BITBUCKET_TYPE` selects
`cloud` (default) or `datacenter`; `BITBUCKET_URL` is optional for Cloud
(defaults to `https://api.bitbucket.org/2.0`) and **required** for Data
Center (your server's base URL). This section walks through creating a
credential for each case.

### Bitbucket Cloud

Pick one of three credential types:

- **API token (recommended)** — create at
  <https://id.atlassian.com/manage-profile/security/api-tokens>, the same
  page used for Jira/Confluence. Bitbucket Cloud is deprecating app
  passwords in favor of API tokens; both are sent the same way, as HTTP
  Basic `email:secret`. Set:
  - `BITBUCKET_USERNAME` = your Atlassian account email
  - `BITBUCKET_APP_PASSWORD` = the API token
- **App password (legacy)** — create at Bitbucket → **Personal settings** →
  **App passwords**, with scopes: **Repositories** (Read; add Write if you
  want merge/decline/create-PR), **Pull requests** (Read + Write). Set:
  - `BITBUCKET_USERNAME` = your Bitbucket username
  - `BITBUCKET_APP_PASSWORD` = the app password
- **Access token (Bearer)** — a workspace, repository, or project **Access
  Token** from Bitbucket settings. Set:
  - `BITBUCKET_TOKEN` = the access token
  - leave `BITBUCKET_USERNAME` / `BITBUCKET_APP_PASSWORD` unset so Bearer
    is selected

Minimal Cloud env block (API token or app password — same shape either way):

```json
{
  "BITBUCKET_WORKSPACE": "your-workspace",
  "BITBUCKET_USERNAME": "your.email@company.com",
  "BITBUCKET_APP_PASSWORD": "your_api_token_or_app_password"
}
```

### Bitbucket Data Center / Server

Create an **HTTP access token** (Personal Access Token) at Bitbucket →
**Manage account** → **HTTP access tokens** (or a project/repo-scoped
token), granting PR read/write and repo read/write permissions as needed.
Set `BITBUCKET_TYPE=datacenter`, and:

```json
{
  "BITBUCKET_TYPE": "datacenter",
  "BITBUCKET_URL": "https://bitbucket.your-company.com",
  "BITBUCKET_WORKSPACE": "PROJECTKEY",
  "BITBUCKET_TOKEN": "your_http_access_token"
}
```

`BITBUCKET_URL` is the server's base URL only — no `/rest/...` suffix, the
provider appends the REST 1.0 path itself. Data Center also accepts Basic
auth if you'd rather not use a PAT: set `BITBUCKET_USERNAME` (your Bitbucket
username) + `BITBUCKET_APP_PASSWORD` (your HTTP access password) instead of
`BITBUCKET_TOKEN`.

### Scopes vs. tools

- Read-only tools (`bitbucket_get_pull_request`, `bitbucket_list_pull_requests`,
  `bitbucket_get_pr_diff`, `bitbucket_list_pr_files`, `bitbucket_list_pr_comments`,
  `bitbucket_list_branches`, `bitbucket_get_commit`, `bitbucket_get_file`) need
  repo + PR **read**.
- `bitbucket_add_pr_comment`, `bitbucket_approve_pr` / `bitbucket_unapprove_pr`,
  `bitbucket_create_pull_request`, `bitbucket_create_branch` need PR/repo
  **write**.
- `bitbucket_decline_pr` and `bitbucket_merge_pr` are destructive and need PR
  **write** on the target repo too.

### Verify it works

After setting the env vars, ask your agent something like *"get Bitbucket
pull request 1 in repo &lt;repo-slug&gt;"* — this exercises
`bitbucket_get_pull_request`. A `401` means the credential is wrong or
missing; a `403` means the credential is valid but lacks the required scope
(see the mapping above).

## Using with Claude Code

## 1. Install the binary

The MCP server is a single Go binary. Install it onto your `PATH`:

```bash
# From a published module:
go install github.com/grayjourney/atlassian-mcp/cmd/atlassian-mcp@latest

# …or from this local checkout:
cd /Users/tran.quang.huyf/Works/go/src/github/atlassian-mcp
go install ./cmd/atlassian-mcp
```

This drops `atlassian-mcp` in `$(go env GOPATH)/bin` (here:
`~/go/bin/atlassian-mcp`). Confirm it's reachable:

```bash
command -v atlassian-mcp   # -> ~/go/bin/atlassian-mcp
atlassian-mcp --version    # -> 0.4.0
```

If `command -v` finds nothing, add `~/go/bin` to your `PATH` in `~/.zshrc`.

## 2. Provide credentials

You need an Atlassian API token (the same token works for Jira and Confluence):
create one at <https://id.atlassian.com/manage-profile/security/api-tokens>.
Setting up Bitbucket instead (or as well)? Jump to
[Bitbucket authentication](#bitbucket-authentication).

There are three ways to feed credentials to the server — pick **one**.

### Option A — the setup dashboard (recommended, no file editing)

The server hosts a loopback-only web form. Start it once, fill in the form, save:

```bash
atlassian-mcp --dashboard-port 24285 &   # or just start Claude Code (see §3)
open http://127.0.0.1:24285
```

Fill in **Jira URL** (`https://your-company.atlassian.net`), **email**, and
**token**, then Save. It writes `~/.atlassian-mcp/config.json` at `0600` and is
picked up immediately — no restart. Confluence URL is usually your Jira URL +
`/wiki`; leave it blank if you only want Jira.

### Option B — the config file directly

Write `~/.atlassian-mcp/config.json` yourself (this is what the dashboard
produces). Keep it owner-only since it holds a token:

```bash
mkdir -p ~/.atlassian-mcp && chmod 700 ~/.atlassian-mcp
umask 077
cat > ~/.atlassian-mcp/config.json <<'JSON'
{
  "jira_url": "https://your-company.atlassian.net",
  "jira_username": "you@example.com",
  "jira_api_token": "YOUR_API_TOKEN",
  "confluence_url": "",
  "confluence_username": "",
  "confluence_api_token": ""
}
JSON
chmod 600 ~/.atlassian-mcp/config.json
atlassian-mcp --check-config   # -> "configured", exit 0
```

### Option C — environment variables in the MCP registration

If you'd rather not have a config file, put the credentials in the server's
`env` block (these override the config file). See §3.

## 3. Register the server with Claude Code

Three ways, in order of simplicity.

### 3a. `claude mcp add` (user scope — what's set up here)

Makes the tools available in **every** project on this machine:

```bash
claude mcp add --scope user atlassian-mcp atlassian-mcp
claude mcp list
# atlassian-mcp: atlassian-mcp  - ✓ Connected
```

This relies on the credentials from §2 (config file or dashboard). To inline the
credentials instead (Option C), pass them as env:

```bash
claude mcp add --scope user atlassian-mcp \
  --env JIRA_URL=https://your-company.atlassian.net \
  --env JIRA_USERNAME=you@example.com \
  --env JIRA_API_TOKEN=YOUR_API_TOKEN \
  -- atlassian-mcp
```

To remove it later: `claude mcp remove --scope user atlassian-mcp`.

### 3b. Project-scoped `.mcp.json`

To share the server with a single repo's collaborators, drop a `.mcp.json` at the
project root:

```json
{
  "mcpServers": {
    "atlassian-mcp": { "command": "atlassian-mcp", "args": [], "env": {} }
  }
}
```

Claude Code will ask you to approve the project MCP server the first time.

### 3c. As a Claude Code plugin (the `plugin/` directory)

The repo ships a ready-made plugin in `plugin/` that registers the server **and**
adds a `SessionStart` hook: the first time you start Claude Code without
credentials, it opens the dashboard in your browser automatically. Install it by
pointing Claude Code at a marketplace that serves this `plugin/` directory. The
plugin's `.mcp.json` calls `atlassian-mcp` from your `PATH`, so step 1 is still a
prerequisite.

> The user-scope registration (3a) and the plugin (3c) do the same job. Use one,
> not both, to avoid a duplicate server entry.

## 4. Using it from Claude Code

You don't call the tools by name — you ask Claude in plain language and it picks
the right tool. Restart Claude Code (or start a new session) after registering so
it discovers the tools. The five Jira tools and example prompts:

| You say | Tool used | What happens |
| --- | --- | --- |
| "Search Jira for open issues in KAN" | `jira_search` | runs JQL `project = KAN AND statusCategory != Done` |
| "Show me KAN-1" | `jira_get_issue` | returns summary, status, assignee, description |
| "Create a Task in KAN titled 'Fix login', describe it as …" | `jira_create_issue` | creates the issue, returns its key + URL |
| "Rename KAN-1 to … and add label backend" | `jira_update_issue` | patches summary + `labels` |
| "Move KAN-1 to In Progress with a comment" | `jira_transition_issue` | transitions by status name + adds comment |

Concrete things to try against your Kanban board (`KAN`):

- *"List the most recently created issues in project KAN."*
- *"Create a Task in KAN called 'Wire up auth' with a markdown description that
  has a bullet list of two steps."*
- *"What's the status and description of KAN-1?"*
- *"Move KAN-1 to Done and leave the comment 'verified via MCP'."*
- *"Add the label `mcp-test` to KAN-1 and change its title to 'Auth (done)'."*

Notes that match how the tools behave:

- **Descriptions/comments accept Markdown** on input (converted to Jira's ADF) and
  come back as plain text on read. Rich Markdown renders natively — inline
  bold/italic/code/strikethrough/links, tables, fenced code, blockquotes,
  ordered lists, task lists (`- [ ]`/`- [x]`), and horizontal rules. Note:
  underscores are left literal (only `*` is emphasis) so `snake_case` and
  `host.docker.internal` survive; nested lists render flat.
- **Transitions** are by status *name* (`In Progress`, `Done`) or numeric id. Ask
  for a status that doesn't exist and the tool replies with the valid options,
  e.g. `"To Do" (id 11), "In Progress" (id 21), "Done" (id 31)`.
- **Assignee** can be given by email, display name, or account id — the server
  resolves it via user search.
- **Search** defaults to 10 results (max 50) and returns a compact projection
  (key, summary, status, type, assignee, priority, updated).
- Write tools are flagged non-destructive; Claude Code may ask you to confirm
  before a create/update/transition depending on your permission settings.

## 5. Verify the connection

```bash
claude mcp list
# atlassian-mcp: atlassian-mcp  - ✓ Connected
```

## Layout

```
cmd/atlassian-mcp   entrypoint (stdio MCP + dashboard goroutine)
internal/config     config file + env-override loading
internal/atlassian  REST client (Jira v3, Confluence v1, Bitbucket Cloud v2 & Data Center v1)
internal/content    Markdown ↔ ADF / storage XHTML conversion
internal/tools      the MCP tools (42 Jira + 5 Confluence + 15 Bitbucket)
internal/dashboard  loopback setup UI
plugin/             Claude Code plugin (manifest, .mcp.json, SessionStart hook)
docs/               implementation plan
tickets-details/    ticket write-up
```

## Scope & future work

Jira & Confluence auth is **Atlassian Cloud + API-token (basic auth)** only. The
Jira tool surface spans issues/fields, comments/worklog/watchers, attachments,
agile (boards/sprints), projects/versions/components/links, reporting, and
service management + development info. Bitbucket supports **both Cloud and
Data Center**, with Basic (app password) or Bearer (access token) auth, and
covers PR read/review/create, branches, commits, and file content.

Still not implemented (PRs welcome):

- Jira/Confluence Server or Data Center, and Personal Access Tokens for Jira/Confluence
  (Bitbucket already supports Data Center + Bearer/PAT auth, as noted above)
- OAuth 2.0 (3LO) for any product
- `READ_ONLY_MODE` to block write tools
- **ProForma forms** — the Forms API lives on `api.atlassian.com` and requires
  OAuth/PAT bearer auth, so it can't work under the basic-auth model; it's gated
  behind the OAuth item above.
- Confluence Cloud v2 content API and the broader Confluence tool set
- Nested lists, images, and underscore-emphasis in the Markdown converter
- Field-map caching, and pagination for large reports/searches

## Development

```bash
go test ./...
go vet ./...
go build ./...
```
