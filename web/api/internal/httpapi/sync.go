package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"live-personal-tool/web/api/internal/database"
)

const (
	googleAuthURL   = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenURL  = "https://oauth2.googleapis.com/token"
	googleDriveURL  = "https://www.googleapis.com/drive/v3"
	googleUploadURL = "https://www.googleapis.com/upload/drive/v3"
)

var syncTables = []string{
	"profile",
	"fit_measurements",
	"activities",
	"activity_logs",
	"vehicles",
	"maintenance_categories",
	"maintenance_records",
	"maintenance_spare_parts",
	"maintenance_service_fees",
	"maintenance_images",
	"loan_sources",
	"credit_loans",
	"loan_installments",
	"loan_payments",
}

type syncRecord struct {
	Table   string         `json:"table"`
	ID      string         `json:"id"`
	Payload map[string]any `json:"payload"`
}

type syncEnvelope struct {
	ClientID   string       `json:"clientId"`
	ExportedAt string       `json:"exportedAt"`
	Records    []syncRecord `json:"records"`
}

type googleToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

type driveFile struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	MimeType     string `json:"mimeType"`
	ModifiedTime string `json:"modifiedTime"`
}

type driveFileList struct {
	Files         []driveFile `json:"files"`
	NextPageToken string      `json:"nextPageToken"`
}

func (s *Server) registerSyncRoutes(api *gin.RouterGroup) {
	api.GET("/sync/status", s.syncStatus)
	api.POST("/sync/connect", s.connectGoogleDrive)
	api.GET("/sync/callback", s.googleDriveCallback)
	api.POST("/sync/execute", s.executeSync)
	api.GET("/sync/conflicts", s.listSyncConflicts)
	api.POST("/sync/conflicts/:id/resolve", s.resolveSyncConflict)
}

func (s *Server) syncStatus(c *gin.Context) {
	pending := 0
	for _, table := range syncTables {
		var count int
		if err := s.DB.QueryRowContext(c, `SELECT COUNT(*) FROM `+table+` WHERE sync_status='PENDING'`).Scan(&count); err != nil {
			serverError(c, err)
			return
		}
		pending += count
	}
	var conflicts int
	if err := s.DB.QueryRowContext(c, `SELECT COUNT(*) FROM sync_conflicts`).Scan(&conflicts); err != nil {
		serverError(c, err)
		return
	}
	refreshToken, _, err := getSyncValue(c, s.DB, "google_refresh_token")
	if err != nil {
		serverError(c, err)
		return
	}
	lastSynced, lastSyncedExists, err := getSyncValue(c, s.DB, "last_synced_at")
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"connected":             refreshToken != "",
		"pendingCount":          pending,
		"conflictCount":         conflicts,
		"lastSyncedAt":          nullableText(lastSynced, lastSyncedExists),
		"remoteUpdateAvailable": false,
		"syncing":               false,
	})
}

func (s *Server) connectGoogleDrive(c *gin.Context) {
	if !s.googleConfigured() {
		writeError(c, http.StatusServiceUnavailable, "Google Drive OAuth is not configured")
		return
	}
	state, err := newID()
	if err != nil {
		serverError(c, err)
		return
	}
	if err := setSyncValue(c, s.DB, "google_oauth_state", state); err != nil {
		serverError(c, err)
		return
	}
	redirectURL := s.redirectURL()
	query := url.Values{
		"client_id":     {s.Config.DriveID},
		"redirect_uri":  {redirectURL},
		"response_type": {"code"},
		"scope":         {"https://www.googleapis.com/auth/drive.file"},
		"access_type":   {"offline"},
		"prompt":        {"consent"},
		"state":         {state},
	}
	c.JSON(http.StatusOK, gin.H{"authUrl": googleAuthURL + "?" + query.Encode()})
}

