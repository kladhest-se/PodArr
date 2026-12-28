# Application updates

Open System → Updates. Stable is the default and follows published GitHub releases, excluding pre-releases. Development follows the newest commit on main. Choose a channel, check for updates and confirm installation. Checks alone never install software.

## First installation

Install the updater-enabled SPK once through DSM or rebuild Docker with `docker compose up -d --build`. In open mode anyone with access to the app can install updates and restart it. Keep the application data directory private, persistent, writable and executable by the service account. No Docker socket or DSM admin access is needed.

An update replaces the running application and embedded UI. Use Package Center or rebuild the image for dependencies, package scripts and image changes. The bundle number stays the same during in-app updates. A new bundle number starts with its bundled app.

## Publishing

Push the workflow in .github/workflows/updates.yml to the public repository. Enable Actions and allow release asset uploads. Push to main for a development pre-release. Publish a regular GitHub release from a tag for Releases. Use simple version tags such as v0.2.0. Wait for the Linux build matching the host architecture.

The updater trusts GitHub and this repository's publishers. Protect main, release tags and workflow write access. It checks the asset size, GitHub SHA-256 digest and application identity before switching. There is no separate publisher signature.

## Recovery

Wait for downloads to finish. Updating interrupts playback. The app backs up SQLite before switching. Keep a separate backup of credentials and configuration. Once a Development build runs, the in-app updater locks that database to Development and disables Restore bundled app. Keep a separate backup from before the switch.

If the service cannot start, stop it and rename the active file under app-updates/<bundle> in the app data folder, then restart. Restore a compatible database backup if needed. Old builds remain in that folder until removed while stopped.
