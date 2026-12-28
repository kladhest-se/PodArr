# PodArr setup

Choose how to run PodArr.

- **Local** — From the repository, run `go run .` using the Go version in `go.mod`. On Apple silicon, you can also open `Start-PodArr.command`.
- **Docker** — Create writable `data` and `media` folders. Set `PODARR_PASSWORD`, `PODARR_UID`, and `PODARR_GID` in a private `.env` file, then run `docker compose up -d --build`.

For local and Docker installs, open [PodArr](http://127.0.0.1:8787). If prompted, sign in as `admin` with your configured password.

## Synology

- **Model** — DS3622xs+ (broadwellnk)
- **DSM** — 7.4.1+ (build 90080 or later)
- **Dependency** — Install SynoCommunity FFmpeg 8 first.
- **Installation** — Package Center → Manual Install → select the PodArr `.spk`.

Launch PodArr from DSM or open `https://<NAS-IP>:18474`. At startup, PodArr downloads missing yt-dlp and Deno tools from GitHub and verifies them. Installed tools are reused. Check **System → Updates** for their status.

## Add your first podcast

1. Open **Library**, select **Add podcast**.
2. Search by name or paste an RSS feed URL, then select **Add to library**.
3. Download an episode or enable monitoring for future releases.

## Storage and access

Local and Docker installs use `data/` for the database and `media/` for downloads by default. Back up both before upgrading. Keep PodArr on a trusted network and enable sign-in before sharing access.
