# Live Personal Tool (Web)

The web application is an ExtJS 7 client served by a Go/Gin API. SQLite is
initialized from `database/schema.sql` and `database/seed.sql` on first launch.

## Requirements

- Go 1.22 or newer
- ExtJS 7.0.0 SDK (the default path is
  `/home/me/LexarStorage/Projects/Extjs/sdk/ext-7.0.0`)

The client loads ExtJS directly from the SDK, so Sencha Cmd is not required for
local development.

The ExtJS client uses the Indonesian locale: numbers display with `.` as the
thousands separator and `,` as the decimal separator. Number fields submit
canonical decimal values to the API, so this UI setting does not alter existing
numeric data in SQLite or sync payloads.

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

### Google Cloud setup

1. In the [Google Cloud Console](https://console.cloud.google.com/), create or
   select a project. You can use a project in your Google Workspace
   organization; a Google Workspace subscription is not required just to create
   a Cloud project.
2. Open **APIs & Services → Library**, find **Google Drive API**, and enable it
   for the project.
3. Configure the OAuth consent screen in **Google Auth Platform**. Choose
   **External** if users outside your Workspace organization (including
   personal Gmail accounts) need access. Choose **Internal** only if all users
   belong to your Workspace organization.
4. While the app is in **Testing**, open **Audience → Test users** and add each
   Google account that should be able to connect. For example, add
   `you@example.com`. Only listed test users can authorize the app in Testing
   mode.
5. Under **Google Auth Platform → Clients**, create an OAuth client with
   application type **Web application**. Add the callback URL below as an
   authorized redirect URI, then use the generated client ID and secret in the
   application configuration.

The app requests the `drive.file` scope. To enable Drive sync, provide:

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
`drive.file` scope. OAuth and Drive sync require valid Google credentials.

## BMI guidance

Fit Track displays informational BMI target bands of 18.5–24.9 for ages under
50, 20.0–24.9 for ages 50–69, and 21.5–24.9 for ages 70 and above. These
age-based ranges are implementation guidance, not medical advice or a
diagnostic measure.
