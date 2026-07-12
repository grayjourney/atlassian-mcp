# Changelog

All notable changes to the Atlassian MCP server are documented here. This
project adheres to [Semantic Versioning](https://semver.org/).

## [0.4.0]

### Added
- **Bitbucket integration.** 15 new tools spanning both Bitbucket Cloud (REST
  2.0) and Bitbucket Data Center (REST 1.0) behind a single provider
  abstraction:
  - **Read:** `bitbucket_get_pull_request`, `bitbucket_list_pull_requests`,
    `bitbucket_get_pr_diff`, `bitbucket_list_pr_files`,
    `bitbucket_list_pr_comments`, `bitbucket_list_branches`,
    `bitbucket_get_commit`, `bitbucket_get_file`
  - **Review:** `bitbucket_add_pr_comment` (general + inline),
    `bitbucket_approve_pr`, `bitbucket_unapprove_pr`, and the destructive
    `bitbucket_decline_pr` / `bitbucket_merge_pr`
  - **Create:** `bitbucket_create_pull_request`, `bitbucket_create_branch`
  - Auth via `BITBUCKET_TYPE` (`cloud`|`datacenter`), `BITBUCKET_URL`,
    `BITBUCKET_WORKSPACE`, `BITBUCKET_USERNAME`, `BITBUCKET_APP_PASSWORD`,
    `BITBUCKET_TOKEN`; resolves to Basic auth (username + app password) if set,
    else Bearer (token).

## [0.3.0]

### Added / Changed
- **Rich Markdown → Jira ADF & Confluence storage conversion.** Descriptions,
  comments and pages now render inline marks (**bold**, *italic*, `code`,
  ~~strikethrough~~, links), GFM tables, fenced code blocks, blockquotes,
  ordered lists, task lists (`- [ ]` / `- [x]`), and horizontal rules. Previously
  only headings and bullet lists rendered; everything else leaked as literal
  markup.
  - Underscores are intentionally left literal (only `*` drives emphasis) so
    `snake_case` and `host.docker.internal` survive; nested lists render flat.

### Fixed
- **`400 INVALID_INPUT` when posting bold-wrapped inline code.** ADF's `code`
  mark is mutually exclusive with `strong`/`em`/`strike`; markdown like
  `` **`Dockerfile`** `` produced an illegal combined mark that made Jira reject
  the entire document. The converter now emits `code` alone (a `link` may still
  accompany it).

See `tickets-details/adf-markdown-rendering/` for the full write-up.

## [0.2.1]

### Fixed
- **Smart links & mentions dropped from Jira rich text on read.** `ADFToText`
  now surfaces `inlineCard`/`blockCard` URLs, `mention` labels, and link-mark
  hrefs instead of silently dropping them. See
  `tickets-details/adf-smartlink-rendering/`.
