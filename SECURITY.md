# Security policy

## Reporting

Please report problems in private through
[GitHub security advisories](https://github.com/betulaydurmuss/stratakeep/security/advisories/new).
You will get an answer within a week. The newest release is supported.

## The store

- Files are not encrypted. Whoever can read the directory can read the content.
- Values that were deleted or replaced stay in the files until a merge leaves them
  out, and in snapshots and backups. `compact` leaves them out at once, but an SSD or
  the file system may still hold the old blocks.
- Checksums find damage by accident. They do not protect against somebody who changes
  the files on purpose.
- Files that make no sense lead to an error. If you can make one that leads to a panic
  or to unlimited memory, please report it.
- `check`, `inspect`, `get`, `scan`, `dump`, `stats` and `explain` change nothing.
  `backup` and `repair` write only to a new or empty directory.

## The panel

- It listens on 127.0.0.1:8778 by default. Any other address needs `-listen-any`
  and a token (`-token` or `STRATAKEEP_TOKEN`), which is compared in constant time.
- Without a token, requests are only answered under a loopback name, and requests
  from other sites are refused.
- It shows all keys and values. It changes a store in a directory only if it was
  started with `-write`; the example in memory can always be changed.
- Loads and crash tests use stores of their own in memory, are limited in size, and
  run one at a time.
- It is served with a strict Content Security Policy: no inline script, no inline
  style, no outside origin. Keys and values are only ever shown as text.
- It opens no connection of its own.
