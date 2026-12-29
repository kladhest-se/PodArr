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

The script checks DSM shell scripts, cross-compiles PodArr for Linux AMD64, runs `synology/build.py` and verifies the SHA-256 checksum. Find the unsigned `PodArr-0.1-0075-broadwellnk.spk`, its `.sha256` file and the standalone Linux binary in `dist/`.

To verify the package again after copying it, keep the checksum beside it and run the following from the repository root.

```sh
(cd dist && shasum -a 256 -c PodArr-0.1-0075-broadwellnk.spk.sha256)
```

Fresh DSM installs offer a username (default `admin`), password and confirmation. Leaving both password fields blank gives anyone with network access full administrative access. Upgrades skip the account screen and keep your sign-in settings.

Back up your configuration and database, then select the SPK in **DSM → Package Center → Manual Install**. For upgrades, increment the build number in `synology/INFO` and keep the filename in `build-spk.sh` in sync. Renaming the file alone does not change the package version.

## Connections

In **Settings → Connections**, choose **Add connection → Plex → Sign in with Plex**. Approve access and select a server. Under Playback sync, optionally choose a library for each folder and a sync interval. Save and confirm to share playback history in both directions. Leave sync off for library refreshes only.

Automatic refresh matches the most specific Plex folder for each podcast type. If mount paths differ, PodArr looks for a unique Audio Podcasts or Video Podcasts library of the right type. Use Test to check both routes. Set individual audio or video overrides if needed. Existing manual selections take precedence.

For optional conversions, open **Clients** in BrokkrMedia and choose **Add client**. Name the client, allow scanning and transcoding, and save. Copy the key into **Settings → Remote Transcoding → Add connection** with the HTTPS address, then select **Test and save**.

### Multiple BrokkrMedia workers

Add a connection for each server. Enter its HTTPS address and API key. Each server needs access to the same source files. Pause the conversion queue before editing an active pool. Open the conversion queue from Activity → Queue.

Set parallel jobs on each BrokkrMedia server. With one enabled server the app submits directly to its queue. With multiple servers, the app checks capacity and prioritizes available servers by priority (1 first, 100 last). Equal priorities favor more free slots, then fewer waiting jobs. If all are busy, a reachable server queues the request. The app retries waiting jobs on that server to keep their position. Running jobs stay on the original server. Disabling a server stops new submissions without cancelling running jobs.

## Repair podcast tags for Plex

PodArr writes show names to Artist and Album Artist, uses the show name plus publication year for Album when dated, and uses the episode title for Title. Tagging original MP3 and M4A downloads does not require artwork. The audio is copied without re-encoding. If tagging fails on an original download, PodArr keeps the source file.

Back up your media before using **Settings → Metadata → Repair audio tags**. The repair checks all managed MP3 and M4A downloads. It skips matching tags, ignores unmanaged files and reports changed or unavailable files. It can replace custom tags. PodArr checks the new tags and compares audio packet hashes before replacing a file. After completion, scan the audio library in Plex and refresh its metadata.

### Services and media permissions

In Settings → Services, choose Add service to include a directory. Apply your edits and select Save changes. Disabling a service excludes it from All directories searches. Direct searches and pasted links remain available. Podcast Index requires credentials on the server.

In Media Management, use Edit naming separately for audio and video podcasts. Enable Set permissions to apply octal modes to new folders and downloads. Folder mode 775 gives files mode 664 when file mode is empty. Owner and group accept names or numeric IDs. Leave them blank to keep current ownership. DSM can reject ownership changes by the package account.

### Playback sync and worker storage

Open Settings → Connections and select the saved Plex or Jellyfin connection. Plex loads the available libraries from the saved server. Use Refresh libraries to retry. Library scans require permission on the server. Under Playback sync, use Find libraries, select a library and compare files before enabling sync.

In Settings → Remote Transcoding, enter the HTTPS address and client API key. For shared delivery enter the local share root, for example `/volume1/media_brokkrmedia`. Test and save retrieves the server hostname and UUID and verifies `<root>/<worker UUID>/finished/<client ID>`. Leave the path blank for HTTPS delivery. Original files must be mounted on the worker with aliases matching library directory names. Existing explicit media prefixes remain supported.

## Optional YouTube access on Synology

Try public access first. In **Settings → Services → YouTube**, select **Test access & resume**. A successful test releases paused downloads. Use **Retry** for an earlier failed download. The test checks video access and cannot confirm account identity.

