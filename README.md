# Garage Console

Web and terminal interfaces for a [Garage](https://garagehq.deuxfleurs.fr/) (S3) cluster: buckets, files,
per-key permissions, quotas, static sites, CORS, expiry and cluster health. The interface is in Portuguese.

```
web (React, nginx) ─┐
                    ├─► api (Go) ─► Garage admin API (buckets, keys, cluster)
gcon (Go TUI)    ───┘            └► Garage S3 API   (objects, temporary links)
```

## Run locally

```bash
just local          # http://localhost:8088, login admin / admin, throwaway Garage
just build-cli      # ./bin/gcon — point it at http://localhost:8088
just down
```

## Terminal interface

`gcon` asks for the console address and your login the first time. `?` shows the keys of each screen.
`gcon --url <address>` (or `$GCON_URL`) points it elsewhere, `--config` (or `$GCON_CONFIG`) picks another session
file, `gcon logout` forgets the session and `gcon help` lists the commands.
Download a binary from the releases page, or `just install-cli`.

## API configuration

| Variable | Required | Meaning |
|---|---|---|
| `GC_ADMIN_URL`, `GC_ADMIN_TOKEN` | yes | Garage admin API (v2) |
| `GC_S3_URL` | yes | S3 endpoint the API uses |
| `GC_S3_PUBLIC_URL` | no | S3 endpoint the browser reaches; temporary links are signed for it |
| `GC_S3_REGION` | no (`garage`) | Region |
| `GC_USER`, `GC_PASSWORD` | yes | The single login |
| `GC_SESSION_SECRET` | yes | 32+ random characters that sign sessions |
| `GC_COOKIE_SECURE` | no (`true`) | `false` only for plain-HTTP development |
| `GC_SITES` | no | `bucket=https://site,…` — websites that have a public route |
| `GC_KEY_NAME` | no (`garage-console`) | Name of the console's own access key |

## Things to know

- The admin API cannot touch objects, so the console creates an access key named `garage-console` and grants
  it read/write on a bucket the first time you browse it. The interfaces hide that key.
- One user, no roles. Keep it on a private network: whoever logs in administers the whole cluster.
- Cluster layout changes stay in the `garage` CLI.

## Release

`just release X.Y.Z` tags `main`; the workflow publishes the images (`ghcr.io/frankjuniorr/garage-console-api`
and `-web`), attaches the `gcon` binaries and opens the version bump in the
[homelab](https://github.com/frankjuniorr/homelab) chart, where Argo CD deploys from. It needs the repository
secret `HOMELAB_DEPLOY_TOKEN` (fine-grained: contents and pull requests on `homelab`).

## License

MIT
