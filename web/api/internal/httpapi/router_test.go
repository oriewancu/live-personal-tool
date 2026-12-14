package httpapi

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"live-personal-tool/web/api/internal/config"
	"live-personal-tool/web/api/internal/database"
)

func testRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve test source path")
	}
	root := t.TempDir()
	cfg := config.Config{
		Addr:       "127.0.0.1:0",
		Database:   filepath.Join(root, "data.sqlite"),
		Bootstrap:  filepath.Join(filepath.Dir(currentFile), "../../../database"),
		MediaDir:   filepath.Join(root, "uploads"),
		BackupDir:  filepath.Join(root, "backups"),
		InstanceID: "test-web",
	}
	if err := cfg.EnsureDirs(); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(cfg.Database, cfg.Bootstrap)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	router, err := New(cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	return router
}

func perform(router http.Handler, method, path string, body any) *httptest.ResponseRecorder {
	var content bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&content).Encode(body)
	}
	request := httptest.NewRequest(method, path, &content)
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	request.Header.Set("X-Client-ID", "test-client")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func TestCORSAllowsClientIDHeader(t *testing.T) {
	router := testRouter(t)
	request := httptest.NewRequest(http.MethodOptions, "/api/v1/sync/connect", nil)
	request.Header.Set("Origin", "http://127.0.0.1:1841")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "content-type, x-client-id")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("CORS preflight status = %d, want 204", recorder.Code)
	}
	if headers := strings.ToLower(recorder.Header().Get("Access-Control-Allow-Headers")); !strings.Contains(headers, "x-client-id") {
		t.Fatalf("CORS allowed headers = %q, want X-Client-ID", headers)
	}
}

func responseJSON(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var result map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response %s: %v", recorder.Body.String(), err)
	}
	return result
}

func TestFitTrackRequiresInitialSetupAndAcceptsInlineActivity(t *testing.T) {
	router := testRouter(t)
	future := time.Now().UTC().AddDate(0, 0, 2).Format("2006-01-02")
	if response := perform(router, http.MethodPost, "/api/v1/fit/measurements", map[string]any{
		"measuredOn": future, "kind": "progress", "weightKg": 70, "heightCm": 170,
	}); response.Code != http.StatusConflict {
		t.Fatalf("progress without setup status = %d, want 409", response.Code)
	}
	initial := perform(router, http.MethodPost, "/api/v1/fit/measurements", map[string]any{
		"measuredOn": "2026-01-01", "kind": "initial", "weightKg": 70, "heightCm": 170,
	})
	if initial.Code != http.StatusCreated {
		t.Fatalf("initial setup status = %d, body = %s", initial.Code, initial.Body.String())
	}
	duplicate := perform(router, http.MethodPost, "/api/v1/fit/measurements", map[string]any{
		"measuredOn": "2026-01-02", "kind": "initial", "weightKg": 69, "heightCm": 170,
	})
	if duplicate.Code != http.StatusConflict {
		t.Fatalf("second initial setup status = %d, want 409", duplicate.Code)
	}

	log := perform(router, http.MethodPost, "/api/v1/fit/activity-logs", map[string]any{
		"activityName": "Cycling", "performedOn": time.Now().UTC().Format("2006-01-02"), "durationMinutes": 45,
	})
	if log.Code != http.StatusCreated {
		t.Fatalf("inline activity log status = %d, body = %s", log.Code, log.Body.String())
	}
	dashboard := perform(router, http.MethodGet, "/api/v1/fit/dashboard", nil)
	if dashboard.Code != http.StatusOK {
		t.Fatalf("dashboard status = %d", dashboard.Code)
	}
	if got := responseJSON(t, dashboard)["weeklyActivityMinutes"]; got != float64(45) {
		t.Fatalf("weekly activity minutes = %v, want 45", got)
	}
}

