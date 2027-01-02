# keyforge-data

The `keyforge-data` quadlet runs the Master Vault backfills of
[keyforge-data](https://github.com/dmikalova/keyforge-data): the cover decks in
the other languages, then every deck of the Master Vault feed, into the raw
store. The design is ADR 0003 in that repository.

Since 2026-12-02, data.keyforge.cards on Cloud Run runs the same image
(`kfdata serve`). It serves the refresh queue and reads the new decks every 10
minutes, so den runs `crawl-decks -tail 0 -queue=false -locales=`. The image is
`ghcr.io/dmikalova/keyforge-data`. The index build pulls the records of the
service from `gs://mklv-keyforge-cards/raw/mv-live` into
`/srv/cache/keyforge-data/live` before each build (ADR 0009).

| Path                             | Holds                                        |
| -------------------------------- | -------------------------------------------- |
| `/srv/appdata/keyforge-data/raw` | the raw store: deck shards and manifests     |
| `/srv/cache/keyforge-data/live`  | a copy of the records of data.keyforge.cards |
| `/run/den-env/keyforge-data.env` | the bucket key and the database URL          |

Since 1.139.0 the crawler runs the prophecy backfill before the other
backfills. It fetches each Prophetic Visions deck alone, so the record keeps
the Master Vault order of its prophecies (amendment of 2026-12-10 in ADR 0009
of keyforge-data). The plan reads the raw store and the copy of the records
of data.keyforge.cards, which the crawler mounts read-only at `/data/live`.
The crawler logs each deck as `msg="prophecy deck"` with the decks left and
the ETA.

The raw store is the source of truth, so it is on `/srv/appdata`, which is
backed up. The crawl also copies it to `gs://mklv-keyforge-cards/raw/mv`
every hour, and when it stops. The key is for the `keyforge-data-den`
service account. It can write objects in the `mklv-keyforge-cards` bucket
and nothing else. The infrastructure repository makes it in `den/secrets`.

## The deck index

The `keyforge-data-index` quadlet runs `kfdata build-index -every 24h` on the
same image (ADR 0009 in keyforge-data). Each day it builds the deck catalog
from every crawl in the raw store, which it mounts read-only, and publishes
it to `gs://mklv-keyforge-data/decks/index`. decks.keyforge.cards loads that
snapshot at boot.

The crawler also writes each new deck to the `deck_delta` table, so the site
shows it before the next snapshot. An instance applies about one day of rows
at boot. A failed build waits for the next run, so the rows of two days wait
for the prune and the next boot. The same holds for a failed language publish.
The crawler writes about 21,000 rows each day (sequence 452,548 to 474,820
between 2026-12-31 22:37Z and 2027-01-02 00:01Z). The boot of revision
`keyforge-decks-00378` on 2027-01-01 applied 15,218 rows in 22 seconds (10.5
seconds to read, 11.9 to apply), so one day takes about 30 seconds and two
days about a minute. The limit is the 2 minutes of `applyTimeout`.

A row has only a sequence number. The
decks of one write are one segment object in
`gs://mklv-keyforge-data/decks/delta` (`KFDATA_DELTA_URL`), so the site takes
the decks from the bucket and not from the database. The index build deletes
a segment with its last row. It reads the `deck_refresh` queue between
the feed pages: the decks that people ask for on the site go first. Both use
`KFDATA_DATABASE_URL`, the `keyforge_data` role in Supabase. Without the
database the crawl goes on, and only the daily snapshot has the new decks.

The env file has two values:

- `KFDATA_GCP_CREDENTIALS`: the key of the `keyforge-data-den` service
  account. It can write objects in the `mklv-keyforge-cards` and
  `mklv-keyforge-data` buckets.
- `KFDATA_DATABASE_URL`: the session pooler URL of the `keyforge_data` role.

Logs: `journalctl --user -u keyforge-data-index`.

## The card languages

The crawl of the card languages is off (`-locales=`), because the translated
cards of a released set do not change. To run it after a new release, name
the languages in the `Exec=` line of `keyforge-data.container`, for example
`-locales=de,fr`. Then restart the crawler.

The `keyforge-data-locales` quadlet runs `kfdata publish-locales -every 24h`
on the same image. Each day it reads the card objects of each language in
the raw store, which it mounts read-only. It publishes the changed language
files, the missing card images of each language, and `data/locales.json` to
the public bucket `mklv-keyforge-cards-public`. The sites then show a new
language within a day of its crawl. The `keyforge-data-den` service
account can write only the `data/cards/`, `data/locales.json` and
`images/cards/` paths of that bucket.

The `keyforge-data-locales-v3` exec in `mgmt/user/main.mcl` starts the
quadlet without a quadlets sentinel bump, so the crawler does not restart.

Logs: `journalctl --user -u keyforge-data-locales`.

### The deck dump

On 2026-12-01 the raw store got the crawl `dump-20261118`: 3,623,466 decks
from a friend's crawler dump (keyforge-data ADR 0009). It was a one-off
import with the same image and user mapping as the crawler:

```sh
systemd-run --user --unit=kfdata-import-dump --collect podman run --rm \
  --userns keep-id:uid=65532,gid=65532 \
  -v /srv/appdata/keyforge-data/raw:/data/raw \
  -v /srv/appdata/keyforge-data/import:/import:ro \
  ghcr.io/dmikalova/keyforge-data:1.53.0 \
  import-dump -db /import/keyforge.db -crawl dump-20261118
```

The dump file is in `/srv/appdata/keyforge-data/import`, outside the raw
store, so the push does not copy it. The crawler does not read the dump
crawl. The index build reads it, and our own fetch of a deck replaces its
dump record. The build of 3.6M decks takes a few minutes, with a live heap
of about 7.3 GB, and the snapshot is about 560 MB.

## Planned changes

ADR 0017 of keyforge-data gives every deck a registration date. The user
decided these changes on 2026-12-31. The index build and the language publish
run each day now (T-110, amendment of 2026-12-31 in ADR 0009). The copy of
the raw store to the bucket stays hourly. The other changes are not built
yet. The work is in the tracker at
tasks.mklv.tech (the project `keyforge/data`).

- The crawler takes its next slice from a list that a daily dates job
  writes. The list replaces the house slices of the deck backfill. The goal
  is a feed place and a Master Vault record for every deck, which takes 6
  months or more.
- The fold of the records of data.keyforge.cards and the compaction run in
  the `keyforge-data-tidy` quadlet (see below). They are in a dry run until
  the user says to stop it (T-109).
- The dates job writes `progress.csv` to the private data bucket.
- den runs alone, with no relay in another region.

Check the crawl each month. The steps are in `docs/operations.md` of
keyforge-data.

## Rules

- Run one Master Vault client on den. Do not run a second crawl here while
  this one runs. Master Vault limits the request rate per client. A client
  that goes too fast can be blocked for hours, and a second client on the same
  IP shares the limit. data.keyforge.cards is a second client on another IP,
  with its own pacer state in the bucket. On 2026-11-30 the crawl read about 4,000 pages in 14 hours at one
  page each 12.5 seconds with one throttle.
- The crawl saves its state after each page. A stop or a restart continues
  it.
- The pace adapts. It starts at one request each 10 seconds. After 50
  requests without a throttle it gets faster by 250 ms or a 40th of the
  pace, whichever is more, down to the minimum pace (15 seconds on den). A
  throttle makes it 15% slower, and the pace that got the throttle stays a
  floor for 6 hours. Each strike (a throttle soon after the last one) adds
  6 hours to the hold (up to 7 days) and 250 ms to the margin (up to 4
  seconds). Since 1.200.1, the throttles of one block count one time: a
  throttle within 10 minutes of the last throttle waits, but does not
  change the pace. Before, the window started at the last counted
  throttle, and a 35-minute block on 2026-12-12 made 5 strikes.
- The crawler saves what the pacer learned in `raw/pacer.json` after each
  change of the pace. A restart continues at that pace, floor, and strikes.
  With no file, it starts at 10 seconds. Watch it with
  `journalctl --user -u keyforge-data | grep -E "msg=(pace|throttled)"`.

## Update the image

Renovate does not bump the `Image=` tag. After a keyforge-data release, edit
the tag in
`mgmt/user/files/containers/systemd/keyforge-data.container`,
`keyforge-data-index.container` and `keyforge-data-locales.container`.
Then bump the `keyforge-data-crawl` sentinel in `mgmt/user/main.mcl` for the
crawler and the index build, and the `keyforge-data-locales` sentinel for
the language publish. Each one restarts only its quadlets.
den-reconcile applies a push to main.

A change to the quadlet file alone, without a sentinel bump, takes effect
only at the next daemon reload. That restarts only the crawler:

```bash
ssh den "systemctl --user daemon-reload && systemctl --user restart keyforge-data"
```

A bump of the `quadlets` sentinel runs the quadlets script, which restarts every quadlet on
den, Paseo too.

## Watch the crawl

```bash
ssh den journalctl --user -u keyforge-data -f
```

## The registration dates

The `keyforge-data-dates` quadlet runs `kfdata deck-dates -daily` on the same
image (ADR 0017 in keyforge-data). Each day at 00:30 UTC, and at start if the
row of yesterday is missing, it reads the raw store (`/data/raw`, read-only),
the copy of the records of data.keyforge.cards (`/data/live`, read-only, filled
by the index build), the DoK file in `gs://mklv-keyforge-cards/raw/dok` and
the sheets in the image. It writes two objects in
`gs://mklv-keyforge-data/dates`: `deck-dates.tsv.zst` (the estimate, the
bound and the rule of every deck) and `progress.csv` (one row each day).
`kfdata status` prints the last rows of `progress.csv` and the estimate of the
end date. It also writes `slices.tsv.zst`, the scored list of feed slices that
the crawler reads (`-scored`), and runs at start when that object is missing.
The run takes about 2 minutes and holds about 3 GB.

The quadlet has its own sentinel, `keyforge-data-dates-v2`, so a change to it
does not restart the crawler. The requests and the throttles in `progress.csv`
come from `requests.json` in the raw store, which the crawler writes since
the image of its tag has the counter. The rows before that have 0.

Logs: `journalctl --user -u keyforge-data-dates`, or
`~/.cache/den-logs/keyforge-data-dates.log` in the Paseo container.

## The raw store cleanup

The `keyforge-data-tidy` quadlet runs `kfdata tidy -every 24h -at 04:00` on the same
image (the amendments of 2026-12-31 and 2027-01-01 in ADR 0002 of
keyforge-data). Each day it does two things:

1. **The fold.** It copies each crawl of
   `gs://mklv-keyforge-cards/raw/mv-live` that has had no change for 72 hours
   into the raw store, checks the size and the CRC32C of every file, and only
   then deletes the objects of the crawl from the bucket and the crawl from
   `/srv/cache/keyforge-data/live`. The service reads the crawls of the last day
   before its snapshot, so the 72 hours keep them.
2. **The compaction.** In each crawl that is done, or that has had no change
   for 72 hours, it removes a record with the same deck object as the
   record of the same deck before it, and a dump record of a deck that has a
   Master Vault record. The fetch time and the feed place of a removed record
   go to `places.jsonl` in the crawl, which also takes the rows of
   `feed-order.jsonl` and `order/`. The crawl that the crawler writes to is never
   rewritten.

The raw store is backed up, but the compaction is one-way: there is no undo
except the backup and the bucket copy (which the hourly push changes).
The quadlet starts with `-dry-run`: it logs the numbers and writes nothing. The
live run is `-delete -compact` in place of `-dry-run`. Switch after the local
proof of T-109 and the user's yes.

Logs: `journalctl --user -u keyforge-data-tidy`, or
`~/.cache/den-logs/keyforge-data-tidy.log` in the Paseo container. The
messages `fold live` and `compact` have the counts.