func (s *Server) googleDriveCallback(c *gin.Context) {
	if googleError := c.Query("error"); googleError != "" {
		writeError(c, http.StatusBadRequest, "Google authorization was not completed")
		return
	}
	state, _, err := getSyncValue(c, s.DB, "google_oauth_state")
	if err != nil {
		serverError(c, err)
		return
	}
	if state == "" || c.Query("state") != state || c.Query("code") == "" {
		writeError(c, http.StatusBadRequest, "invalid or expired OAuth state")
		return
	}
	token, err := s.exchangeGoogleCode(c.Request.Context(), c.Query("code"))
	if err != nil {
		writeError(c, http.StatusBadGateway, "Google authorization code exchange failed")
		return
	}
	if token.RefreshToken == "" {
		token.RefreshToken, _, err = getSyncValue(c, s.DB, "google_refresh_token")
		if err != nil {
			serverError(c, err)
			return
		}
	}
	if token.RefreshToken == "" {
		writeError(c, http.StatusBadGateway, "Google did not provide a refresh token; disconnect the app in Google account settings and reconnect")
		return
	}
	now := time.Now().UTC()
	if err := setSyncValue(c, s.DB, "google_access_token", token.AccessToken); err != nil {
		serverError(c, err)
		return
	}
	if err := setSyncValue(c, s.DB, "google_refresh_token", token.RefreshToken); err != nil {
		serverError(c, err)
		return
	}
	if err := setSyncValue(c, s.DB, "google_token_expires_at", now.Add(time.Duration(token.ExpiresIn)*time.Second).Format(time.RFC3339)); err != nil {
		serverError(c, err)
		return
	}
	if _, err := s.DB.ExecContext(c, `DELETE FROM sync_state WHERE key='google_oauth_state'`); err != nil {
		serverError(c, err)
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(`<!doctype html>
<html lang="en">
<head><meta charset="utf-8"><title>Google Drive connected</title></head>
<body>
<p>Google Drive connected. You can return to the application.</p>
<script>
if (window.opener && !window.opener.closed) {
  window.opener.postMessage({ type: "lpt-google-drive-connected" }, "*");
  window.close();
}
</script>
</body>
</html>`))
}

func (s *Server) executeSync(c *gin.Context) {
	if !s.googleConfigured() {
		writeError(c, http.StatusServiceUnavailable, "Google Drive OAuth is not configured")
		return
	}
	if !s.syncMu.TryLock() {
		writeError(c, http.StatusConflict, "a sync is already running")
		return
	}
	defer s.syncMu.Unlock()
	accessToken, err := s.accessToken(c.Request.Context())
	if err != nil {
		writeError(c, http.StatusUnauthorized, "Google Drive is not connected or authorization has expired")
		return
	}
	folder, err := s.ensureDriveFolder(c.Request.Context(), accessToken)
	if err != nil {
		writeError(c, http.StatusBadGateway, "could not access the Google Drive sync folder")
		return
	}
	files, err := s.listDriveFiles(c.Request.Context(), accessToken, folder.ID)
	if err != nil {
		writeError(c, http.StatusBadGateway, "could not list Google Drive sync files")
		return
	}
	for _, file := range files {
		if !strings.HasPrefix(file.Name, "data_web_") || file.Name == s.snapshotName() {
			continue
		}
		var remote syncEnvelope
		if err := s.downloadDriveJSON(c.Request.Context(), accessToken, file.ID, &remote); err != nil {
			writeError(c, http.StatusBadGateway, "could not read a Google Drive sync snapshot")
			return
		}
		if err := s.mergeRemoteRecords(c.Request.Context(), remote.Records); err != nil {
			serverError(c, err)
			return
		}
	}

	envelope, pushed, err := s.collectSnapshot(c.Request.Context(), true)
	if err != nil {
		serverError(c, err)
		return
	}
	snapshotBytes, err := json.Marshal(envelope)
	if err != nil {
		serverError(c, err)
		return
	}
	file, err := findFile(files, s.snapshotName())
	if err != nil {
		serverError(c, err)
		return
	}
	snapshotFile, err := s.upsertDriveJSON(c.Request.Context(), accessToken, folder.ID, file, s.snapshotName(), snapshotBytes)
	if err != nil {
		writeError(c, http.StatusBadGateway, "could not upload the local sync snapshot")
		return
	}
	if err := s.updateManifest(c.Request.Context(), accessToken, folder.ID, files, snapshotFile, len(envelope.Records)); err != nil {
		writeError(c, http.StatusBadGateway, "snapshot uploaded, but the sync manifest could not be updated")
		return
	}
	if err := s.markPushedRecords(c.Request.Context(), pushed); err != nil {
		serverError(c, err)
		return
	}
	if err := setSyncValue(c, s.DB, "drive_folder_id", folder.ID); err != nil {
		serverError(c, err)
		return
	}
	if err := setSyncValue(c, s.DB, "drive_snapshot_id", snapshotFile.ID); err != nil {
		serverError(c, err)
		return
	}
	if err := setSyncValue(c, s.DB, "last_synced_at", database.Timestamp()); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"syncedAt": database.Timestamp(), "recordCount": len(envelope.Records)})
}

