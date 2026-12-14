# Local-First & Google Drive Sync Architecture Specification

## 1. System Overview & Core Principles
- **Pattern:** Local-First Architecture with Google Drive as a Cloud Sync Relay (Snapshot + Delta/Source-Separated JSON).
- **Clients:**
  1. **Mobile App:** Offline-capable local DB (SQLite/Drift/Room), background connectivity listener, foreground approval dialog when background sync was killed/deferred.
  2. **Web Localhost (Docker / XAMPP):** Local DB (SQLite/PostgreSQL/MySQL) with manual/scheduled Pull & Push endpoints to Google Drive API.
- **Conflict Strategy:** Git-like Three-Way / Version-Check Merge per record (`Accept Remote/GDrive`, `Keep Local`, or `Manual Edit`). **Never silently overwrite conflicting edits.**
- **Timestamp Standard:** All timestamps MUST be stored and compared in **ISO-8601 UTC** (`YYYY-MM-DDTHH:mm:ss.sssZ`).

## 2. Google Drive Storage Layout
Avoid single-file concurrent overwrites by isolating write files per client/device and maintaining a lightweight manifest:

- Folder: `/AppSyncData/` (using `drive.file` scope)
  - `sync_manifest.json` — Lightweight index containing latest revision counters, last sync timestamps, and file checksums per client.
  - `data_mobile_<device_id>.json` — Outbox/snapshot of records created or updated by the mobile client.
  - `data_web_<instance_id>.json` — Outbox/snapshot of records created or updated by the web localhost client.
  - *(Optional)* `base_snapshot.json` — Consolidated clean state after verified merges.

## 3. Local Database Schema (Mandatory Sync Metadata)
Every syncable entity table (e.g., `transactions`) MUST include these columns:

| Column | Type | Description |
| :--- | :--- | :--- |
| `id` | `TEXT (UUID v4)` | Globally unique ID generated on client at creation. |
| `payload` | `JSON / Columns` | Business fields (amount, category, notes, transaction_date, etc.). |
| `updated_at` | `TEXT (UTC ISO)` | Timestamp when the local record was last modified. |
| `base_updated_at` | `TEXT (UTC ISO) NULL` | Timestamp of the last version known to be in sync with GDrive (`NULL` if never synced). |
| `last_modified_by` | `TEXT` | Client identifier (e.g., `mobile_android_01`, `web_local_01`). |
| `is_deleted` | `INTEGER (0/1)` | Soft-delete flag (tombstone). Hard deletes are forbidden until synced. |
| `sync_status` | `TEXT` | Enum: `'SYNCED'`, `'PENDING'`, `'CONFLICT'`. |

### Auxiliary Table: `sync_conflicts`
Stores incoming remote payloads when a conflict is detected so the user can resolve them asynchronously:
- `conflict_id` (UUID, PK)
- `entity_type` (TEXT, e.g., `'transactions'`)
- `record_id` (TEXT, FK -> `transactions.id`)
- `local_snapshot` (JSON)
- `remote_snapshot` (JSON)
- `remote_updated_at` (TEXT UTC)
- `detected_at` (TEXT UTC)

## 4. State Machine & Client Workflows

### A. Local Write Flow (Create / Update / Soft-Delete)
1. **Create:** Generate UUID v4, set `updated_at = NOW_UTC`, `base_updated_at = NULL`, `is_deleted = 0`, `sync_status = 'PENDING'`.
2. **Update:** Modify fields, set `updated_at = NOW_UTC`, `sync_status = 'PENDING'` (keep `base_updated_at` untouched).
3. **Delete:** Set `is_deleted = 1`, `updated_at = NOW_UTC`, `sync_status = 'PENDING'`.
4. **Constraint:** If a record currently has `sync_status == 'CONFLICT'`, block normal edits until resolved via the Conflict Resolver UI.

### B. Mobile Sync Lifecycle (Offline -> Online -> Background/Foreground)
1. **Offline Mode:** All writes succeed immediately to local DB as `'PENDING'`. UI displays badge/counter of unsynced items.
2. **Network Restored (App Active / Background Worker Allowed):**
   - Trigger `SyncEngine.runSync()`.
   - If sync fails (network drop, token expired, conflict found), trigger local notification / in-app warning banner: *"Data belum tersinkronisasi, segera lakukan sync."*
3. **App Resumed / Opened After Background Termination:**
   - On app startup / `AppLifecycleState.resumed`, check:
     - `SELECT COUNT(*) FROM transactions WHERE sync_status = 'PENDING'` > 0, OR
     - Remote GDrive file `modifiedTime` / `md5Checksum` differs from last saved local sync state.
   - **Rule:** Do NOT auto-push blindly on cold start if background process was killed. Show an **Approval Modal**:
     - *"Ditemukan X perubahan lokal belum ter-sync & update dari Google Drive. Mulai proses sinkronisasi sekarang?"*
     - Actions: `[Sync Sekarang]` / `[Nanti]`.

