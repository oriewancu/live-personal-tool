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

func TestMeasurementsCanBeFilteredPaginatedUpdatedAndDeleted(t *testing.T) {
	router := testRouter(t)
	initial := perform(router, http.MethodPost, "/api/v1/fit/measurements", map[string]any{
		"measuredOn": "2026-01-01", "kind": "initial", "weightKg": 70, "heightCm": 170,
	})
	if initial.Code != http.StatusCreated {
		t.Fatalf("create initial measurement status = %d, body = %s", initial.Code, initial.Body.String())
	}
	initialID := responseJSON(t, initial)["id"].(string)

	measurements := make([]string, 0, 2)
	for _, input := range []map[string]any{
		{"measuredOn": "2026-03-02", "kind": "progress", "weightKg": 69, "heightCm": 170},
		{"measuredOn": "2026-04-03", "kind": "progress", "weightKg": 68, "heightCm": 170},
	} {
		created := perform(router, http.MethodPost, "/api/v1/fit/measurements", input)
		if created.Code != http.StatusCreated {
			t.Fatalf("create progress measurement status = %d, body = %s", created.Code, created.Body.String())
		}
		measurements = append(measurements, responseJSON(t, created)["id"].(string))
	}

	query := "/api/v1/fit/measurements?from=2026-03-01&to=2026-04-30&start=0&limit=1"
	first := perform(router, http.MethodGet, query, nil)
	if first.Code != http.StatusOK {
		t.Fatalf("first measurement page status = %d, body = %s", first.Code, first.Body.String())
	}
	firstResult := responseJSON(t, first)
	firstPage := firstResult["data"].([]any)
	if firstResult["total"] != float64(2) || len(firstPage) != 1 ||
		firstPage[0].(map[string]any)["measuredOn"] != "2026-04-03" {
		t.Fatalf("first measurement page = %+v, want one latest row and total 2", firstResult)
	}

	second := perform(router, http.MethodGet, strings.Replace(query, "start=0", "start=1", 1), nil)
	secondPage := responseJSON(t, second)["data"].([]any)
	if second.Code != http.StatusOK || len(secondPage) != 1 ||
		secondPage[0].(map[string]any)["measuredOn"] != "2026-03-02" {
		t.Fatalf("second measurement page status = %d, body = %s", second.Code, second.Body.String())
	}
	if invalid := perform(router, http.MethodGet, "/api/v1/fit/measurements?from=2026-04-30&to=2026-03-01", nil); invalid.Code != http.StatusBadRequest {
		t.Fatalf("reversed measurement date range status = %d, want 400", invalid.Code)
	}

	updated := perform(router, http.MethodPut, "/api/v1/fit/measurements/"+measurements[0], map[string]any{
		"measuredOn": "2026-03-05", "kind": "progress", "weightKg": 68.5, "heightCm": 170,
		"waistCm": 82, "notes": "Updated measurement",
	})
	if updated.Code != http.StatusNoContent {
		t.Fatalf("update measurement status = %d, body = %s", updated.Code, updated.Body.String())
	}
	filtered := perform(router, http.MethodGet, "/api/v1/fit/measurements?from=2026-03-05&to=2026-03-05&paginate=true", nil)
	filteredResult := responseJSON(t, filtered)
	filteredRows := filteredResult["data"].([]any)
	if filtered.Code != http.StatusOK || filteredResult["total"] != float64(1) || len(filteredRows) != 1 ||
		filteredRows[0].(map[string]any)["notes"] != "Updated measurement" {
		t.Fatalf("updated measurement filter response = %+v", filteredResult)
	}

	if blocked := perform(router, http.MethodDelete, "/api/v1/fit/measurements/"+initialID, nil); blocked.Code != http.StatusConflict {
		t.Fatalf("delete initial measurement with progress status = %d, want 409", blocked.Code)
	}
	deleted := perform(router, http.MethodDelete, "/api/v1/fit/measurements/"+measurements[0], nil)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete progress measurement status = %d, body = %s", deleted.Code, deleted.Body.String())
	}
	if deleted = perform(router, http.MethodDelete, "/api/v1/fit/measurements/"+measurements[0], nil); deleted.Code != http.StatusNotFound {
		t.Fatalf("repeated delete measurement status = %d, want 404", deleted.Code)
	}
}