func (s *Server) listSyncConflicts(c *gin.Context) {
	rows, err := s.DB.QueryContext(c, `SELECT conflict_id,entity_type,record_id,local_snapshot,remote_snapshot,
		remote_updated_at,detected_at FROM sync_conflicts ORDER BY detected_at DESC`)
	if err != nil {
		serverError(c, err)
		return
	}
	defer rows.Close()
	results := make([]gin.H, 0)
	for rows.Next() {
		var id, entity, recordID, localSnapshot, remoteSnapshot, remoteUpdatedAt, detectedAt string
		if err := rows.Scan(&id, &entity, &recordID, &localSnapshot, &remoteSnapshot, &remoteUpdatedAt, &detectedAt); err != nil {
			serverError(c, err)
			return
		}
		var local, remote any
		if err := json.Unmarshal([]byte(localSnapshot), &local); err != nil {
			serverError(c, err)
			return
		}
		if err := json.Unmarshal([]byte(remoteSnapshot), &remote); err != nil {
			serverError(c, err)
			return
		}
		results = append(results, gin.H{
			"id": id, "entityType": entity, "recordId": recordID, "local": local,
			"remote": remote, "remoteUpdatedAt": remoteUpdatedAt, "detectedAt": detectedAt,
		})
	}
	if err := rows.Err(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, results)
}

