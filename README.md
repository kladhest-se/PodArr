# PodArr

PodArr is a self-hosted library for audio and video podcasts. Find a show, subscribe by RSS or import your subscriptions from an OPML file.

## Quick start with Docker Compose

1. Set `PODARR_PASSWORD`, `PODARR_UID` and `PODARR_GID` in a private `.env` file next to `compose.yaml`.
2. Give that user write access to `data/` and `media/`.
3. Run `docker compose up -d --build` and open [PodArr](http://127.0.0.1:8787).
4. Sign in as `admin`, search for a podcast or paste its feed URL, then select **Add to library**.

Video conversion is optional. To pair [BrokkrMedia](https://github.com/kladhest-se/BrokkrMedia), open **Settings → Connections**.

[Local and Synology setup](SETUP.md) · [Plex setup](TUBEMETA.md) · [Changelog](CHANGELOG.md) · [GPLv3](licence.md)

## Connections

In **Settings → Connections**, choose **Plex → Configure → Sign in with Plex**. Approve access, select your server and libraries, then save.

For optional conversions, open the app over HTTPS and choose **BrokkrMedia → Configure**. Enter the worker HTTPS address, select **Connect with BrokkrMedia**, and approve the displayed app address in the dashboard. Return to the app and select **Test and save**.