func TestActivityLogCanBeUpdatedAndDeleted(t *testing.T) {
	router := testRouter(t)
	activity := perform(router, http.MethodPost, "/api/v1/fit/activities", map[string]any{
		"name": "Activity log test " + time.Now().UTC().Format("20060102150405.000000000"),
	})
	if activity.Code != http.StatusCreated {
		t.Fatalf("create activity status = %d, body = %s", activity.Code, activity.Body.String())
	}
	activityID := responseJSON(t, activity)["id"].(string)
	created := perform(router, http.MethodPost, "/api/v1/fit/activity-logs", map[string]any{
		"activityId": activityID, "performedOn": "2026-01-01", "durationMinutes": 30,
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create activity log status = %d, body = %s", created.Code, created.Body.String())
	}
	logID := responseJSON(t, created)["id"].(string)

	updated := perform(router, http.MethodPut, "/api/v1/fit/activity-logs/"+logID, map[string]any{
		"activityId": activityID, "performedOn": "2026-02-03", "durationMinutes": 45,
		"distanceKm": 3.5, "calories": 210, "perceivedEffort": 4, "notes": "Updated log",
	})
	if updated.Code != http.StatusNoContent {
		t.Fatalf("update activity log status = %d, body = %s", updated.Code, updated.Body.String())
	}

	logs := perform(router, http.MethodGet, "/api/v1/fit/activity-logs", nil)
	var activityLogs []map[string]any
	if err := json.Unmarshal(logs.Body.Bytes(), &activityLogs); logs.Code != http.StatusOK || err != nil {
		t.Fatalf("activity logs status = %d, body = %s, error = %v", logs.Code, logs.Body.String(), err)
	}
	var found map[string]any
	for _, activityLog := range activityLogs {
		if activityLog["id"] == logID {
			found = activityLog
			break
		}
	}
	if found == nil {
		t.Fatalf("activity log %s not found after update", logID)
	}
	if found["performedOn"] != "2026-02-03" || found["durationMinutes"] != float64(45) ||
		found["distanceKm"] != 3.5 || found["calories"] != float64(210) ||
		found["perceivedEffort"] != float64(4) || found["notes"] != "Updated log" {
		t.Fatalf("updated activity log = %+v", found)
	}

	deleted := perform(router, http.MethodDelete, "/api/v1/fit/activity-logs/"+logID, nil)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete activity log status = %d, body = %s", deleted.Code, deleted.Body.String())
	}
	logs = perform(router, http.MethodGet, "/api/v1/fit/activity-logs", nil)
	activityLogs = nil
	if err := json.Unmarshal(logs.Body.Bytes(), &activityLogs); logs.Code != http.StatusOK || err != nil {
		t.Fatalf("activity logs after delete status = %d, body = %s, error = %v", logs.Code, logs.Body.String(), err)
	}
	for _, activityLog := range activityLogs {
		if activityLog["id"] == logID {
			t.Fatalf("deleted activity log %s remains in active list", logID)
		}
	}
	if repeated := perform(router, http.MethodDelete, "/api/v1/fit/activity-logs/"+logID, nil); repeated.Code != http.StatusNotFound {
		t.Fatalf("repeated delete activity log status = %d, want 404", repeated.Code)
	}
}

func TestActivityLogsCanBeFilteredAndPaginated(t *testing.T) {
	router := testRouter(t)
	activityA := perform(router, http.MethodPost, "/api/v1/fit/activities", map[string]any{
		"name": "Walking " + time.Now().UTC().Format("20060102150405.000000000"),
	})
	if activityA.Code != http.StatusCreated {
		t.Fatalf("create first activity status = %d, body = %s", activityA.Code, activityA.Body.String())
	}
	activityAID := responseJSON(t, activityA)["id"].(string)
	activityB := perform(router, http.MethodPost, "/api/v1/fit/activities", map[string]any{
		"name": "Cycling " + time.Now().UTC().Format("20060102150405.000000000"),
	})
	if activityB.Code != http.StatusCreated {
		t.Fatalf("create second activity status = %d, body = %s", activityB.Code, activityB.Body.String())
	}
	activityBID := responseJSON(t, activityB)["id"].(string)

	for _, input := range []map[string]any{
		{"activityId": activityAID, "performedOn": "2026-03-02", "durationMinutes": 20},
		{"activityId": activityAID, "performedOn": "2026-04-03", "durationMinutes": 30},
		{"activityId": activityBID, "performedOn": "2026-04-04", "durationMinutes": 40},
	} {
		created := perform(router, http.MethodPost, "/api/v1/fit/activity-logs", input)
		if created.Code != http.StatusCreated {
			t.Fatalf("create activity log status = %d, body = %s", created.Code, created.Body.String())
		}
	}

	query := "/api/v1/fit/activity-logs?activityId=" + activityAID +
		"&from=2026-03-01&to=2026-04-30&start=0&limit=1"
	first := perform(router, http.MethodGet, query, nil)
	if first.Code != http.StatusOK {
		t.Fatalf("first activity log page status = %d, body = %s", first.Code, first.Body.String())
	}
	firstResult := responseJSON(t, first)
	if firstResult["total"] != float64(2) {
		t.Fatalf("filtered activity log total = %v, want 2", firstResult["total"])
	}
	firstPage := firstResult["data"].([]any)
	if len(firstPage) != 1 || firstPage[0].(map[string]any)["performedOn"] != "2026-04-03" {
		t.Fatalf("first activity log page = %+v, want only 2026-04-03", firstPage)
	}

	second := perform(router, http.MethodGet, strings.Replace(query, "start=0", "start=1", 1), nil)
	if second.Code != http.StatusOK {
		t.Fatalf("second activity log page status = %d, body = %s", second.Code, second.Body.String())
	}
	secondResult := responseJSON(t, second)
	secondPage := secondResult["data"].([]any)
	if secondResult["total"] != float64(2) || len(secondPage) != 1 ||
		secondPage[0].(map[string]any)["performedOn"] != "2026-03-02" {
		t.Fatalf("second activity log page = %+v, want 2026-03-02 with total 2", secondResult)
	}

	if invalid := perform(router, http.MethodGet, "/api/v1/fit/activity-logs?from=2026-04-30&to=2026-03-01", nil); invalid.Code != http.StatusBadRequest {
		t.Fatalf("reversed activity log date range status = %d, want 400", invalid.Code)
	}
}

