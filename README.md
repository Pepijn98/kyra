# Kyra

Kyra is an invite-only file host. Each account gets one upload token. Images and files get a random name under the uploader’s UUID, and anyone with the URL can download them without signing in.

Kyra runs locally for now. VPS hosting, Discord delivery and the full Svelte 5 dashboard are on the [roadmap](TODO.md).

## Exploring the code

- **Go 1.26 and Fiber v3** — [Server startup](main.go), [API routes](routes/api.go) and [authentication](middleware/authenticate.go)
- **SQLite** — [Accounts, invitations and upload metadata](database/)
- **Storage** — [Images and thumbnails](routes/images.go), [file uploads, static delivery and ShareX](routes/files.go)
