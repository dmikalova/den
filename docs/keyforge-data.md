# keyforge-data

The `keyforge-data` quadlet runs the Master Vault deck crawler of
[keyforge-data](https://github.com/dmikalova/keyforge-data). It reads every
deck of the Master Vault feed into the raw store, and then it reads the new
decks every 10 minutes. The design is ADR 0003 in that repository.

den runs the crawl because a Cloud Run instance that runs all the time costs
about $50 a month. After the full crawl, data.keyforge.cards can read the new
decks.

| Path                                | Holds                                    |
| ----------------------------------- | ---------------------------------------- |
| `/srv/appdata/keyforge-data/raw`    | the raw store: deck shards and manifests |
| `/srv/cache/keyforge-data/bin`      | the `kfdata` binary                      |

The raw store is the source of truth, so it is on `/srv/appdata`, which is
backed up. It is also copied to `gs://mklv-keyforge-cards/raw/mv`.

## Rules

- Run one Master Vault client. Do not run a crawl on another host while this
  one runs. Master Vault blocks a client for hours after about 2,000 pages,
  and a second client gets blocked too.
- The crawl saves its state after each page. A stop or a restart continues
  it.

## Install or update the binary

den does not build the binary. Build it in the keyforge-data repository and
copy it to den:

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o tmp/kfdata-linux ./cmd/kfdata
rsync -a tmp/kfdata-linux den:/srv/cache/keyforge-data/bin/kfdata
ssh den systemctl --user restart keyforge-data.service
```

## Watch the crawl

```bash
ssh den journalctl --user -u keyforge-data -f
ssh den /srv/cache/keyforge-data/bin/kfdata -root /srv/appdata/keyforge-data/raw status -crawl decks
```