func TestActivityMasterCRUDAndPaging(t *testing.T) {
	router := testRouter(t)
	uniqueName := "Activity " + time.Now().UTC().Format("20060102150405.000000000")
	created := perform(router, http.MethodPost, "/api/v1/fit/activities", map[string]any{"name": uniqueName})
	if created.Code != http.StatusCreated {
		t.Fatalf("create activity status = %d, body = %s", created.Code, created.Body.String())
	}
	activityID := responseJSON(t, created)["id"].(string)

	searchToken := strings.TrimPrefix(uniqueName, "Activity ")
	paged := perform(router, http.MethodGet, "/api/v1/fit/activities?name="+searchToken+"&start=0&limit=10", nil)
	if paged.Code != http.StatusOK {
		t.Fatalf("paged activities status = %d, body = %s", paged.Code, paged.Body.String())
	}
	pagedResult := responseJSON(t, paged)
	if pagedResult["total"] != float64(1) {
		t.Fatalf("paged activities total = %v, want 1", pagedResult["total"])
	}
	if data := pagedResult["data"].([]any); len(data) != 1 {
		t.Fatalf("paged activities data length = %d, want 1", len(data))
	}

	updated := perform(router, http.MethodPut, "/api/v1/fit/activities/"+activityID, map[string]any{"name": "Renamed " + searchToken})
	if updated.Code != http.StatusNoContent {
		t.Fatalf("update activity status = %d, body = %s", updated.Code, updated.Body.String())
	}

	log := perform(router, http.MethodPost, "/api/v1/fit/activity-logs", map[string]any{
		"activityId": activityID, "performedOn": "2026-01-01", "durationMinutes": 30,
	})
	if log.Code != http.StatusCreated {
		t.Fatalf("create activity log status = %d, body = %s", log.Code, log.Body.String())
	}

	if response := perform(router, http.MethodDelete, "/api/v1/fit/activities/"+activityID, nil); response.Code != http.StatusConflict {
		t.Fatalf("delete referenced activity status = %d, body = %s, want 409", response.Code, response.Body.String())
	}
	logs := perform(router, http.MethodGet, "/api/v1/fit/activity-logs", nil)
	var activityLogs []map[string]any
	if err := json.Unmarshal(logs.Body.Bytes(), &activityLogs); logs.Code != http.StatusOK || err != nil {
		t.Fatalf("activity logs after delete attempt status = %d, body = %s, error = %v", logs.Code, logs.Body.String(), err)
	}
	foundLog := false
	for _, activityLog := range activityLogs {
		if activityLog["activityName"] == "Renamed "+searchToken {
			foundLog = true
			break
		}
	}
	if !foundLog {
		t.Fatalf("activity logs = %+v, want renamed activity log retained", activityLogs)
	}

	unused := perform(router, http.MethodPost, "/api/v1/fit/activities", map[string]any{"name": "Unused " + searchToken})
	if unused.Code != http.StatusCreated {
		t.Fatalf("create unused activity status = %d, body = %s", unused.Code, unused.Body.String())
	}
	unusedID := responseJSON(t, unused)["id"].(string)
	deleted := perform(router, http.MethodDelete, "/api/v1/fit/activities/"+unusedID, nil)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete unused activity status = %d, body = %s", deleted.Code, deleted.Body.String())
	}
	listed := perform(router, http.MethodGet, "/api/v1/fit/activities", nil)
	var activities []map[string]any
	if err := json.Unmarshal(listed.Body.Bytes(), &activities); listed.Code != http.StatusOK || err != nil {
		t.Fatalf("unpaginated activities status = %d, body = %s, error = %v", listed.Code, listed.Body.String(), err)
	}
	for _, activity := range activities {
		if activity["id"] == unusedID {
			t.Fatalf("deleted activity %s remains in active list", unusedID)
		}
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

func TestMaintenanceCanBeReadUpdatedAndDeleted(t *testing.T) {
	router := testRouter(t)
	vehicle := perform(router, http.MethodPost, "/api/v1/vehicles", map[string]any{
		"name": "Edit test car", "licensePlate": "EDIT-1", "vehicleType": "car",
	})
	category := perform(router, http.MethodPost, "/api/v1/maintenance-categories", map[string]any{"name": "Edit test category"})
	if vehicle.Code != http.StatusCreated || category.Code != http.StatusCreated {
		t.Fatalf("create vehicle/category status = %d/%d", vehicle.Code, category.Code)
	}
	vehicleID := responseJSON(t, vehicle)["id"].(string)
	categoryID := responseJSON(t, category)["id"].(string)
	created := perform(router, http.MethodPost, "/api/v1/maintenance", map[string]any{
		"vehicleId": vehicleID, "categoryId": categoryID, "name": "Initial service",
		"performedOn": "2026-01-02", "odometerKm": 1000, "targetDate": "2026-07-02",
		"targetOdometerKm": 6000, "notes": "Before edit",
		"spareParts":  []any{map[string]any{"name": "Old part", "quantity": 1, "unitPriceIdr": 10000}},
		"serviceFees": []any{map[string]any{"name": "Old labor", "priceIdr": 5000}},
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create maintenance status = %d, body = %s", created.Code, created.Body.String())
	}
	maintenanceID := responseJSON(t, created)["id"].(string)

	details := perform(router, http.MethodGet, "/api/v1/maintenance/"+maintenanceID, nil)
	if details.Code != http.StatusOK {
		t.Fatalf("get maintenance status = %d, body = %s", details.Code, details.Body.String())
	}
	detail := responseJSON(t, details)
	if detail["notes"] != "Before edit" || len(detail["spareParts"].([]any)) != 1 || len(detail["serviceFees"].([]any)) != 1 {
		t.Fatalf("maintenance details = %+v, want notes and both cost lists", detail)
	}

	updated := perform(router, http.MethodPut, "/api/v1/maintenance/"+maintenanceID, map[string]any{
		"vehicleId": vehicleID, "categoryId": categoryID, "name": "Updated service",
		"performedOn": "2026-02-03", "odometerKm": 2000, "targetDate": "2026-08-03",
		"targetOdometerKm": 7000, "notes": "After edit",
		"spareParts":  []any{map[string]any{"name": "New part", "quantity": 2, "unitPriceIdr": 12000}},
		"serviceFees": []any{}, "existingImageIds": []string{},
	})
	if updated.Code != http.StatusNoContent {
		t.Fatalf("update maintenance status = %d, body = %s", updated.Code, updated.Body.String())
	}
	details = perform(router, http.MethodGet, "/api/v1/maintenance/"+maintenanceID, nil)
	detail = responseJSON(t, details)
	if detail["name"] != "Updated service" || detail["notes"] != "After edit" ||
		len(detail["spareParts"].([]any)) != 1 || len(detail["serviceFees"].([]any)) != 0 {
		t.Fatalf("updated maintenance details = %+v", detail)
	}

	deleted := perform(router, http.MethodDelete, "/api/v1/maintenance/"+maintenanceID, nil)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete maintenance status = %d, body = %s", deleted.Code, deleted.Body.String())
	}
	if missing := perform(router, http.MethodGet, "/api/v1/maintenance/"+maintenanceID, nil); missing.Code != http.StatusNotFound {
		t.Fatalf("get deleted maintenance status = %d, want 404", missing.Code)
	}
}

func TestMaintenanceListingPaginationAndMultipleFilters(t *testing.T) {
	router := testRouter(t)
	createVehicle := func(name, plate string) string {
		t.Helper()
		response := perform(router, http.MethodPost, "/api/v1/vehicles", map[string]any{
			"name": name, "licensePlate": plate, "vehicleType": "car",
		})
		if response.Code != http.StatusCreated {
			t.Fatalf("create vehicle status = %d, body = %s", response.Code, response.Body.String())
		}
		return responseJSON(t, response)["id"].(string)
	}
	createCategory := func(name string) string {
		t.Helper()
		response := perform(router, http.MethodPost, "/api/v1/maintenance-categories", map[string]any{"name": name})
		if response.Code != http.StatusCreated {
			t.Fatalf("create category status = %d, body = %s", response.Code, response.Body.String())
		}
		return responseJSON(t, response)["id"].(string)
	}
	createMaintenance := func(vehicleID, categoryID, name string) {
		t.Helper()
		response := perform(router, http.MethodPost, "/api/v1/maintenance", map[string]any{
			"vehicleId": vehicleID, "categoryId": categoryID, "name": name,
			"performedOn": time.Now().UTC().Format("2006-01-02"),
		})
		if response.Code != http.StatusCreated {
			t.Fatalf("create maintenance status = %d, body = %s", response.Code, response.Body.String())
		}
	}

	firstVehicle := createVehicle("First vehicle", "MULTI-1")
	secondVehicle := createVehicle("Second vehicle", "MULTI-2")
	firstCategory := createCategory("First category")
	secondCategory := createCategory("Second category")
	excludedCategory := createCategory("Excluded category")
	createMaintenance(firstVehicle, firstCategory, "First work")
	createMaintenance(secondVehicle, secondCategory, "Second work")
	createMaintenance(firstVehicle, excludedCategory, "Excluded work")

	response := perform(router, http.MethodGet,
		"/api/v1/maintenance?paginate=true&start=1&limit=1&vehicleId="+firstVehicle+
			"&vehicleId="+secondVehicle+"&categoryId="+firstCategory+"&categoryId="+secondCategory, nil)
	if response.Code != http.StatusOK {
		t.Fatalf("paginated maintenance status = %d, body = %s", response.Code, response.Body.String())
	}
	var page struct {
		Data  []map[string]any `json:"data"`
		Total int              `json:"total"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Data) != 1 {
		t.Fatalf("paginated maintenance = %+v, want total 2 and one row", page)
	}
	if got := page.Data[0]["categoryId"]; got != firstCategory && got != secondCategory {
		t.Fatalf("page row category = %v, want one of selected categories", got)
	}

	dashboard := perform(router, http.MethodGet,
		"/api/v1/maintenance/dashboard?period=year&vehicleId="+firstVehicle+"&vehicleId="+secondVehicle, nil)
	if dashboard.Code != http.StatusOK {
		t.Fatalf("filtered maintenance dashboard status = %d, body = %s", dashboard.Code, dashboard.Body.String())
	}
	if got := responseJSON(t, dashboard)["vehicleCount"]; got != float64(2) {
		t.Fatalf("filtered vehicle count = %v, want 2", got)
	}
}

func TestCreditLoanSimulationUsesMonthlyRate(t *testing.T) {
	router := testRouter(t)
	response := perform(router, http.MethodPost, "/api/v1/credit-loans/simulate", map[string]any{
		"principalIdr": 26_000_000, "termMonths": 24, "interestType": "flat",
		"monthlyRatePercent": 0.88, "startedOn": "2026-01-31",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("loan simulation status = %d, body = %s", response.Code, response.Body.String())
	}
	var schedule []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &schedule); err != nil {
		t.Fatal(err)
	}
	if len(schedule) != 24 {
		t.Fatalf("installment count = %d, want 24", len(schedule))
	}
	if got := schedule[0]["installmentAmount"]; got != float64(1_312_133) {
		t.Fatalf("first installment = %v, want 1312133", got)
	}
}

func TestVehicleAndCategoryMasterCRUDAndPagination(t *testing.T) {
	router := testRouter(t)
	createVehicle := func(name, plate string) string {
		t.Helper()
		response := perform(router, http.MethodPost, "/api/v1/vehicles", map[string]any{
			"name": name, "licensePlate": plate, "vehicleType": "car",
		})
		if response.Code != http.StatusCreated {
			t.Fatalf("create vehicle status = %d, body = %s", response.Code, response.Body.String())
		}
		return responseJSON(t, response)["id"].(string)
	}
	createCategory := func(name string) string {
		t.Helper()
		response := perform(router, http.MethodPost, "/api/v1/maintenance-categories", map[string]any{"name": name})
		if response.Code != http.StatusCreated {
			t.Fatalf("create category status = %d, body = %s", response.Code, response.Body.String())
		}
		return responseJSON(t, response)["id"].(string)
	}

	vehicleID := createVehicle("Daily car", "DAILY-1")
	unusedVehicleID := createVehicle("Weekend car", "WEEKEND-1")
	categoryID := createCategory("LPT unique service")
	unusedCategoryID := createCategory("Tire change")

	for _, path := range []string{
		"/api/v1/vehicles?name=DAILY&start=0&limit=1",
		"/api/v1/maintenance-categories?name=LPT%20UNIQUE&start=0&limit=1",
	} {
		response := perform(router, http.MethodGet, path, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("paginated master list %s status = %d, body = %s", path, response.Code, response.Body.String())
		}
		var result struct {
			Data  []map[string]any `json:"data"`
			Total int              `json:"total"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if len(result.Data) != 1 || result.Total != 1 {
			t.Fatalf("paginated master list %s = %+v, want one matching row", path, result)
		}
	}

	for _, path := range []string{"/api/v1/vehicles", "/api/v1/maintenance-categories"} {
		response := perform(router, http.MethodGet, path, nil)
		var result []map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &result); response.Code != http.StatusOK || err != nil {
			t.Fatalf("unpaginated master list %s status = %d, body = %s, error = %v", path, response.Code, response.Body.String(), err)
		}
	}

	updatedVehicle := perform(router, http.MethodPut, "/api/v1/vehicles/"+vehicleID, map[string]any{
		"name": "Updated daily car", "licensePlate": "DAILY-2", "vehicleType": "motorcycle", "location": "Garage",
	})
	if updatedVehicle.Code != http.StatusNoContent {
		t.Fatalf("update vehicle status = %d, body = %s", updatedVehicle.Code, updatedVehicle.Body.String())
	}
	updatedCategory := perform(router, http.MethodPut, "/api/v1/maintenance-categories/"+categoryID, map[string]any{
		"name": "Updated unique service", "periodMonths": 6, "intervalKm": nil,
	})
	if updatedCategory.Code != http.StatusNoContent {
		t.Fatalf("update category status = %d, body = %s", updatedCategory.Code, updatedCategory.Body.String())
	}

	maintenance := perform(router, http.MethodPost, "/api/v1/maintenance", map[string]any{
		"vehicleId": vehicleID, "categoryId": categoryID, "name": "Oil change",
		"performedOn": time.Now().UTC().Format("2006-01-02"),
	})
	if maintenance.Code != http.StatusCreated {
		t.Fatalf("create maintenance record status = %d, body = %s", maintenance.Code, maintenance.Body.String())
	}
	if response := perform(router, http.MethodDelete, "/api/v1/vehicles/"+vehicleID, nil); response.Code != http.StatusConflict {
		t.Fatalf("delete referenced vehicle status = %d, body = %s; want conflict", response.Code, response.Body.String())
	}
	if response := perform(router, http.MethodDelete, "/api/v1/maintenance-categories/"+categoryID, nil); response.Code != http.StatusConflict {
		t.Fatalf("delete referenced category status = %d, body = %s; want conflict", response.Code, response.Body.String())
	}
	if response := perform(router, http.MethodDelete, "/api/v1/vehicles/"+unusedVehicleID, nil); response.Code != http.StatusNoContent {
		t.Fatalf("delete unused vehicle status = %d, body = %s", response.Code, response.Body.String())
	}
	if response := perform(router, http.MethodDelete, "/api/v1/maintenance-categories/"+unusedCategoryID, nil); response.Code != http.StatusNoContent {
		t.Fatalf("delete unused category status = %d, body = %s", response.Code, response.Body.String())
	}
}

