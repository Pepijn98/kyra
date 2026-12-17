# Kyra v2 roadmap

Kyra is a personal file host. The main workflow is to capture a screenshot in ShareX, upload it to your own server, and paste the resulting link into Discord. Larger files are a secondary use case.

**Current priority — rebuild the Go backend.** Before starting the full dashboard, prove that the owner can upload a PNG, list it, restart the server, and retrieve the original and thumbnail. Anonymous requests for either private file must fail.

## Completed groundwork

- [x] Preserve the original project on [next](https://github.com/Pepijn98/kyra/tree/next) and tag the final snapshot [v1-archive](https://github.com/Pepijn98/kyra/tree/v1-archive).
- [x] Make `v2` the default branch and update the [README](README.md).
- [x] Assess the legacy backend in isolation. The image handler produced an original, thumbnail and metadata with an injected owner. Login and routed uploads failed, listing returned 501, and anonymous reads succeeded.
- [x] Choose a fresh Go backend and retain the useful image processing logic.
- [x] Choose Svelte 5 for the new dashboard. The legacy frontend uses Vue 3.
- [x] Design the six Midnight desktop screens in Figma — Images, Documents, Profile, Settings, Login and Register.

## 1. Backend and private storage — in progress

- [ ] Make a clean checkout build and test without a frontend bundle, remote database, real credentials or manual libvips patches.
- [ ] Replace the PlanetScale, in-memory SQLite and Turso experiments with persistent local SQLite, migrations and configurable disk storage.
- [ ] Bootstrap a single owner without public registration. Test login, logout, session expiry, current user and password changes.
- [ ] Separate browser authentication from revocable device tokens. Protect browser writes against CSRF and keep secrets out of responses and logs.
- [ ] Port and regression-test image validation, hashing, thumbnail generation and metadata persistence. Bound upload size and decoded image dimensions.
- [ ] Implement authenticated upload, paginated listing, search, filters, sorting and retrieval. Check ownership on originals and thumbnails.
- [ ] Remove direct public access to storage directories. Test anonymous requests against both API paths and legacy static URLs.
- [ ] Test malformed uploads, duplicate files, quota limits, interrupted writes, disk errors and cleanup after failed database writes.
- [ ] Run the first milestone end to end using temporary data. Verify persistence after restart, then document setup, migrations and repeatable test commands in the README.

## 2. ShareX, sharing and file management

- [ ] Publish tested request and response examples for auth, uploads, errors, pagination and storage usage. Decide API versioning and compatibility with existing URLs.
- [ ] Export a ShareX custom uploader (`.sxcu`). Test capture → authenticated multipart upload → direct URL copied to clipboard. Keep live tokens out of the repo.
- [ ] Distinguish private uploads from intentionally shared files. Use unpredictable links and support expiry and revocation. Test that revoked links stop serving cached content.
- [ ] Support general files and occasional large uploads with progress, cancellation, safe downloads and storage quotas.
- [ ] Add duplicate detection, optional image metadata removal and automatic cleanup. Preserve data referenced by other uploads.
- [ ] Implement trash, undo, restore and permanent deletion. Define retention and what happens to shared links on delete and restore.
- [ ] Provide stable file IDs and test bulk operations, partial failures and undo before connecting deletion effects.

## 3. Midnight dashboard

- [ ] Build the Svelte 5 and TypeScript shell. Evaluate SvelteKit static output, Tailwind CSS, Bits UI, Lucide, pnpm and native fetch or ky.
- [ ] Embed compiled assets in Go for production. Test deep links and API routing without requiring a Node server at runtime.
- [ ] Keep the original Kyra logo, Ubuntu typeface, coral `#F5704B`, charcoal canvas `#101116` and dark panels `#191A21`. Adapt the desktop sidebar and three-column gallery to smaller screens.
- [ ] **Login and Register** — restore sessions and handle logout. Keep the invitation form disabled unless invitations are explicitly supported.
- [ ] **Images** — thumbnails, search, filters, pagination, sorting, quick copy, fullscreen previews, multi-select and bulk actions.
- [ ] **Documents** — file type, name, size, upload date, access status, sharing and downloads.
- [ ] **Profile** — account details, password, usage by file type and masked device tokens with creation and revocation.
- [ ] **Settings** — metadata, duplicate handling, sharing defaults, link expiry, gallery layout, details and motion preferences.
- [ ] Add drag and drop, clipboard paste, upload queue, progress, retry, keyboard shortcuts and accessible notifications.
- [ ] Test keyboard focus, reduced motion, narrow screens, slow uploads, expired sessions, empty results and errors.

## 4. Gallery motion

- [ ] **Classic** — shrink and fade the deleted card. Use stable IDs and FLIP to slide remaining cards left across row boundaries with a subtle spring bounce.
- [ ] **Vacuum** — bend the image into a small bin that shakes on impact.
- [ ] **Disintegrate** — dissolve from one corner into particles sampled from the thumbnail.
- [ ] **Poof** — expand, collapse, then release smoke and coral flecks.
- [ ] **Shatter** — break into irregular rotating fragments that fall and fade.
- [ ] **Paper plane** — fold the image and fly it away along a curve.
- [ ] Offer a fixed effect, random selection from enabled effects or no motion. Avoid immediate repeats when possible. Add speed, spring intensity and a preview that never deletes data.
- [ ] Keep effects independent of API completion. Handle failed deletes, rapid undo, page changes and staggered batches. Respect reduced motion, cap particle counts and clean up overlays.
- [ ] Explore Svelte transitions and springs, Canvas 2D for particles and optional WebGL for distortion. Provide a lightweight fallback.
- [ ] Polish upload entry, copy confirmation, drop zone, viewer zoom, selection toolbar, toasts, storage meter, toggles, completion particles and undo.

## 5. Hosting and operations

- [ ] Package with Docker Compose for an Ubuntu host. Document durable data paths, health checks, resource limits and a portable VPS migration path.
- [ ] Run as non-root with minimal mounts, no Docker socket and restricted network access. Isolate other home services. Reserve disk space for the host.
- [ ] Start on the LAN. Verify restart behavior, real ShareX uploads and bandwidth under load before allowing public downloads.
- [ ] Back up SQLite and matching files to a separate device. Test restore and rollback before public use.
- [ ] Evaluate Tailscale for private remote access and Cloudflare Tunnel for public links. Keep management private and expose only a restricted delivery service. Test isolation, expiry and revocation from outside the LAN.
- [ ] Add GitHub Actions for builds and tests. Evaluate automated deployment only after a reliable manual release and rollback.

## Later ideas and open decisions

- [ ] Decide whether to support invitation-only accounts beyond the owner.
- [ ] Explore custom aliases, password-protected links, Discord previews, Markdown and BBCode copying, and usage statistics.
- [ ] Revisit alternate storage or a VPS if disk capacity, bandwidth or isolation becomes a constraint.