func (s *Server) resolveSyncConflict(c *gin.Context) {
	var input struct {
		Action  string         `json:"action"`
		Payload map[string]any `json:"payload"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	if input.Action != "accept_remote" && input.Action != "keep_local" && input.Action != "manual" {
		writeError(c, http.StatusBadRequest, "action must be accept_remote, keep_local, or manual")
		return
	}
	var table, recordID, localJSON, remoteJSON, remoteUpdated string
	err := s.DB.QueryRowContext(c, `SELECT entity_type,record_id,local_snapshot,remote_snapshot,remote_updated_at
		FROM sync_conflicts WHERE conflict_id=?`, c.Param("id")).Scan(&table, &recordID, &localJSON, &remoteJSON, &remoteUpdated)
	if err != nil {
		handleDBError(c, err)
		return
	}
	if !validSyncTable(table) {
		writeError(c, http.StatusBadRequest, "conflict references an unsupported record type")
		return
	}
	tx, err := s.DB.BeginTx(c, nil)
	if err != nil {
		serverError(c, err)
		return
	}
	defer tx.Rollback()
	switch input.Action {
	case "accept_remote":
		var remote syncRecord
		if err := json.Unmarshal([]byte(remoteJSON), &remote); err != nil {
			serverError(c, err)
			return
		}
		setMetadata(remote.Payload, remoteUpdated, remoteUpdated, "SYNCED")
		if err := upsertSyncRecord(c, tx, table, remote.Payload); err != nil {
			handleDBError(c, err)
			return
		}
	case "keep_local":
		payload, err := readRecord(c, tx, table, recordID)
		if err != nil {
			handleDBError(c, err)
			return
		}
		setMetadata(payload, database.Timestamp(), remoteUpdated, "PENDING")
		payload["last_modified_by"] = clientID(c)
		if err := upsertSyncRecord(c, tx, table, payload); err != nil {
			handleDBError(c, err)
			return
		}
	case "manual":
		payload, err := readRecord(c, tx, table, recordID)
		if err != nil {
			handleDBError(c, err)
			return
		}
		for key, value := range input.Payload {
			if key == "id" || isSyncMetadata(key) {
				continue
			}
			if _, exists := payload[key]; exists {
				payload[key] = value
			}
		}
		setMetadata(payload, database.Timestamp(), remoteUpdated, "PENDING")
		payload["last_modified_by"] = clientID(c)
		if err := upsertSyncRecord(c, tx, table, payload); err != nil {
			handleDBError(c, err)
			return
		}
	}
	if _, err := tx.ExecContext(c, `DELETE FROM sync_conflicts WHERE conflict_id=?`, c.Param("id")); err != nil {
		serverError(c, err)
		return
	}
	if err := tx.Commit(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"resolved": true})
}

func (s *Server) googleConfigured() bool {
	return s.Config.DriveID != "" && s.Config.DriveSecret != ""
}

func (s *Server) redirectURL() string {
	if s.Config.DriveRedirectURL != "" {
		return s.Config.DriveRedirectURL
	}
	return "http://" + s.Config.Addr + "/api/v1/sync/callback"
}

func (s *Server) exchangeGoogleCode(ctx context.Context, code string) (googleToken, error) {
	values := url.Values{
		"code":          {code},
		"client_id":     {s.Config.DriveID},
		"client_secret": {s.Config.DriveSecret},
		"redirect_uri":  {s.redirectURL()},
		"grant_type":    {"authorization_code"},
	}
	return requestGoogleToken(ctx, values)
}

func requestGoogleToken(ctx context.Context, values url.Values) (googleToken, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, googleTokenURL, strings.NewReader(values.Encode()))
	if err != nil {
		return googleToken{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := (&http.Client{Timeout: 30 * time.Second}).Do(request)
	if err != nil {
		return googleToken{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return googleToken{}, fmt.Errorf("Google OAuth returned HTTP %d", response.StatusCode)
	}
	var token googleToken
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&token); err != nil {
		return googleToken{}, err
	}
	if token.AccessToken == "" {
		return googleToken{}, fmt.Errorf("Google OAuth response omitted access token")
	}
	return token, nil
}

func (s *Server) accessToken(ctx context.Context) (string, error) {
	access, exists, err := getSyncValue(ctx, s.DB, "google_access_token")
	if err != nil {
		return "", err
	}
	expires, _, err := getSyncValue(ctx, s.DB, "google_token_expires_at")
	if err != nil {
		return "", err
	}
	if exists && access != "" {
		if expiration, err := time.Parse(time.RFC3339, expires); err == nil && time.Now().UTC().Add(30*time.Second).Before(expiration) {
			return access, nil
		}
	}
	refresh, exists, err := getSyncValue(ctx, s.DB, "google_refresh_token")
	if err != nil {
		return "", err
	}
	if !exists || refresh == "" {
		return "", fmt.Errorf("Google Drive is not connected")
	}
	token, err := requestGoogleToken(ctx, url.Values{
		"client_id":     {s.Config.DriveID},
		"client_secret": {s.Config.DriveSecret},
		"refresh_token": {refresh},
		"grant_type":    {"refresh_token"},
	})
	if err != nil {
		return "", err
	}
	if err := setSyncValue(ctx, s.DB, "google_access_token", token.AccessToken); err != nil {
		return "", err
	}
	if err := setSyncValue(ctx, s.DB, "google_token_expires_at",
		time.Now().UTC().Add(time.Duration(token.ExpiresIn)*time.Second).Format(time.RFC3339)); err != nil {
		return "", err
	}
	return token.AccessToken, nil
}

func (s *Server) googleRequest(ctx context.Context, method, endpoint, accessToken string, body io.Reader, contentType string) ([]byte, int, error) {
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, 0, err
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := (&http.Client{Timeout: 45 * time.Second}).Do(request)
	if err != nil {
		return nil, 0, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 128<<20))
	if err != nil {
		return nil, response.StatusCode, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return data, response.StatusCode, fmt.Errorf("Google Drive returned HTTP %d", response.StatusCode)
	}
	return data, response.StatusCode, nil
}

func (s *Server) ensureDriveFolder(ctx context.Context, token string) (driveFile, error) {
	query := url.Values{"q": {"name='AppSyncData' and mimeType='application/vnd.google-apps.folder' and trashed=false"},
		"fields": {"files(id,name,mimeType)"}}
	data, _, err := s.googleRequest(ctx, http.MethodGet, googleDriveURL+"/files?"+query.Encode(), token, nil, "")
	if err != nil {
		return driveFile{}, err
	}
	var list driveFileList
	if err := json.Unmarshal(data, &list); err != nil {
		return driveFile{}, err
	}
	if len(list.Files) > 0 {
		return list.Files[0], nil
	}
	body, _ := json.Marshal(map[string]string{"name": "AppSyncData", "mimeType": "application/vnd.google-apps.folder"})
	data, _, err = s.googleRequest(ctx, http.MethodPost, googleDriveURL+"/files?fields=id,name,mimeType", token,
		bytes.NewReader(body), "application/json")
	if err != nil {
		return driveFile{}, err
	}
	var folder driveFile
	err = json.Unmarshal(data, &folder)
	return folder, err
}

func (s *Server) listDriveFiles(ctx context.Context, token, folderID string) ([]driveFile, error) {
	files := make([]driveFile, 0)
	pageToken := ""
	for {
		query := url.Values{
			"q":        {"'" + folderID + "' in parents and trashed=false"},
			"fields":   {"nextPageToken,files(id,name,mimeType,modifiedTime)"},
			"pageSize": {"1000"},
		}
		if pageToken != "" {
			query.Set("pageToken", pageToken)
		}
		data, _, err := s.googleRequest(ctx, http.MethodGet, googleDriveURL+"/files?"+query.Encode(), token, nil, "")
		if err != nil {
			return nil, err
		}
		var page driveFileList
		if err := json.Unmarshal(data, &page); err != nil {
			return nil, err
		}
		files = append(files, page.Files...)
		pageToken = page.NextPageToken
		if pageToken == "" {
			return files, nil
		}
	}
}

func (s *Server) downloadDriveJSON(ctx context.Context, token, fileID string, target any) error {
	endpoint := googleDriveURL + "/files/" + url.PathEscape(fileID) + "?alt=media"
	data, _, err := s.googleRequest(ctx, http.MethodGet, endpoint, token, nil, "")
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode(target)
}

func (s *Server) upsertDriveJSON(ctx context.Context, token, folderID string, current driveFile, name string, payload []byte) (driveFile, error) {
	metadata := map[string]any{"name": name, "mimeType": "application/json"}
	method := http.MethodPost
	endpoint := googleUploadURL + "/files?uploadType=multipart&fields=id,name,mimeType,modifiedTime"
	if current.ID != "" {
		method = http.MethodPatch
		endpoint = googleUploadURL + "/files/" + url.PathEscape(current.ID) +
			"?uploadType=multipart&fields=id,name,mimeType,modifiedTime"
	} else {
		metadata["parents"] = []string{folderID}
	}
	metadataBytes, err := json.Marshal(metadata)
	if err != nil {
		return driveFile{}, err
	}
	const boundary = "live-personal-tool-sync-boundary"
	var body bytes.Buffer
	fmt.Fprintf(&body, "--%s\r\nContent-Type: application/json; charset=UTF-8\r\n\r\n", boundary)
	body.Write(metadataBytes)
	fmt.Fprintf(&body, "\r\n--%s\r\nContent-Type: application/json\r\n\r\n", boundary)
	body.Write(payload)
	fmt.Fprintf(&body, "\r\n--%s--", boundary)
	data, _, err := s.googleRequest(ctx, method, endpoint, token, &body, "multipart/related; boundary="+boundary)
	if err != nil {
		return driveFile{}, err
	}
	var result driveFile
	err = json.Unmarshal(data, &result)
	return result, err
}

func (s *Server) snapshotName() string {
	name := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			return r
		}
		return '_'
	}, s.Config.InstanceID)
	return "data_web_" + name + ".json"
}

func findFile(files []driveFile, name string) (driveFile, error) {
	for _, file := range files {
		if file.Name == name {
			return file, nil
		}
	}
	return driveFile{}, nil
}

func (s *Server) updateManifest(ctx context.Context, token, folderID string, files []driveFile, snapshot driveFile, count int) error {
	type clientEntry struct {
		FileID      string `json:"fileId"`
		UpdatedAt   string `json:"updatedAt"`
		RecordCount int    `json:"recordCount"`
	}
	manifest := struct {
		FormatVersion int                    `json:"formatVersion"`
		Clients       map[string]clientEntry `json:"clients"`
	}{FormatVersion: 1, Clients: make(map[string]clientEntry)}
	current, _ := findFile(files, "sync_manifest.json")
	if current.ID != "" {
		if err := s.downloadDriveJSON(ctx, token, current.ID, &manifest); err != nil {
			return err
		}
		if manifest.Clients == nil {
			manifest.Clients = make(map[string]clientEntry)
		}
	}
	manifest.Clients[s.Config.InstanceID] = clientEntry{
		FileID: snapshot.ID, UpdatedAt: database.Timestamp(), RecordCount: count,
	}
	payload, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	_, err = s.upsertDriveJSON(ctx, token, folderID, current, "sync_manifest.json", payload)
	return err
}

func (s *Server) collectSnapshot(ctx context.Context, projectPending bool) (syncEnvelope, []syncRecord, error) {
	envelope := syncEnvelope{ClientID: s.Config.InstanceID, ExportedAt: database.Timestamp()}
	pushed := make([]syncRecord, 0)
	for _, table := range syncTables {
		rows, err := s.DB.QueryContext(ctx, `SELECT * FROM `+table)
		if err != nil {
			return syncEnvelope{}, nil, fmt.Errorf("read sync table %s: %w", table, err)
		}
		columns, err := rows.Columns()
		if err != nil {
			rows.Close()
			return syncEnvelope{}, nil, err
		}
		for rows.Next() {
			values := make([]any, len(columns))
			destinations := make([]any, len(columns))
			for i := range values {
				destinations[i] = &values[i]
			}
			if err := rows.Scan(destinations...); err != nil {
				rows.Close()
				return syncEnvelope{}, nil, err
			}
			payload := make(map[string]any, len(columns))
			for i, column := range columns {
				value := values[i]
				if bytesValue, ok := value.([]byte); ok {
					value = string(bytesValue)
				}
				payload[column] = value
			}
			status, _ := payload["sync_status"].(string)
			if status == "CONFLICT" {
				continue
			}
			id, _ := payload["id"].(string)
			if id == "" {
				rows.Close()
				return syncEnvelope{}, nil, fmt.Errorf("sync row in %s has no ID", table)
			}
			record := syncRecord{Table: table, ID: id, Payload: payload}
			if projectPending && status == "PENDING" {
				record.Payload["base_updated_at"] = payload["updated_at"]
				record.Payload["sync_status"] = "SYNCED"
				pushed = append(pushed, record)
			}
			envelope.Records = append(envelope.Records, record)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return syncEnvelope{}, nil, err
		}
		if err := rows.Close(); err != nil {
			return syncEnvelope{}, nil, err
		}
	}
	return envelope, pushed, nil
}

func (s *Server) mergeRemoteRecords(ctx context.Context, records []syncRecord) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, remote := range records {
		if !validSyncTable(remote.Table) || remote.ID == "" || remote.Payload == nil {
			return fmt.Errorf("remote sync record is invalid")
		}
		if err := mergeRemoteRecord(ctx, tx, remote); err != nil {
			return fmt.Errorf("merge remote %s record %s: %w", remote.Table, remote.ID, err)
		}
	}
	return tx.Commit()
}

func mergeRemoteRecord(ctx context.Context, tx *sql.Tx, remote syncRecord) error {
	local, err := readRecord(ctx, tx, remote.Table, remote.ID)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == sql.ErrNoRows {
		setMetadata(remote.Payload, textValue(remote.Payload["updated_at"]), textValue(remote.Payload["updated_at"]), "SYNCED")
		return upsertSyncRecord(ctx, tx, remote.Table, remote.Payload)
	}
	localStatus := textValue(local["sync_status"])
	localBase := textValue(local["base_updated_at"])
	remoteUpdated := textValue(remote.Payload["updated_at"])
	if remoteUpdated == "" || remoteUpdated == localBase {
		return nil
	}
	if localStatus == "CONFLICT" {
		return nil
	}
	if localStatus == "SYNCED" {
		setMetadata(remote.Payload, remoteUpdated, remoteUpdated, "SYNCED")
		return upsertSyncRecord(ctx, tx, remote.Table, remote.Payload)
	}
	if recordsEqual(local, remote.Payload) {
		setMetadata(local, textValue(local["updated_at"]), remoteUpdated, "SYNCED")
		return upsertSyncRecord(ctx, tx, remote.Table, local)
	}
	localSnapshot, err := json.Marshal(syncRecord{Table: remote.Table, ID: remote.ID, Payload: local})
	if err != nil {
		return err
	}
	remoteSnapshot, err := json.Marshal(remote)
	if err != nil {
		return err
	}
	conflictID, err := newID()
	if err != nil {
		return err
	}
	now := database.Timestamp()
	if _, err := tx.ExecContext(ctx, `INSERT INTO sync_conflicts(conflict_id,entity_type,record_id,
		local_snapshot,remote_snapshot,remote_updated_at,detected_at)
		VALUES(?,?,?,?,?,?,?) ON CONFLICT(entity_type,record_id) DO UPDATE SET
		local_snapshot=excluded.local_snapshot,remote_snapshot=excluded.remote_snapshot,
		remote_updated_at=excluded.remote_updated_at,detected_at=excluded.detected_at`,
		conflictID, remote.Table, remote.ID, string(localSnapshot), string(remoteSnapshot), remoteUpdated, now); err != nil {
		return err
	}
	local["sync_status"] = "CONFLICT"
	return upsertSyncRecord(ctx, tx, remote.Table, local)
}

func recordsEqual(left, right map[string]any) bool {
	clean := func(source map[string]any) map[string]any {
		result := make(map[string]any, len(source))
		for key, value := range source {
			if !isSyncMetadata(key) && key != "id" {
				result[key] = value
			}
		}
		return result
	}
	leftJSON, leftErr := json.Marshal(clean(left))
	rightJSON, rightErr := json.Marshal(clean(right))
	return leftErr == nil && rightErr == nil && bytes.Equal(leftJSON, rightJSON)
}

func readRecord(ctx context.Context, tx *sql.Tx, table, id string) (map[string]any, error) {
	if !validSyncTable(table) {
		return nil, fmt.Errorf("unsupported sync table")
	}
	rows, err := tx.QueryContext(ctx, `SELECT * FROM `+table+` WHERE id=?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, sql.ErrNoRows
	}
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	values := make([]any, len(columns))
	destinations := make([]any, len(columns))
	for i := range values {
		destinations[i] = &values[i]
	}
	if err := rows.Scan(destinations...); err != nil {
		return nil, err
	}
	result := make(map[string]any, len(columns))
	for i, column := range columns {
		value := values[i]
		if bytesValue, ok := value.([]byte); ok {
			value = string(bytesValue)
		}
		result[column] = value
	}
	return result, nil
}

