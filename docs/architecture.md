# How stratakeep works

## The way of a write

```
Write ──> queue ──> log ──> memory ──flush──> level 0 ──merge──> level 1 ... level 6
                 (sync)   (skip list)        (tables)
```

1. A batch gets into a queue. While one goroutine waits for the disk, others line up;
   the next one writes for all of them, with a single sync.
2. The batches get sequence numbers, one per operation, and are appended to the log.
3. They are put into a skip list in memory. Only then the sequence number that readers
   go by is raised, so a batch becomes visible as a whole.
4. When the list has `MemtableBytes`, its log is synced, and a new list with a new log
   takes over. The old one becomes a table of level 0 in the background, and its log
   is removed.
5. If the background falls behind, writers are slowed down first and stopped later.

An error of the disk stops all writes until the store is opened again, since nobody can
tell what the files look like. Reads go on.

## The way of a read

A read takes the current view, which is the list in memory, those that wait to be
flushed, and a version: the list of tables by level. A view is counted, and a table is
removed only after the last view that has it is gone.

The levels consist of runs. The tables of a run share no key, so at most one of them can
have a given key. A lookup goes from new to old and stops at the first entry it finds,
be it a value or a deletion:

- the memory;
- the runs of level 0, the newest first;
- the runs of every deeper level.

In a run the table is found by its first and last key, its filter is asked, then the
index tells the one block that is read. `Explain` does the same and writes it down.

An iterator merges all of them with a heap, and shows the newest version of a key that
is not above its sequence number. Snapshots are nothing but such a number, and a
transaction is a snapshot, a batch, and a check when it is written: if one of the keys
that it read has a newer version, it starts again.

## Merges

Both strategies work on the same levels of runs, so a store can go from one to the
other.

- **Leveled**: level 0 is merged when it has `Runs` runs, every other level when it is
  over its size. One table of the level, by turns, is merged with those below that it
  overlaps. If there are none it is only moved.
- **Tiered**: when a level has `Runs` runs, all of them become one run of the next.

A merge leaves out a version if a newer one hides it from every snapshot, and a deletion
if, besides, no table outside of the merge can have the key.

## Files

| File | |
|---|---|
| `CURRENT` | the name of the manifest that counts |
| `MANIFEST-000007` | records with edits in JSON: tables in, tables out, the oldest log that is needed |
| `000012.log` | records with batches |
| `000009.sst` | a table |
| `LOCK` | held while the store is open |

Numbers are little endian, and `varint` is that of `encoding/binary`. Checksums are
CRC-32C.

**Record**: checksum (4 bytes) of length and payload, length (4), payload. An empty one
is not allowed, so a stretch of zeros is never a record.

**Batch**: sequence number of the first operation (8), then for each the kind (1), the
key and, unless it is a deletion, the value, both with a varint length.

**Internal key**: the key of the user, then 8 bytes with the sequence number and the
kind. Keys are sorted upwards, versions of a key downwards.

**Table**: blocks, filter, index, properties, footer. Each part but the footer is
followed by its kind (plain or DEFLATE) and a checksum. The footer has the places of
filter, index and properties, a checksum and a magic number.

**Block**: for each entry how much of the key is shared with the one before, then the
rest of the key and the value. Every 16 entries a key is written in full, and the places
of those stand at the end, so that a search can jump.

**Filter**: a Bloom filter over the keys of the user, one per table. With 10 bits per key
about one question in a hundred gets through for nothing.

## Crashes

What has to be on the disk before something else:

| First | Then |
|---|---|
| the batch in the log | `Write` returns |
| the old log, all of it | anything in the next log |
| the new tables and their names | the edit in the manifest that names them |
| the edit | removing the old tables and logs |
| a new manifest | `CURRENT` that names it, by a rename |

On start the logs are read again. Only the last one may end in the middle of a record;
that is the write the crash cut off, and it is left out. Damage at any other place is an
error: leaving it out would lose something from the middle without a word.

`internal/vfs` has a file system in memory that keeps apart what was written and what
was synced, for content and for names. `internal/crash` calls it before every change to
get an image of the disk at that moment, either without all that was not synced or with
a part of it by chance. Every image is opened, and the content is compared with the
states after each batch. While it is opened the power may go out again. The same runs in
the tests, in the command `crash` and on the page Crash.

## Packages

| Package | |
|---|---|
| `stratakeep` | the library: writes, reads, background work |
| `internal/key`, `batch`, `record` | the forms of keys, batches and records |
| `internal/skip`, `block`, `bloom`, `table`, `cache` | the list in memory, tables and their parts |
| `internal/merge` | merging iterators, and what may be left out |
| `internal/levels`, `manifest` | versions, the choice of merges, the list of tables on the disk |
| `internal/vfs`, `crash` | file systems, and the crash test |
| `internal/check`, `salvage`, `inspect` | finding damage, saving what is left, looking into files |
| `internal/bench`, `measure` | loads, and measuring time |
| `internal/lines`, `report`, `demo`, `logging` | JSON lines, output, the example, logs |
| `internal/server` | the panel: JSON, a stream of events, and plain ES modules |
