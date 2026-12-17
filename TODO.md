# Kyra v2 roadmap

Kyra is an invite-only file host. Members can upload through ShareX and give anyone a direct download link. Private libraries, devices and link management are scoped to each account.

**Local sharing milestone tested with a simulated ShareX client.** Private storage, device uploads, direct links and independent revocation work across restart. Keep this build local. Real ShareX capture and clipboard verification remain open.

## Completed groundwork

- [x] Preserve the original project on [next](https://github.com/Pepijn98/kyra/tree/next) and tag the final snapshot [v1-archive](https://github.com/Pepijn98/kyra/tree/v1-archive).
- [x] Make `v2` the default branch and update the [README](README.md).
- [x] Assess the legacy backend in isolation. The image handler produced an original, thumbnail and metadata with an injected owner. Login and routed uploads failed, listing returned 501, and anonymous reads succeeded.
- [x] Choose a fresh Go backend and retain the useful image processing logic.
- [x] Choose Svelte 5 for the new dashboard. The legacy frontend uses Vue 3.
- [x] Design the six Midnight desktop screens in Figma — Images, Documents, Profile, Settings, Login and Register.

## 1. Backend and private storage

- [x] Build and test the Go server independently of frontend assets, remote services, real credentials and native image libraries.
- [x] Initialize persistent SQLite schema v1 and configurable disk storage. Reject unsupported schema versions.
- [x] Restore Fiber and the config, database, middleware, models, routes and utils packages.
- [x] Bootstrap the owner and accept new accounts only through single-use invitations. Test login, logout, session expiry and current user.
- [x] Upgrade existing stores to schema v3 while preserving uploads, devices and links under the original owner.
- [x] Upgrade to schema v4 with stable invitation IDs and fixed expiry deadlines. Verify migration rollback, restart and existing account access.
- [x] Allow only the owner to list and revoke unused invitations. Test one-time disclosure, expiry boundaries, failed signups and concurrent redemption.
- [x] Verify member isolation and anonymous downloads through revocable links.
- [x] Preserve original PNG and JPEG files, compute SHA-256, generate thumbnails and previews, and bound upload size and decoded dimensions.
- [x] Authenticate uploads, list the latest 100 images and protect originals, thumbnails and previews. Deny anonymous API and legacy static requests.
- [x] Test malformed uploads and cleanup after a failed database insert. Verify persistence across restart and document local setup in the [README](README.md).
- [x] Upgrade SQLite v1 to v2 transactionally. Test existing owner and image data, rollback and restart.
- [ ] Implement owner password changes and session revocation.
- [x] Separate owner sessions from revocable upload-only credentials. Return the device token only in the export and store its digest.
- [ ] Finalize browser authentication and CSRF protection.
- [ ] Add pagination, search, filters and selectable sort order.
- [ ] Test duplicate files, quota limits, interrupted writes and disk errors.

## 2. ShareX, sharing and file management

- [ ] Publish tested request and response examples for auth, uploads, errors, pagination and storage usage. Decide API versioning and compatibility with existing URLs.
- [x] Export a ShareX custom uploader (`.sxcu`) and simulate its authenticated multipart upload and direct URL extraction. Ignore credential-bearing exports in Git.
- [x] Keep uploads private by default. Verify explicit sharing, independent device and link revocation, no-store responses and denied reads across restart.
- [ ] Verify desktop ShareX import, capture and actual URL copied to the clipboard.
- [ ] Add optional expiry for links and device tokens. Test downstream caches when a delivery service exists.
- [ ] Support general files and occasional large uploads with progress, cancellation, safe downloads and storage quotas.
- [ ] Add duplicate detection, optional image metadata removal and automatic cleanup. Preserve data referenced by other uploads.
- [ ] Implement trash, undo, restore and permanent deletion. Define retention and what happens to shared links on delete and restore.
- [ ] Provide stable file IDs and test bulk operations, partial failures and undo before connecting deletion effects.

## 3. Midnight dashboard

- [ ] Build the Svelte 5 and TypeScript shell. Evaluate SvelteKit static output, Tailwind CSS, Bits UI, Lucide, pnpm and native fetch or ky.
- [ ] Embed compiled assets in Go for production. Test deep links and API routing without requiring a Node server at runtime.
- [ ] Keep the original Kyra logo, Ubuntu typeface, coral `#F5704B`, charcoal canvas `#101116` and dark panels `#191A21`. Adapt the desktop sidebar and three-column gallery to smaller screens.
- [ ] **Login and Register** — redeem invitation codes, handle invalid or used codes, restore sessions and support logout.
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

- [ ] Package for a VPS with Docker Compose. Document durable data paths, health checks, resource limits and restart behavior.
- [ ] Run as non-root with minimal mounts, no Docker socket and restricted network access. Reserve disk space for the host.
- [ ] Configure trusted HTTPS base URLs for ShareX uploads and direct image links. Keep loopback defaults for local development.
- [ ] Back up SQLite and matching files to a separate device. Test restore and rollback before public use.
- [ ] Route HTTPS through Kyra’s access checks. Keep raw storage private. Verify a real ShareX upload, Discord preview, signed-out download and revoked-link response from another network.
- [ ] Add GitHub Actions for builds and tests. Evaluate automated deployment only after a reliable manual release and rollback.

## Later ideas and open decisions

- [ ] Add the owner dashboard for issuing, listing and revoking invitations with visible expiry times.
- [ ] Explore custom aliases, password-protected links, Markdown and BBCode copying, and usage statistics.
- [ ] Revisit alternate storage if VPS capacity or bandwidth becomes a constraint.
