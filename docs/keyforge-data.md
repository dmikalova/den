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
| `/run/den-env/keyforge-data.env` | `KFDATA_GCP_CREDENTIALS`, the bucket key |

The raw store is the source of truth, so it is on `/srv/appdata`, which is
backed up. The crawl also copies it to `gs://mklv-keyforge-cards/raw/mv`
every hour, and when it stops. The key is for the `keyforge-data-den`
service account. It can write objects in the `mklv-keyforge-cards` bucket
and nothing else. The infrastructure repository makes it in `den/secrets`.

## Rules

- Run one Master Vault client. Do not run a crawl on another host while this
  one runs. Master Vault blocks a client for hours after about 2,000 pages,
  and a second client gets blocked too.
- The crawl saves its state after each page. A stop or a restart continues
  it.

## Update the image

Renovate bumps the `Image=` tag after a keyforge-data release. To change it
by hand, edit the tag in
`mgmt/user/files/containers/systemd/keyforge-data.container` and bump the
quadlets sentinel. den-reconcile applies a push to main.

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
