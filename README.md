# Kyra

Kyra is a self-hosted file manager for personal screenshots and occasional larger files. The goal is to take a screenshot with ShareX, upload it to your own server, and get a link on your clipboard ready to paste.

## Development status

Kyra v2 is under development. The first milestone is a working Go backend that can authenticate an owner, save an upload, generate a thumbnail, and retrieve both files after a restart.

**Keep this build local.** The current server exposes files, images, and thumbnails through static routes outside the API’s authentication middleware. Anyone who can reach the server and knows a file’s path can request it.

| Area | Current code | Planned for v2 |
| --- | --- | --- |
| Backend | Go and Fiber v2 with image upload and thumbnail handlers | Tested upload, listing, sharing, and deletion flows |
| Storage | Turso/libSQL for metadata and local files on disk | Persistent SQLite with migrations and local file storage |
| Dashboard | Vue 3 and TypeScript, built with Vite | Svelte 5 and TypeScript with the Midnight dark theme |
| Integrations | Image upload endpoint | ShareX configuration export and revocable device tokens |

## Exploring the code

- [Server startup](main.go) and [routing](routes.go) connect the API and embedded dashboard.
- [Image handlers](routes/images.go) process uploads and thumbnails. The image listing endpoint still returns HTTP 501.
- [Database connection](database/connect.go) configures the current storage backend.
- [Dashboard source](template/src) contains the existing Vue implementation.

Development happens on [v2](https://github.com/Pepijn98/kyra/tree/v2). The signed [v1-archive](https://github.com/Pepijn98/kyra/tree/v1-archive) tag preserves the last snapshot of the original [next](https://github.com/Pepijn98/kyra/tree/next) branch.

## License

[MIT](LICENSE)