If you need to use your own session, treat the file like a password. [yt-dlp warns about account restrictions](https://github.com/yt-dlp/yt-dlp/wiki/Extractors#exporting-youtube-cookies). Only use a trusted NAS and secure the dashboard before enabling this.

1. **Safari on Mac** — [Safari’s built-in export](https://support.apple.com/guide/safari/export-browsing-data-ibrwebf10132/mac) omits cookies. [yt-dlp on macOS](https://github.com/yt-dlp/yt-dlp/blob/master/yt_dlp/cookies.py) can use Safari locally, including a custom database path. The NAS cannot read your Mac’s session directly. Never upload a Safari database or a [full browser export](https://github.com/yt-dlp/yt-dlp/wiki/FAQ#how-do-i-pass-cookies-to-yt-dlp). Safari can upload an existing Netscape cookie file. If you already have one for YouTube only, skip to step 3.
2. **Firefox** — Use a separate profile just for YouTube. If you trust a [site-specific exporter](https://addons.mozilla.org/en-US/firefox/addon/export-cookies-txt/), review its permissions first. On YouTube choose **current domain** only and save as `youtube.cookies.txt` in [Netscape format](https://github.com/yt-dlp/yt-dlp/wiki/FAQ#how-do-i-pass-cookies-to-yt-dlp). PodArr rejects files containing domains outside `youtube.com` and its subdomains. Never transfer an all-sites export.
3. **Import** — Open **Settings → Services → YouTube** over HTTPS in Safari or Firefox. Select **Import cookie file** and choose the file (1 MiB maximum). Confirm if replacing an existing session. An invalid upload leaves the saved file untouched. Skip to step 4. With sign-in disabled, anyone who can reach the dashboard can replace or remove this session.

   **Manual alternative** — Use SFTP to upload the file to your private NAS home folder. For the standard DSM package, run the following in an SSH session on the NAS as an administrator. Check the destination against the path shown in YouTube settings first.

```sh
sudo install -m 600 -o sc-podarr -g sc-podarr "$HOME/youtube.cookies.txt" /var/packages/PodArr/var/youtube.cookies.txt
```

4. **Verify** — Reopen the YouTube settings and select **Test access & resume**. The app reads the file on each new YouTube download. Once installed, delete the temporary copies from the Mac and NAS home folder. To return to public access, select **Remove session** in YouTube settings. If the session expires, repeat the steps.

## YouTube pacing

YouTube transfers run one at a time and wait two minutes after each download attempt. Set the delay to 0–3600 seconds in Settings → Downloads → Queue. Zero disables pacing. The timer is local to this process and resets on restart.

## Conversion profiles

Update BrokkrMedia to support /v2/job first. Open Settings → Remote Transcoding → Conversion profiles. Each app keeps its own rules across workers. Apple ecosystem defaults to MP4 with HEVC (hvc1) and AAC-LC. Universal compatibility targets H.264. Storage efficient uses HEVC and rejects larger results. Custom lets you change quality, AAC bitrate, stream copying and larger-file acceptance.

Scan library checks compatibility without replacing files. Scan again after changing profiles to refresh decisions. Each new job keeps the profile it started with. Matching streams can be copied, including remuxing without encoding. The app skips detected HDR, 10/12-bit sources and extra tracks. Test one conversion before bulk conversion. Successful imports replace originals and the Apple preset allows larger output.

## Remote jobs in Activity → Queue

Enable automatic conversion in Settings → Remote Transcoding after testing the worker. New video downloads wait in a hidden file in the destination directory while the app checks them with local ffprobe (SynoCommunity FFmpeg 8). BrokkrMedia handles fallback inspection when local stream information is unavailable. The app imports the original when the profile skips conversion or installs the verified MP4 after conversion. If a staged job fails or is cancelled, use Retry or Import original. Scan & manage videos opens the library scan and conversion controls. Download pauses and conversion pauses remain independent.

### Automatic conversion rules

Open Settings → Quality → Video conversion rules. Manual leaves downloads alone. When reachable checks the enabled workers before submitting a matching job. A busy server can queue it. If none responds for that media root, the original is kept. Always queue retains the existing automatic workflow with retry for failures. Source codec, minimum height and video re-encoding filters apply to new automatic jobs only. Manual scans still evaluate the full output profile. Audio podcasts are excluded.


### Restarting during a remote conversion

With a reconnect-capable BrokkrMedia worker, new conversions survive an app restart. The app reconnects to the assigned worker, including during verification. An interrupted transfer starts again from the verified output. Cancel explicitly stops the remote attempt. Keep the worker running until delivery and import finish. Update the worker first while idle, then update the app.