func TestCreditLoanPaymentBalanceIsOptionalAndAppliedPerInstallment(t *testing.T) {
	router := testRouter(t)
	source := perform(router, http.MethodPost, "/api/v1/loan-sources", map[string]any{"name": "Test lender"})
	if source.Code != http.StatusCreated {
		t.Fatalf("create loan source status = %d, body = %s", source.Code, source.Body.String())
	}

	sourceID := responseJSON(t, source)["id"].(string)
	loan := perform(router, http.MethodPost, "/api/v1/credit-loans", map[string]any{
		"sourceId": sourceID, "programName": "Test loan", "principalIdr": 3000,
		"termMonths": 3, "interestType": "flat", "monthlyRatePercent": 0,
		"startedOn": time.Now().UTC().Format("2006-01-02"),
	})
	if loan.Code != http.StatusCreated {
		t.Fatalf("create credit loan status = %d, body = %s", loan.Code, loan.Body.String())
	}
	loanID := responseJSON(t, loan)["id"].(string)
	scheduleResponse := perform(router, http.MethodGet, "/api/v1/credit-loans/"+loanID+"/installments", nil)
	if scheduleResponse.Code != http.StatusOK {
		t.Fatalf("get installments status = %d, body = %s", scheduleResponse.Code, scheduleResponse.Body.String())
	}
	var schedule []map[string]any
	if err := json.Unmarshal(scheduleResponse.Body.Bytes(), &schedule); err != nil {
		t.Fatal(err)
	}
	installmentID := func(index int) string { return schedule[index]["id"].(string) }
	paymentDate := time.Now().UTC().Format("2006-01-02")
	pay := func(index int, amount int64) *httptest.ResponseRecorder {
		return perform(router, http.MethodPost, "/api/v1/credit-loans/"+loanID+"/payments", map[string]any{
			"installmentId": installmentID(index), "paidOn": paymentDate,
			"amountIdr": amount,
		})
	}

	firstPayment := pay(0, 2500)
	if firstPayment.Code != http.StatusCreated {
		t.Fatalf("first payment status = %d, body = %s", firstPayment.Code, firstPayment.Body.String())
	}
	firstPaymentData := responseJSON(t, firstPayment)
	firstPaymentID := firstPaymentData["id"].(string)
	if got := firstPaymentData["availableBalanceIDR"]; got != float64(1500) {
		t.Fatalf("available balance after overpayment = %v, want 1500", got)
	}
	loanList := perform(router, http.MethodGet, "/api/v1/credit-loans", nil)
	var loans []map[string]any
	if err := json.Unmarshal(loanList.Body.Bytes(), &loans); err != nil {
		t.Fatal(err)
	}
	if got := loans[0]["remainingAmountIDR"]; got != float64(2000) {
		t.Fatalf("remaining installments after first payment = %v, want 2000", got)
	}
	if got := loans[0]["availableBalanceIDR"]; got != float64(1500) {
		t.Fatalf("loan available balance = %v, want 1500", got)
	}
	scheduleResponse = perform(router, http.MethodGet, "/api/v1/credit-loans/"+loanID+"/installments", nil)
	if err := json.Unmarshal(scheduleResponse.Body.Bytes(), &schedule); err != nil {
		t.Fatal(err)
	}
	if got := schedule[1]["paidAmount"]; got != float64(0) {
		t.Fatalf("payment excess should not auto-pay the next installment; paid = %v", got)
	}

	useBalance := func(index int, transfer int64) *httptest.ResponseRecorder {
		return perform(router, http.MethodPost, "/api/v1/credit-loans/"+loanID+"/payments", map[string]any{
			"installmentId": installmentID(index), "paidOn": paymentDate,
			"amountIdr": transfer, "useAvailableBalance": true,
		})
	}
	balanceOnlyPayment := useBalance(1, 0)
	if balanceOnlyPayment.Code != http.StatusCreated {
		t.Fatalf("balance-only payment status = %d, body = %s", balanceOnlyPayment.Code, balanceOnlyPayment.Body.String())
	}
	balanceOnlyData := responseJSON(t, balanceOnlyPayment)
	balanceOnlyPaymentID := balanceOnlyData["id"].(string)
	if got := balanceOnlyData["balanceUsedIdr"]; got != float64(1000) {
		t.Fatalf("balance used on second installment = %v, want 1000", got)
	}
	finalPayment := useBalance(2, 500)
	if finalPayment.Code != http.StatusCreated {
		t.Fatalf("final payment using remaining balance status = %d, body = %s", finalPayment.Code, finalPayment.Body.String())
	}
	finalPaymentID := responseJSON(t, finalPayment)["id"].(string)
	paymentDay, err := time.Parse("2006-01-02", paymentDate)
	if err != nil {
		t.Fatal(err)
	}
	updatePayment := func(id, paidOn string) *httptest.ResponseRecorder {
		return perform(router, http.MethodPut, "/api/v1/credit-loans/"+loanID+"/payments/"+id,
			map[string]any{"paidOn": paidOn})
	}
	earlierDate := paymentDay.AddDate(0, 0, -1).Format("2006-01-02")
	if response := updatePayment(firstPaymentID, earlierDate); response.Code != http.StatusOK {
		t.Fatalf("update payment date status = %d, body = %s", response.Code, response.Body.String())
	}
	laterDate := paymentDay.AddDate(0, 0, 1).Format("2006-01-02")
	if response := updatePayment(firstPaymentID, laterDate); response.Code != http.StatusConflict {
		t.Fatalf("move balance source after balance use status = %d, want 409", response.Code)
	}

	scheduleResponse = perform(router, http.MethodGet, "/api/v1/credit-loans/"+loanID+"/installments", nil)
	if err := json.Unmarshal(scheduleResponse.Body.Bytes(), &schedule); err != nil {
		t.Fatal(err)
	}
	wantPaid := []float64{1000, 1000, 1000}
	for i, want := range wantPaid {
		if got := schedule[i]["paidAmount"]; got != want {
			t.Fatalf("installment %d paid amount = %v, want %v", i+1, got, want)
		}
	}

	loansResponse := perform(router, http.MethodGet, "/api/v1/credit-loans", nil)
	if err := json.Unmarshal(loansResponse.Body.Bytes(), &loans); err != nil {
		t.Fatal(err)
	}
	if got := loans[0]["remainingAmountIDR"]; got != float64(0) {
		t.Fatalf("remaining installment amount = %v, want 0", got)
	}
	if got := loans[0]["shortfallIDR"]; got != float64(0) {
		t.Fatalf("overdue amount = %v, want 0 for future due dates", got)
	}
	if got := loans[0]["availableBalanceIDR"]; got != float64(0) {
		t.Fatalf("available balance after payoff = %v, want 0", got)
	}
	paymentsResponse := perform(router, http.MethodGet, "/api/v1/credit-loans/"+loanID+"/payments", nil)
	var payments []map[string]any
	if err := json.Unmarshal(paymentsResponse.Body.Bytes(), &payments); err != nil {
		t.Fatal(err)
	}
	if len(payments) != 3 {
		t.Fatalf("payment history count = %d, want 3", len(payments))
	}
	foundUpdatedDate := false
	for _, payment := range payments {
		if payment["id"] == firstPaymentID && payment["paidOn"] == earlierDate {
			foundUpdatedDate = true
		}
	}
	if !foundUpdatedDate {
		t.Fatal("updated payment date not returned in payment history")
	}
	dashboard := perform(router, http.MethodGet, "/api/v1/credit-loans/dashboard", nil)
	if got := responseJSON(t, dashboard)["totalCreditLoanIDR"]; got != float64(0) {
		t.Fatalf("outstanding principal after payoff = %v, want 0", got)
	}

	deletePayment := func(id string) *httptest.ResponseRecorder {
		return perform(router, http.MethodDelete, "/api/v1/credit-loans/"+loanID+"/payments/"+id, nil)
	}
	if response := deletePayment(firstPaymentID); response.Code != http.StatusConflict {
		t.Fatalf("delete payment with used balance status = %d, want 409", response.Code)
	}
	for _, id := range []string{finalPaymentID, balanceOnlyPaymentID, firstPaymentID} {
		if response := deletePayment(id); response.Code != http.StatusNoContent {
			t.Fatalf("delete payment %s status = %d, body = %s", id, response.Code, response.Body.String())
		}
	}
	scheduleResponse = perform(router, http.MethodGet, "/api/v1/credit-loans/"+loanID+"/installments", nil)
	if err := json.Unmarshal(scheduleResponse.Body.Bytes(), &schedule); err != nil {
		t.Fatal(err)
	}
	for i, installment := range schedule {
		if got := installment["paidAmount"]; got != float64(0) {
			t.Fatalf("paid amount after deleting payments for installment %d = %v, want 0", i+1, got)
		}
	}

	if response := perform(router, http.MethodDelete, "/api/v1/credit-loans/"+loanID, nil); response.Code != http.StatusNoContent {
		t.Fatalf("delete credit loan status = %d, body = %s", response.Code, response.Body.String())
	}
	loansResponse = perform(router, http.MethodGet, "/api/v1/credit-loans", nil)
	if err := json.Unmarshal(loansResponse.Body.Bytes(), &loans); err != nil {
		t.Fatal(err)
	}
	if len(loans) != 0 {
		t.Fatalf("credit loans after deletion = %d, want 0", len(loans))
	}
	paymentsResponse = perform(router, http.MethodGet, "/api/v1/credit-loans/"+loanID+"/payments", nil)
	if err := json.Unmarshal(paymentsResponse.Body.Bytes(), &payments); err != nil {
		t.Fatal(err)
	}
	if len(payments) != 0 {
		t.Fatalf("payment history after deleting loan = %d, want 0", len(payments))
	}
}

