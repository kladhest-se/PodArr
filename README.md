# PodArr

PodArr is a self-hosted library for audio and video podcasts. Find a show, subscribe by RSS or import your subscriptions from an OPML file.

## Quick start with Docker Compose

1. Set `PODARR_PASSWORD`, `PODARR_UID` and `PODARR_GID` in a private `.env` file next to `compose.yaml`.
2. Give that user write access to `data/` and `media/`.
3. Run `docker compose up -d --build` and open [PodArr](http://127.0.0.1:8787).
4. Sign in as `admin`, search for a podcast or paste its feed URL, then select **Add to library**.

Video conversion is optional. To pair [BrokkrMedia](https://github.com/kladhest-se/BrokkrMedia), open **Settings → Remote Transcoding**.

[Local and Synology setup](SETUP.md) · [Changelog](CHANGELOG.md) · [GPLv3](licence.md)

## Build the Synology SPK

The package targets `broadwellnk` on DSM 7.4.1-90080 or newer and uses the `sc-podarr` service account. Install SynoCommunity **FFmpeg 8** (`ffmpeg8`) on the NAS.

Use macOS or Linux with Git, Go 1.27.5, Python 3, a POSIX shell and shasum. Docker is optional. Skip the first two commands if already at the repository root.

```sh
git clone https://github.com/kladhest-se/PodArr.git
cd PodArr
set -e
go test ./...
sh build-spk.sh
```

The script checks DSM shell scripts, cross-compiles PodArr for Linux AMD64, runs `synology/build.py` and verifies the SHA-256 checksum. Find the unsigned `PodArr-0.1-0057-broadwellnk.spk`, its `.sha256` file and the standalone Linux binary in `dist/`.

To verify the package again after copying it, keep the checksum beside it and run the following from the repository root.

```sh
(cd dist && shasum -a 256 -c PodArr-0.1-0057-broadwellnk.spk.sha256)
```

Fresh DSM installs offer a username (default `admin`), password and confirmation. Leaving both password fields blank gives anyone with network access full administrative access. Upgrades skip the account screen and keep your sign-in settings.

Back up your configuration and database, then select the SPK in **DSM → Package Center → Manual Install**. For upgrades, increment the build number in `synology/INFO` and keep the filename in `build-spk.sh` in sync. Renaming the file alone does not change the package version.

## Connections

In **Settings → Connections**, choose **Add connection → Plex → Sign in with Plex**. Approve access and select a server. Under Playback sync, optionally choose a library for each folder and a sync interval. Save and confirm to share playback history in both directions. Leave sync off for library refreshes only.

Automatic refresh matches the most specific Plex folder for each podcast type. If mount paths differ, PodArr looks for a unique Audio Podcasts or Video Podcasts library of the right type. Use Test to check both routes. Set individual audio or video overrides if needed. Existing manual selections take precedence.

For optional conversions, open **Clients** in BrokkrMedia and choose **Add client**. Name the client, allow scanning and transcoding, grant access to the relevant media folders and save. Copy the key into **Settings → Remote Transcoding → Add connection** with the HTTPS address and media root, then select **Test and save**.

### Multiple BrokkrMedia workers

Add a connection for each server. Give each a name, HTTPS address, pairing code and media root. Each server needs access to the same source files. Pause the conversion queue before editing an active pool. Open the conversion queue from Activity → Queue.

Set parallel jobs on each BrokkrMedia server. With one enabled server the app submits directly to its queue. With multiple servers, the app checks capacity and prioritizes available servers by priority (1 first, 100 last). Equal priorities favor more free slots, then fewer waiting jobs. If all are busy, a reachable server queues the request. The app retries waiting jobs on that server to keep their position. Running jobs stay on the original server. Disabling a server stops new submissions without cancelling running jobs.

## Repair podcast tags for Plex

PodArr writes show names to Artist and Album Artist, uses the show name plus publication year for Album when dated, and uses the episode title for Title. Tagging original MP3 and M4A downloads does not require artwork. The audio is copied without re-encoding. If tagging fails on an original download, PodArr keeps the source file.

Back up your media before using **Settings → Metadata → Repair audio tags**. The repair checks all managed MP3 and M4A downloads. It skips matching tags, ignores unmanaged files and reports changed or unavailable files. It can replace custom tags. PodArr checks the new tags and compares audio packet hashes before replacing a file. After completion, scan the audio library in Plex and refresh its metadata.

### Services and media permissions

In Settings → Services, choose Add service to include a directory. Apply your edits and select Save changes. Disabling a service excludes it from All directories searches. Direct searches and pasted links remain available. Podcast Index requires credentials on the server.

In Media Management, use Edit naming separately for audio and video podcasts. Enable Set permissions to apply octal modes to new folders and downloads. Folder mode 775 gives files mode 664 when file mode is empty. Owner and group accept names or numeric IDs. Leave them blank to keep current ownership. DSM can reject ownership changes by the package account.

### Playback sync and worker storage

Open Settings → Connections and select the saved Plex or Jellyfin connection. Plex loads the available libraries from the saved server. Use Refresh libraries to retry. Library scans require permission on the server. Under Playback sync, use Find libraries, select a library and compare files before enabling sync.

In Settings → Remote Transcoding, add a remote transcoder connection. Set Media root to the parent of the mapped library folders. For a file under `/media/tv`, use `/media` and map `tv` on the worker. Leave Shared base directory empty for HTTPS delivery. For shared delivery enter the client path to the worker’s `BaseDir`. The app uses `finished/podarr` within it. Test and save verifies that both devices see the same output directory. Previously configured output folders remain usable.

## YouTube pacing

YouTube transfers run one at a time and wait two minutes after each download attempt. Set the delay to 0–3600 seconds in Settings → Downloads → Queue. Zero disables pacing. The timer is local to this process and resets on restart.