### C. Web Localhost (Docker / XAMPP) Sync Lifecycle
1. Expose backend endpoints (or CLI/Cron worker):
   - `GET /api/sync/status` — Checks GDrive `modifiedTime` & `md5Checksum` vs local `sync_state` + counts local `PENDING` and `CONFLICT` records.
   - `POST /api/sync/execute` — Runs the Pull -> Merge -> Push pipeline.
2. UI displays sync indicator (Last synced time, Pending push count, Remote updates available, Conflict alert badge).

## 5. Git-Like Merge & Conflict Detection Algorithm

Execute in strict order: **1. Fetch Metadata -> 2. Pull & Diff -> 3. Merge/Flag Conflicts -> 4. Push Clean Pending -> 5. Update Manifest**.

```text
FOR EACH remote_record IN downloaded_remote_records:
  local_record = DB.findById(remote_record.id)

  # Case 1: New record from GDrive
  IF local_record IS NULL:
    DB.insert(remote_record, base_updated_at = remote_record.updated_at, sync_status = 'SYNCED')
    CONTINUE

  # Case 2: Remote hasn't changed since our last sync
  IF remote_record.updated_at == local_record.base_updated_at:
    # No remote change; if local is PENDING, it will be pushed in Step 4
    CONTINUE

  # Case 3: Remote changed, Local has NO unpushed edits (Fast-Forward Merge)
  IF local_record.sync_status == 'SYNCED':
    DB.update(remote_record, base_updated_at = remote_record.updated_at, sync_status = 'SYNCED')
    CONTINUE

  # Case 4: Both Local (PENDING) and Remote changed since base_updated_at
  IF local_record.sync_status == 'PENDING' AND remote_record.updated_at != local_record.base_updated_at:
    IF payloadEquals(local_record, remote_record) AND local_record.is_deleted == remote_record.is_deleted:
      # Identical changes on both sides -> Auto-resolve
      DB.update(base_updated_at = max(local, remote), sync_status = 'SYNCED')
    ELSE:
      # TRUE CONFLICT -> Halt auto-overwrite, store in sync_conflicts
      DB.upsertConflict(
        record_id = local_record.id,
        local_snapshot = local_record,
        remote_snapshot = remote_record
      )
      DB.setStatus(local_record.id, sync_status = 'CONFLICT')
```

### Push Step (After Merge):
1. Query all records where `sync_status == 'PENDING'` (exclude `'CONFLICT'`).
2. Write updated client file (`data_<client>_<id>.json`) and update `sync_manifest.json` on Google Drive.
3. On HTTP 200 OK from Drive API:
   - Update each pushed record: `base_updated_at = updated_at`, `sync_status = 'SYNCED'`.

## 6. Conflict Resolution Actions (Web & Mobile UI)

When `sync_conflicts` is non-empty, render a side-by-side diff (`Local Version` vs `Google Drive Version`) with 3 explicit resolution handlers:

1. **`resolveAcceptRemote(conflict_id)` (Accept GDrive):**
   - Overwrite local record fields with `remote_snapshot`.
   - Set `updated_at = remote_snapshot.updated_at`, `base_updated_at = remote_snapshot.updated_at`, `sync_status = 'SYNCED'`.
   - Delete row from `sync_conflicts`.

2. **`resolveKeepLocal(conflict_id)` (Keep Local):**
   - Keep current local record fields.
   - Set `base_updated_at = remote_snapshot.updated_at` (acknowledging remote version as new base), `updated_at = NOW_UTC`, `sync_status = 'PENDING'`.
   - Delete row from `sync_conflicts` and queue Push to GDrive.

3. **`resolveManualMerge(conflict_id, merged_payload)` (Edit Mandiri):**
   - Save user-edited `merged_payload` into local record.
   - Set `base_updated_at = remote_snapshot.updated_at`, `updated_at = NOW_UTC`, `sync_status = 'PENDING'`.
   - Delete row from `sync_conflicts` and queue Push to GDrive.

## 7. Implementation Guardrails for Copilot Agent
- **Idempotency:** Sync execution must use a mutex/lock flag (`isSyncing`) so concurrent triggers (e.g., connectivity listener + manual button click) never run simultaneously.
- **Lightweight Polling:** Always query Google Drive API with `fields="files(id, name, modifiedTime, md5Checksum)"` before downloading file contents. Skip download if `md5Checksum` matches local cache.
- **Atomic UI Updates:** Wrap DB merge operations in a single SQL transaction (`BEGIN ... COMMIT`) so partial syncs never corrupt local state.
- **Auth Resilience:** Handle OAuth 2.0 `401 Unauthorized` / expired refresh tokens gracefully by pausing sync and prompting re-authentication without losing `'PENDING'` local data.