func upsertSyncRecord(ctx context.Context, tx *sql.Tx, table string, payload map[string]any) error {
	if !validSyncTable(table) {
		return fmt.Errorf("unsupported sync table")
	}
	columns, err := tableColumns(ctx, tx, table)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(payload))
	for name := range payload {
		if !columns[name] {
			return fmt.Errorf("unsupported %s column %s", table, name)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	if !columns["id"] || payload["id"] == nil {
		return fmt.Errorf("sync record requires an ID")
	}
	placeholders := make([]string, len(names))
	updates := make([]string, 0, len(names)-1)
	args := make([]any, len(names))
	for i, name := range names {
		placeholders[i] = "?"
		args[i] = sqliteValue(payload[name], name, table)
		if name != "id" {
			updates = append(updates, name+"=excluded."+name)
		}
	}
	statement := `INSERT INTO ` + table + `(` + strings.Join(names, ",") + `) VALUES(` +
		strings.Join(placeholders, ",") + `) ON CONFLICT(id) DO UPDATE SET ` + strings.Join(updates, ",")
	_, err = tx.ExecContext(ctx, statement, args...)
	return err
}

func tableColumns(ctx context.Context, tx *sql.Tx, table string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, columnType string
		var notNull, primaryKey int
		var defaultValue any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return nil, err
		}
		columns[name] = true
	}
	return columns, rows.Err()
}