func TestMaintenanceTargetsAndTotals(t *testing.T) {
	router := testRouter(t)
	vehicle := perform(router, http.MethodPost, "/api/v1/vehicles", map[string]any{
		"name": "Daily motorcycle", "licensePlate": "ABC-123", "vehicleType": "motorcycle",
	})
	if vehicle.Code != http.StatusCreated {
		t.Fatalf("create vehicle status = %d, body = %s", vehicle.Code, vehicle.Body.String())
	}
	vehicleID := responseJSON(t, vehicle)["id"].(string)
	category := perform(router, http.MethodPost, "/api/v1/maintenance-categories", map[string]any{
		"name": "Routine service", "periodMonths": 6, "intervalKm": 5000,
	})
	if category.Code != http.StatusCreated {
		t.Fatalf("create category status = %d, body = %s", category.Code, category.Body.String())
	}
	categoryID := responseJSON(t, category)["id"].(string)
	today := time.Now().UTC().Format("2006-01-02")
	maintenance := perform(router, http.MethodPost, "/api/v1/maintenance", map[string]any{
		"vehicleId": vehicleID, "categoryId": categoryID, "name": "Oil and filter",
		"performedOn": today, "odometerKm": 12000,
		"spareParts":  []any{map[string]any{"name": "Oil", "quantity": 2, "unitPriceIdr": 15000}},
		"serviceFees": []any{map[string]any{"name": "Labor", "priceIdr": 30000}},
	})
	if maintenance.Code != http.StatusCreated {
		t.Fatalf("create maintenance status = %d, body = %s", maintenance.Code, maintenance.Body.String())
	}
	created := responseJSON(t, maintenance)
	wantDate, err := addCalendarMonths(today, 6)
	if err != nil {
		t.Fatal(err)
	}
	if got := created["targetDate"]; got != *wantDate {
		t.Fatalf("target date = %v, want %s", got, *wantDate)
	}
	if got := created["targetOdometerKm"]; got != float64(17000) {
		t.Fatalf("target odometer = %v, want 17000", got)
	}
	records := perform(router, http.MethodGet, "/api/v1/maintenance?limit=10", nil)
	if records.Code != http.StatusOK {
		t.Fatalf("list maintenance status = %d", records.Code)
	}
	var rows []map[string]any
	if err := json.Unmarshal(records.Body.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0]["totalCostIDR"] != float64(60000) {
		t.Fatalf("maintenance totals = %+v, want one row totaling 60000", rows)
	}
}

func TestRestoreRejectsInvalidArchive(t *testing.T) {
	router := testRouter(t)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("backup", "invalid.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("not a ZIP file")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/restore", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("restore invalid archive status = %d, want 400; body = %s", recorder.Code, recorder.Body.String())
	}
}

func TestBackupAndRestoreRoundTrip(t *testing.T) {
	router := testRouter(t)
	profile := map[string]any{
		"fullName": "Original Name", "dateOfBirth": "1992-08-17",
		"address": "Old address", "email": "original@example.com",
	}
	if response := perform(router, http.MethodPut, "/api/v1/profile", profile); response.Code != http.StatusOK {
		t.Fatalf("save profile status = %d, body = %s", response.Code, response.Body.String())
	}
	backup := perform(router, http.MethodGet, "/api/v1/backup", nil)
	if backup.Code != http.StatusOK {
		t.Fatalf("download backup status = %d, body = %s", backup.Code, backup.Body.String())
	}
	archive, err := zip.NewReader(bytes.NewReader(backup.Body.Bytes()), int64(backup.Body.Len()))
	if err != nil {
		t.Fatalf("backup is not a ZIP: %v", err)
	}
	var restoreBytes bytes.Buffer
	writer := multipart.NewWriter(&restoreBytes)
	part, err := writer.CreateFormFile("backup", "backup.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(backup.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	databaseFound := false
	for _, file := range archive.File {
		if file.Name == "database.sqlite" {
			databaseFound = true
			input, err := file.Open()
			if err != nil {
				t.Fatal(err)
			}
			content, err := io.ReadAll(input)
			input.Close()
			if err != nil || len(content) == 0 {
				t.Fatalf("read backup database: %v", err)
			}
		}
	}
	if !databaseFound {
		t.Fatal("backup does not contain database.sqlite")
	}
	changed := map[string]any{"fullName": "Changed Name", "address": "New address", "email": "changed@example.com"}
	if response := perform(router, http.MethodPut, "/api/v1/profile", changed); response.Code != http.StatusOK {
		t.Fatalf("change profile status = %d, body = %s", response.Code, response.Body.String())
	}
	request := httptest.NewRequest(http.MethodPost, "/api/v1/restore", &restoreBytes)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("restore status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	restored := perform(router, http.MethodGet, "/api/v1/profile", nil)
	if restored.Code != http.StatusOK {
		t.Fatalf("get restored profile status = %d", restored.Code)
	}
	if got := responseJSON(t, restored)["fullName"]; got != "Original Name" {
		t.Fatalf("restored name = %v, want Original Name", got)
	}
}
