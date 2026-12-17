# Kyra

Kyra is a self-hosted file manager for personal screenshots and occasional larger files. The goal is to take a screenshot with ShareX, upload it to your own server, and get a link on your clipboard ready to paste.

## Development status

Kyra v2 has a local, single-owner HTTP API built with Go’s `net/http` package and SQLite. Upload PNG or JPEG files, list the newest 100 images, and retrieve private originals, thumbnails and previews across restarts. See the [roadmap](TODO.md) for ShareX integration, public links and deletion.

**Keep this build local.** The server binds to 127.0.0.1. All image URLs require a bearer token. Do not serve the data directory as static files.

## Local setup

Use Go 1.25 and PowerShell 7 from the repository root. Go downloads the pinned modules on first build. No frontend assets, C compiler, libvips, .env or remote database are required.

```powershell
$env:CGO_ENABLED = '0'
go build -mod=readonly -o kyra.exe .
go test -count=1 -v ./...
go vet ./...
```

Alternatively, run `make` to build the server under `bin/` and `make test` to run the suite. The commands below use the executable in the repository root.

Run initialization only once. Choose a new directory and a password of 12–72 bytes. The parent directory must exist. Initialization refuses existing directories. Keep custom data directories outside the checkout to avoid committing private files.

```powershell
$env:KYRA_OWNER_PASSWORD = Read-Host 'New owner password' -MaskInput
try {
    .\kyra.exe -init owner@example.test -data kyra-data
} finally {
    Remove-Item Env:KYRA_OWNER_PASSWORD
}
.\kyra.exe -data kyra-data -port 8080
```

On subsequent runs use only the last command. [Schema v1](schema.sql) creates kyra.sqlite and records SQLite user_version 1 in the owner creation transaction. Startup rejects unknown versions. There is no legacy import. Keep the database and image subdirectories together.

## Local smoke test

In another PowerShell window, use a test image named sample.png. Repeat the login and list calls after restarting. Sessions expire after 12 hours or at shutdown.

```powershell
$api = 'http://127.0.0.1:8080/api/v2'
$body = @{email='owner@example.test'; password=(Read-Host 'Password' -MaskInput)} | ConvertTo-Json
$session = Invoke-RestMethod "$api/auth/login" -Method Post -ContentType application/json -Body $body
$headers = @{Authorization="Bearer $($session.token)"}
Invoke-RestMethod "$api/auth/me" -Headers $headers
$upload = Invoke-RestMethod "$api/images" -Method Post -Headers $headers -Form @{image=(Get-Item ./sample.png)}
(Invoke-RestMethod "$api/images" -Headers $headers).images
foreach ($url in $upload.original_url, $upload.thumbnail_url, $upload.preview_url) {
    (Invoke-WebRequest "http://127.0.0.1:8080$url" -Headers $headers).StatusCode
    (Invoke-WebRequest "http://127.0.0.1:8080$url" -SkipHttpErrorCheck).StatusCode
}
Invoke-RestMethod "$api/auth/logout" -Method Post -Headers $headers
```

Each pair should return 200 with a valid token and 401 without one. [TestPrivateFlow](backend_test.go) exercises this flow automatically using generated files and a disposable owner.

## Image storage and limits

- Send one multipart field named `image`. The server accepts PNG or JPEG up to 16 MiB, 24 million pixels and 16,384 pixels per side.
- Kyra stores the original bytes unchanged and records a SHA-256 digest. Original files may retain embedded metadata.
- Every image gets a JPEG thumbnail with a 360 px long edge. Above 2,000 px, Kyra also generates a JPEG preview with a 2,000 px long edge. For smaller images, `preview_url` points to the original.
- The server processes one upload at a time. An overlapping upload can return HTTP 429. Listing returns the newest 100 records without pagination.

## Exploring the code

- [Startup and storage](main.go) and [private routes](routes.go)
- [Upload and retrieval](images.go) and [image processing](process.go)
- [Legacy Vue source](template/src) remains separate from the server. Svelte 5 is planned.

Development happens on [v2](https://github.com/Pepijn98/kyra/tree/v2). The signed [v1-archive](https://github.com/Pepijn98/kyra/tree/v1-archive) tag preserves the last snapshot of the original [next](https://github.com/Pepijn98/kyra/tree/next) branch.

## License

[MIT](LICENSE)
