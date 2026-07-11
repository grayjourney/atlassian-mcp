# Changelog

All notable changes to the Atlassian MCP server are documented here. This
project adheres to [Semantic Versioning](https://semver.org/).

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