func sqliteValue(value any, column, table string) any {
	number, ok := value.(json.Number)
	if !ok {
		return value
	}
	if isRealColumn(table, column) {
		parsed, err := number.Float64()
		if err == nil {
			return parsed
		}
	} else {
		parsed, err := number.Int64()
		if err == nil {
			return parsed
		}
		floatValue, floatErr := number.Float64()
		if floatErr == nil {
			return floatValue
		}
	}
	return value
}

func isRealColumn(table, column string) bool {
	return (table == "fit_measurements" && (column == "weight_kg" || column == "height_cm" || column == "waist_cm" || column == "neck_cm")) ||
		(table == "activity_logs" && column == "distance_km") ||
		(table == "maintenance_spare_parts" && column == "quantity") ||
		(table == "credit_loans" && column == "annual_rate_percent")
}

func validSyncTable(table string) bool {
	for _, allowed := range syncTables {
		if table == allowed {
			return true
		}
	}
	return false
}

func setMetadata(payload map[string]any, updatedAt, baseUpdatedAt, status string) {
	payload["updated_at"] = updatedAt
	if baseUpdatedAt == "" {
		payload["base_updated_at"] = nil
	} else {
		payload["base_updated_at"] = baseUpdatedAt
	}
	payload["sync_status"] = status
}

