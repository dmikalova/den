# keyforge-data

The `keyforge-data` quadlet runs the Master Vault deck crawler of
[keyforge-data](https://github.com/dmikalova/keyforge-data). It reads every
deck of the Master Vault feed into the raw store, and then it reads the new
decks every 10 minutes. The design is ADR 0003 in that repository.

den runs the crawl because a Cloud Run instance that runs all the time costs
about $50 a month. The image is `ghcr.io/dmikalova/keyforge-data`. After the
full crawl, data.keyforge.cards on Cloud Run can run the same image and read
the new decks.

| Path                             | Holds                                    |
| -------------------------------- | ---------------------------------------- |
| `/srv/appdata/keyforge-data/raw` | the raw store: deck shards and manifests |
| `/run/den-env/keyforge-data.env` | the bucket key and the database URL      |

The raw store is the source of truth, so it is on `/srv/appdata`, which is
backed up. The crawl also copies it to `gs://mklv-keyforge-cards/raw/mv`
every hour, and when it stops. The key is for the `keyforge-data-den`
service account. It can write objects in the `mklv-keyforge-cards` bucket
and nothing else. The infrastructure repository makes it in `den/secrets`.

## The deck index

The `keyforge-data-index` quadlet runs `kfdata build-index -every 1h` on the
same image (ADR 0009 in keyforge-data). Each hour it builds the deck catalog
from every crawl in the raw store, which it mounts read-only, and publishes
it to `gs://mklv-keyforge-data/decks/index`. decks.keyforge.cards loads that
snapshot at boot.

The crawler also writes each new deck to the `deck_delta` table, so the site
shows it before the next snapshot. It reads the `deck_refresh` queue between
the feed pages: the decks that people ask for on the site go first. Both use
`KFDATA_DATABASE_URL`, the `keyforge_data` role in Supabase. Without the
database the crawl goes on, and only the hourly snapshot has the new decks.

The env file has two values:

- `KFDATA_GCP_CREDENTIALS`: the key of the `keyforge-data-den` service
  account. It can write objects in the `mklv-keyforge-cards` and
  `mklv-keyforge-data` buckets.
- `KFDATA_DATABASE_URL`: the session pooler URL of the `keyforge_data` role.

Logs: `journalctl --user -u keyforge-data-index`.

## Rules

- Run one Master Vault client. Do not run a crawl on another host while this
  one runs. Master Vault limits the request rate per client. A client that
  goes too fast can be blocked for hours, and a second client shares the
  limit. On 2026-11-30 the crawl read about 4,000 pages in 14 hours at one
  page each 12.5 seconds with one throttle.
- The crawl saves its state after each page. A stop or a restart continues
  it.
- The pace adapts. It starts at one request each 10 seconds. After 50
  requests without a throttle it gets 250 ms faster, down to 3 seconds. A
  throttle makes it a quarter slower, and the pace that got the throttle
  stays a floor for 6 hours. A throttle soon after the last one doubles
  the hold (up to 7 days) and the margin (up to 4 seconds), so a pace that
  keeps getting throttled gets harder to reach.
- The crawler saves what the pacer learned in `raw/pacer.json` after each
  change of the pace. A restart continues at that pace, floor, and strikes.
  With no file, it starts at 10 seconds. Watch it with
  `journalctl --user -u keyforge-data | grep -E "msg=(pace|throttled)"`.

## Update the image

Renovate bumps the `Image=` tag after a keyforge-data release. To change it
by hand, edit the tag in
`mgmt/user/files/containers/systemd/keyforge-data.container` and
`keyforge-data-index.container`, and bump the quadlets sentinel.
den-reconcile applies a push to main.

A change to the quadlet file alone, without a sentinel bump, takes effect
only at the next daemon reload. That restarts only the crawler:

```bash
ssh den "systemctl --user daemon-reload && systemctl --user restart keyforge-data"
```

A sentinel bump runs the quadlets script, which restarts every quadlet on
den, Paseo too.

## Watch the crawl

```bash
ssh den journalctl --user -u keyforge-data -f
```
