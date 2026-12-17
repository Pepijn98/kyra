# Kyra

Kyra is an invite-only file host for sharing screenshots with ShareX. Members can create and revoke direct links. Anyone with an active link can view the image without signing in.

Kyra currently runs locally. Public HTTPS links for Discord, general file uploads and a Svelte 5 dashboard are on the [roadmap](TODO.md).

## Exploring the code

- **Go 1.26 and Fiber v3** — [Server startup](main.go), [API routes](routes/api.go) and [authentication](middleware/authenticate.go)
- **SQLite** — [Database setup and migrations](database/) for accounts, invitations, uploads and links
- **Image processing** — [PNG and JPEG uploads](routes/images.go), [thumbnails and previews](utils/images.go)
- **ShareX** — [Custom uploader export, device tokens and share links](routes/sharing.go)
