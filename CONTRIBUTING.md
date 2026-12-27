# Contributing

Thank you for wanting to help.

- Keep to the standard library; stratakeep has no dependencies and should stay that
  way.
- Run `gofmt`, `make lint` and `make test` before sending a change. The tests run with
  the race detector, which takes a minute or two.
- All that touches files goes through `internal/vfs`, so that the crash test sees it.
  After a change to the order of writes and syncs run
  `go run ./cmd/stratakeep crash -writes 2000`, also with `-kind`, `-no-sync` and
  `-strategy tiered`.
- There are fuzz tests for what is read from files:
  `go test ./internal/record -fuzz=FuzzReader -fuzztime=1m`, and the same for `block`
  and `batch`.
- A change to a file format needs a new magic number or a way to read the old one.
- For a claim about speed show the output of `bench` before and after.
- Names and addresses in code, tests and documents are made up or come from the
  documentation ranges, such as example.com and 192.0.2.0/24.

Commits follow [Conventional Commits](https://www.conventionalcommits.org/).