func TestLoanSourceCrudAndUsageRestrictions(t *testing.T) {
	router := testRouter(t)
	create := func(name string) string {
		t.Helper()
		response := perform(router, http.MethodPost, "/api/v1/loan-sources", map[string]any{
			"name": name, "active": true,
		})
		if response.Code != http.StatusCreated {
			t.Fatalf("create source status = %d, body = %s", response.Code, response.Body.String())
		}
		return responseJSON(t, response)["id"].(string)
	}

	unusedID := create("Unused lender")
	updateUnused := perform(router, http.MethodPut, "/api/v1/loan-sources/"+unusedID, map[string]any{
		"name": "Updated lender", "address": "Address", "active": false,
	})
	if updateUnused.Code != http.StatusNoContent {
		t.Fatalf("update source status = %d, body = %s", updateUnused.Code, updateUnused.Body.String())
	}
	inactiveLoans := perform(router, http.MethodPost, "/api/v1/credit-loans", map[string]any{
		"sourceId": unusedID, "programName": "Inactive source loan", "principalIdr": 3000,
		"termMonths": 3, "interestType": "flat", "monthlyRatePercent": 0,
		"startedOn": time.Now().UTC().Format("2006-01-02"),
	})
	if inactiveLoans.Code != http.StatusConflict {
		t.Fatalf("create loan with inactive source status = %d, want 409; body = %s", inactiveLoans.Code, inactiveLoans.Body.String())
	}
	activeList := perform(router, http.MethodGet, "/api/v1/loan-sources?active=true", nil)
	var activeSources []map[string]any
	if err := json.Unmarshal(activeList.Body.Bytes(), &activeSources); err != nil {
		t.Fatal(err)
	}
	if len(activeSources) != 0 {
		t.Fatalf("active source list = %v, want no inactive sources", activeSources)
	}
	deleteUnused := perform(router, http.MethodDelete, "/api/v1/loan-sources/"+unusedID, nil)
	if deleteUnused.Code != http.StatusNoContent {
		t.Fatalf("delete unused source status = %d, body = %s", deleteUnused.Code, deleteUnused.Body.String())
	}

	usedID := create("Used lender")
	loan := perform(router, http.MethodPost, "/api/v1/credit-loans", map[string]any{
		"sourceId": usedID, "programName": "Test loan", "principalIdr": 3000,
		"termMonths": 3, "interestType": "flat", "monthlyRatePercent": 0,
		"startedOn": time.Now().UTC().Format("2006-01-02"),
	})
	if loan.Code != http.StatusCreated {
		t.Fatalf("create loan status = %d, body = %s", loan.Code, loan.Body.String())
	}
	usedList := perform(router, http.MethodGet, "/api/v1/loan-sources", nil)
	var sources []map[string]any
	if err := json.Unmarshal(usedList.Body.Bytes(), &sources); err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 || sources[0]["used"] != true {
		t.Fatalf("used source listing = %v, want one source marked used", sources)
	}
	deleteUsed := perform(router, http.MethodDelete, "/api/v1/loan-sources/"+usedID, nil)
	if deleteUsed.Code != http.StatusConflict {
		t.Fatalf("delete used source status = %d, want 409; body = %s", deleteUsed.Code, deleteUsed.Body.String())
	}
	deactivateUsed := perform(router, http.MethodPut, "/api/v1/loan-sources/"+usedID, map[string]any{
		"name": "Used lender", "address": "", "active": false,
	})
	if deactivateUsed.Code != http.StatusNoContent {
		t.Fatalf("deactivate used source status = %d, body = %s", deactivateUsed.Code, deactivateUsed.Body.String())
	}
	inactiveList := perform(router, http.MethodGet, "/api/v1/loan-sources", nil)
	sources = nil
	if err := json.Unmarshal(inactiveList.Body.Bytes(), &sources); err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 || sources[0]["active"] != false || sources[0]["used"] != true {
		t.Fatalf("inactive used source listing = %v, want inactive and used", sources)
	}
}

