# Live Personal Tool (Web)

The web application is an ExtJS 7 client served by a Go/Gin API. SQLite is
initialized from `database/schema.sql` and `database/seed.sql` on first launch.

## Requirements

- Go 1.22 or newer
- ExtJS 7.0.0 SDK (the default path is
  `/home/me/LexarStorage/Projects/Extjs/sdk/ext-7.0.0`)

The client loads ExtJS directly from the SDK, so Sencha Cmd is not required for
local development.

## Run locally

From the repository root:

```sh
cd web/api
go run ./cmd/server
```

Open <http://127.0.0.1:8080/>. The default database, uploads, and backups are
stored under `web/database/`. On first launch the API creates the SQLite
database, applies the schema, and loads starter activity and maintenance
categories.

Run API tests and static checks from `web/api`:

```sh
go test ./...
go vet ./...
```

## Configuration

Set environment variables before starting the API to override defaults:

| Variable | Default | Purpose |
| --- | --- | --- |
| `WEB_API_ADDR` | `127.0.0.1:8080` | HTTP listen address |
| `WEB_DATABASE_PATH` | `../database/live_personal_tool.sqlite` | SQLite database file |
| `WEB_DATABASE_BOOTSTRAP` | `../database` | Directory containing schema and seed SQL |
| `WEB_MEDIA_DIR` | `../database/uploads` | Uploaded profile and maintenance images |
| `WEB_BACKUP_DIR` | `../database/backups` | Server-side temporary backup files |
| `WEB_CLIENT_DIR` | `../client` | ExtJS application files |
| `EXTJS_SDK_PATH` | `/home/me/LexarStorage/Projects/Extjs/sdk/ext-7.0.0` | ExtJS SDK directory |

Database, bootstrap, media, backup, and client paths are resolved relative to
the current working directory; run the API from `web/api` when using defaults.

## Google Drive

To enable Drive sync, configure an OAuth client with the Google Drive API and
provide:

```sh
export GOOGLE_CLIENT_ID="your-client-id"
export GOOGLE_CLIENT_SECRET="your-client-secret"
```

Register this authorized redirect URI for the default local address:

```text
http://127.0.0.1:8080/api/v1/sync/callback
```

If the API address or externally visible URL differs, set
`GOOGLE_REDIRECT_URL` to the registered callback URL. The app requests the
`drive.file` scope. OAuth and Drive sync require valid Google credentials and
have not been verified against a live Google account.

## BMI guidance

Fit Track displays informational BMI target bands of 18.5–24.9 for ages under
50, 20.0–24.9 for ages 50–69, and 21.5–24.9 for ages 70 and above. These
age-based ranges are implementation guidance, not medical advice or a
diagnostic measure.
