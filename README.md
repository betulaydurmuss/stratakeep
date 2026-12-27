<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wordmark-dark.svg">
    <img src="docs/assets/wordmark-light.svg" alt="stratakeep" width="430">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/betulaydurmuss/stratakeep/actions/workflows/ci.yml"><img src="https://github.com/betulaydurmuss/stratakeep/actions/workflows/ci.yml/badge.svg" alt="ci"></a>
  <a href="https://github.com/betulaydurmuss/stratakeep/actions/workflows/codeql.yml"><img src="https://github.com/betulaydurmuss/stratakeep/actions/workflows/codeql.yml/badge.svg" alt="codeql"></a>
  <img src="https://img.shields.io/badge/go-1.25-0f62a8" alt="Go 1.25">
  <img src="https://img.shields.io/badge/license-MIT-0f62a8" alt="MIT license">
</p>

stratakeep is a key-value store that lives inside a Go program: a log-structured
merge tree with a write-ahead log, filters, snapshots and transactions. It has no
dependencies.

It also shows what it does. You can drill for a key and see every layer that is
asked, watch tables sink from level to level, and let the power go out at every
single change to the disk to see what is left.

![The levels of a store as layers of earth, with a borehole that goes down to the table that has the key](docs/screenshots/section.png)

## Try it

```sh
go install github.com/betulaydurmuss/stratakeep/cmd/stratakeep@latest
stratakeep serve
```

or take a binary from the [releases](https://github.com/betulaydurmuss/stratakeep/releases).
The panel opens on <http://127.0.0.1:8778> with an example in memory. To look into a
store of your own:

```sh
stratakeep serve ./data          # changes nothing
stratakeep serve -write ./data   # may put, delete and merge
```

## In a program

```sh
go get github.com/betulaydurmuss/stratakeep
```

```go
db, err := stratakeep.Open("data", nil)
if err != nil {
	return err
}
defer db.Close()

var b stratakeep.Batch
b.Put([]byte("fruit/apple"), []byte("green"))
b.Put([]byte("fruit/pear"), []byte("yellow"))
if err := db.Write(&b); err != nil { // both or none, and on the disk
	return err
}

lower, upper := stratakeep.Prefix([]byte("fruit/"))
err = db.Scan(lower, upper, func(k, v []byte) error {
	fmt.Printf("%s is %s\n", k, v)
	return nil
})
```

| Call | What it does |
|---|---|
| `Get`, `Has`, `Put`, `Delete`, `Write` | one key, or a batch that happens as a whole |
| `Iter`, `Scan` | keys in order, forwards and backwards, from any key |
| `Snapshot` | reads the store as it was, whatever is written since |
| `Update` | a transaction: if a key that it read was changed meanwhile, it runs again |
| `Backup` | a copy in a new directory, while the store is in use |
| `Explain`, `Stats`, `Events` | where a key is looked for, what is in the levels, what was merged and why |
| `Flush`, `Compact`, `Sync` | do now what would happen later |

A `DB` may be used by many goroutines at once. Writers that come at the same time
share one sync of the disk.

## What a crash leaves

When `Write` returns, the batch is on the disk. After a crash the store has every
batch whose write returned, and none of them in parts. With `NoSync` writes do not
wait for the disk: the last ones can be lost when the machine stops, but never one
from the middle, and nothing when only the program stops.

That is tested and not only meant. `crash` writes to a store on a file system in
memory that knows what was synced, lets the power go out before every change, opens
what is left, lets it go out once more meanwhile, and compares the content with every
state there ever was:

```sh
stratakeep crash -writes 200
```

![A square for every crash, coloured by what was left](docs/screenshots/crash.png)

All files have checksums. Damage is reported and never read as data; `check` finds it,
and `repair` saves what can be read into a new store.

## Leveled or tiered

| | leveled (default) | tiered |
|---|---|---|
| Runs per level | one | up to `Runs` |
| A lookup asks | few tables | more, most of them only by their filter |
| Written again by merges | more often | less often |
| Room for old values | little | more |

`Strategy` can change from one `Open` to the next. The page Load puts the same load
on both, and `bench` measures a disk:

```sh
stratakeep bench -strategy tiered random read mixed
```

![The same writes on both strategies](docs/screenshots/load.png)

On a laptop with an SSD, with values of 100 bytes, 4 goroutines and `-no-sync`, it
does about 32,000 random writes, 100,000 reads and 300,000 lookups of missing keys per
second. When every write waits for the disk, one goroutine gets about 300 per second
and 64 of them about 9,000. Measure your own machine before you believe any of this.

## Commands

| Command | |
|---|---|
| `get`, `put`, `del`, `scan` | work with keys; `-hex` for keys that are no text |
| `load`, `dump` | lines of JSON in and out |
| `explain` | every place where a key is looked for |
| `stats`, `tables`, `inspect` | the levels, the tables, and one file from the inside |
| `check`, `repair` | find damage, save what is left |
| `compact`, `backup` | merge everything, copy the store |
| `bench`, `crash` | measure speed, test crashes |
| `serve` | the panel |

```
$ stratakeep explain ./data fruit/apple
```

prints one line for each place that was asked: the memory, then run by run, whether
the filter ended the question, and how many blocks were read. Reports come as a table,
`-format json` or `-format markdown`. A command exits with 1 if a key is not there or
something is damaged, and with 2 if it was called in a wrong way.

![What the store did on its own, and what that cost](docs/screenshots/work.png)

## Limits

- Only one process can have a store open, also for reading.
- Every table stays open, so a store takes a file descriptor for each 4 MiB
  (`TableBytes`) of data.
- Keys may have up to 64 KiB and values up to 256 MiB. Values are merged along with
  their keys; many large ones are better kept in files.
- Going backwards costs two searches per step.
- There is no way to delete a range at once, and no expiry.
- `repair` works from tables and logs. If the list of tables is lost too, keys that
  were deleted long ago can come back.
- Windows cannot sync a directory. There the store relies on NTFS to keep the order of
  its own changes.
- The formats may change before 1.0; `dump` and `load` carry the content over.

How it works inside is in [docs/architecture.md](docs/architecture.md).

## The container

```sh
STRATAKEEP_TOKEN=choose-one docker compose -f deploy/docker-compose.yml up --build
```

Then open <http://127.0.0.1:8778/?token=choose-one>.

## License

[MIT](LICENSE)
