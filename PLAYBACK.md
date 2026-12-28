# Playback sync

Sync is optional. Each app has one shared playback history. Use the same person's Plex and Jellyfin accounts throughout. Changes can travel between both servers through the app.

1. Back up the library database. Configure Plex or Jellyfin in Connections. For Plex audio, enable Store track progress in the music library.
2. Open Settings → Media Servers → Playback sync. Find libraries and choose the server library and Jellyfin user if applicable.
3. Use your existing download folder. No extra filesystem mount or server path is required. If Docker maps the same files to a different directory, expand **Different server path** and enter its folder. Compare files to preview exact paths.
4. Choose an interval and enable two-way sync. PlayArr copies this browser's saved positions into empty app records during setup.

## Matching

The first scan saves links by server item ID. Later checks prefer that ID even if the file moves. Otherwise the app looks for a unique mapped path, then a unique metadata match.

- PlayArr uses the series TVDB ID plus season and episode, or TMDB and IMDb IDs for movies.
- PodArr can use the feed URL and episode GUID when the server returns both. Many audio libraries only provide file paths.

Choose **Review matches** to find unmatched files or filter by method. Title suggestions use year and duration when available and require confirmation. **Unlink** excludes a file until you choose **Allow matching** or link it manually. Review works while paused. Use **Sync now** after resuming to apply changes. Sync history retains the last 20 checks per mapping.

## Playback

On the first check, progress on one side fills an empty history on the other. Different histories require a choice. Later checks propagate changes, including resets. Use Keep local or Keep server for conflicts. Missing or ambiguous paths are skipped. A server may ignore short resume positions or unsupported audio formats.

The app checks every five minutes by default and looks for local changes every 30 seconds. Use Sync now for an immediate check. Pause stops transfers. Disconnect keeps existing history. Recreate mappings after changing credentials.

PodArr excludes remote completions from automatic played-episode removal. Independent storage and age limits still apply.