func TestCreditLoanListPaginationAndFilters(t *testing.T) {
	router := testRouter(t)
	createSource := func(name string) string {
		t.Helper()
		response := perform(router, http.MethodPost, "/api/v1/loan-sources", map[string]any{"name": name})
		if response.Code != http.StatusCreated {
			t.Fatalf("create source status = %d, body = %s", response.Code, response.Body.String())
		}
		return responseJSON(t, response)["id"].(string)
	}
	createLoan := func(sourceID, name string) {
		t.Helper()
		response := perform(router, http.MethodPost, "/api/v1/credit-loans", map[string]any{
			"sourceId": sourceID, "programName": name, "marketer": "Agent " + name, "principalIdr": 3000,
			"termMonths": 3, "interestType": "flat", "monthlyRatePercent": 0.88,
			"startedOn": time.Now().UTC().Format("2006-01-02"),
		})
		if response.Code != http.StatusCreated {
			t.Fatalf("create loan status = %d, body = %s", response.Code, response.Body.String())
		}
	}
	sourceID := createSource("Primary lender")
	otherSourceID := createSource("Other lender")
	createLoan(sourceID, "Alpha program")
	createLoan(sourceID, "Beta program")
	createLoan(otherSourceID, "Gamma program")

	type loanPage struct {
		Data  []map[string]any `json:"data"`
		Total int              `json:"total"`
	}
	getPage := func(path string) loanPage {
		t.Helper()
		response := perform(router, http.MethodGet, "/api/v1/credit-loans?"+path, nil)
		if response.Code != http.StatusOK {
			t.Fatalf("list loans status = %d, body = %s", response.Code, response.Body.String())
		}
		var page loanPage
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}

	searchPage := getPage("start=0&limit=10&search=Alpha")
	if searchPage.Total != 1 || len(searchPage.Data) != 1 || searchPage.Data[0]["name"] != "Alpha program" {
		t.Fatalf("search result = %+v, want only Alpha program", searchPage)
	}
	if searchPage.Data[0]["marketer"] != "Agent Alpha program" ||
		searchPage.Data[0]["interestType"] != "flat" ||
		searchPage.Data[0]["monthlyRatePercent"] != 0.88 {
		t.Fatalf("loan detail fields = %+v, want marketer, flat type, and 0.88 monthly rate", searchPage.Data[0])
	}
	firstPage := getPage("start=0&limit=1&sourceId=" + sourceID)
	secondPage := getPage("start=1&limit=1&sourceId=" + sourceID)
	if firstPage.Total != 2 || secondPage.Total != 2 || len(firstPage.Data) != 1 || len(secondPage.Data) != 1 {
		t.Fatalf("source pages = (%+v, %+v), want two pages of one loan", firstPage, secondPage)
	}
	if firstPage.Data[0]["id"] == secondPage.Data[0]["id"] {
		t.Fatal("pagination returned the same loan on consecutive pages")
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