func isSyncMetadata(key string) bool {
	return key == "updated_at" || key == "base_updated_at" || key == "last_modified_by" ||
		key == "is_deleted" || key == "sync_status"
}

func textValue(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []byte:
		return string(typed)
	case json.Number:
		return typed.String()
	default:
		return ""
	}
}

func (s *Server) markPushedRecords(ctx context.Context, pushed []syncRecord) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, record := range pushed {
		updatedAt := textValue(record.Payload["updated_at"])
		if _, err := tx.ExecContext(ctx, `UPDATE `+record.Table+`
			SET sync_status='SYNCED',base_updated_at=updated_at
			WHERE id=? AND updated_at=? AND sync_status='PENDING'`, record.ID, updatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func getSyncValue(ctx context.Context, db *sql.DB, key string) (string, bool, error) {
	var value string
	err := db.QueryRowContext(ctx, `SELECT value FROM sync_state WHERE key=?`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

func setSyncValue(ctx context.Context, db *sql.DB, key, value string) error {
	_, err := db.ExecContext(ctx, `INSERT INTO sync_state(key,value,updated_at) VALUES(?,?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value,updated_at=excluded.updated_at`,
		key, value, database.Timestamp())
	return err
}

func nullableText(value string, exists bool) any {
	if !exists {
		return nil
	}
	return value
}
