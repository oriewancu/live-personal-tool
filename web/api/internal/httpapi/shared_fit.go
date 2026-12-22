package httpapi

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"live-personal-tool/web/api/internal/database"
)

func (s *Server) registerSharedRoutes(api *gin.RouterGroup) {
	api.GET("/profile", s.getProfile)
	api.PUT("/profile", s.updateProfile)
	api.POST("/profile/photo", s.uploadProfilePhoto)
	api.Static("/uploads", s.Config.MediaDir)
}

func (s *Server) getProfile(c *gin.Context) {
	var profile struct {
		FullName    string  `json:"fullName"`
		DateOfBirth *string `json:"dateOfBirth"`
		Address     string  `json:"address"`
		Email       string  `json:"email"`
		PhotoPath   *string `json:"photoPath"`
	}
	err := s.DB.QueryRowContext(c, `
		SELECT full_name, date_of_birth, address, email, photo_path
		FROM profile WHERE id = 'profile' AND is_deleted = 0`).Scan(
		&profile.FullName, &profile.DateOfBirth, &profile.Address, &profile.Email, &profile.PhotoPath)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusOK, gin.H{"fullName": "", "dateOfBirth": nil, "address": "", "email": "", "photoPath": nil})
			return
		}
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, profile)
}

func (s *Server) updateProfile(c *gin.Context) {
	var input struct {
		FullName    string  `json:"fullName"`
		DateOfBirth *string `json:"dateOfBirth"`
		Address     string  `json:"address"`
		Email       string  `json:"email"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	if strings.TrimSpace(input.FullName) == "" {
		writeError(c, http.StatusBadRequest, "full name is required")
		return
	}
	if input.DateOfBirth != nil && *input.DateOfBirth != "" {
		if err := validateDate(*input.DateOfBirth); err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
	}
	if _, err := s.DB.ExecContext(c, `
		INSERT INTO profile(id, full_name, date_of_birth, address, email, updated_at, last_modified_by)
		VALUES('profile', ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			full_name=excluded.full_name, date_of_birth=excluded.date_of_birth,
			address=excluded.address, email=excluded.email, updated_at=excluded.updated_at,
			last_modified_by=excluded.last_modified_by, is_deleted=0, sync_status='PENDING'`,
		strings.TrimSpace(input.FullName), nullableString(input.DateOfBirth),
		strings.TrimSpace(input.Address), strings.TrimSpace(input.Email), database.Timestamp(), clientID(c)); err != nil {
		serverError(c, err)
		return
	}
	s.getProfile(c)
}

func (s *Server) uploadProfilePhoto(c *gin.Context) {
	file, header, err := c.Request.FormFile("photo")
	if err != nil {
		writeError(c, http.StatusBadRequest, "photo file is required")
		return
	}
	defer file.Close()
	path, _, _, _, err := saveImage(s.Config.MediaDir, file, header)
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.DB.ExecContext(c, `
		INSERT INTO profile(id, full_name, address, email, photo_path, updated_at, last_modified_by)
		VALUES('profile', '', '', '', ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET photo_path=excluded.photo_path, updated_at=excluded.updated_at,
			last_modified_by=excluded.last_modified_by, sync_status='PENDING'`,
		"/api/v1/uploads/"+filepath.Base(path), database.Timestamp(), clientID(c)); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"photoPath": "/api/v1/uploads/" + filepath.Base(path)})
}

func nullableString(value *string) any {
	if value == nil || strings.TrimSpace(*value) == "" {
		return nil
	}
	return strings.TrimSpace(*value)
}

func (s *Server) registerFitRoutes(api *gin.RouterGroup) {
	fit := api.Group("/fit")
	fit.GET("/dashboard", s.fitDashboard)
	fit.GET("/measurements", s.listMeasurements)
	fit.POST("/measurements", s.createMeasurement)
	fit.PUT("/measurements/:id", s.updateMeasurement)
	fit.DELETE("/measurements/:id", s.deleteMeasurement)
	fit.GET("/chart", s.fitChart)
	fit.GET("/activities", s.listActivities)
	fit.POST("/activities", s.createActivity)
	fit.PUT("/activities/:id", s.updateActivity)
	fit.DELETE("/activities/:id", s.deleteActivity)
	fit.GET("/activity-logs", s.listActivityLogs)
	fit.POST("/activity-logs", s.createActivityLog)
	fit.PUT("/activity-logs/:id", s.updateActivityLog)
	fit.DELETE("/activity-logs/:id", s.deleteActivityLog)
}

type measurement struct {
	ID                  string   `json:"id"`
	MeasuredOn          string   `json:"measuredOn"`
	Kind                string   `json:"kind"`
	WeightKG            float64  `json:"weightKg"`
	HeightCM            float64  `json:"heightCm"`
	WaistCM             *float64 `json:"waistCm"`
	NeckCM              *float64 `json:"neckCm"`
	RestingHeartRateBPM *int     `json:"restingHeartRateBpm"`
	Notes               string   `json:"notes"`
	BMI                 float64  `json:"bmi"`
}

func (s *Server) listMeasurements(c *gin.Context) {
	start, limit, paginated, ok := masterPagination(c)
	if !ok {
		return
	}
	paginated = paginated || c.Query("paginate") == "true" || c.Query("paginate") == "1"
	fromQuery := `FROM fit_measurements WHERE is_deleted=0`
	args := make([]any, 0, 4)
	fromDate, toDate := c.Query("from"), c.Query("to")
	if fromDate != "" {
		if err := validateDate(fromDate); err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
		fromQuery += ` AND measured_on>=?`
		args = append(args, fromDate)
	}
	if toDate != "" {
		if err := validateDate(toDate); err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
		fromQuery += ` AND measured_on<=?`
		args = append(args, toDate)
	}
	if fromDate != "" && toDate != "" && fromDate > toDate {
		writeError(c, http.StatusBadRequest, "from date must not be after to date")
		return
	}
	total := 0
	if paginated {
		if err := s.DB.QueryRowContext(c, `SELECT COUNT(*) `+fromQuery, args...).Scan(&total); err != nil {
			serverError(c, err)
			return
		}
	}
	query := `SELECT id, measured_on, kind, weight_kg, height_cm, waist_cm, neck_cm,
		resting_heart_rate_bpm, notes ` + fromQuery + ` ORDER BY measured_on DESC, updated_at DESC, id DESC`
	queryArgs := append([]any(nil), args...)
	if paginated {
		query += ` LIMIT ? OFFSET ?`
		queryArgs = append(queryArgs, limit, start)
	}
	rows, err := s.DB.QueryContext(c, query, queryArgs...)
	if err != nil {
		serverError(c, err)
		return
	}
	defer rows.Close()
	results := make([]measurement, 0)
	for rows.Next() {
		var row measurement
		if err := rows.Scan(&row.ID, &row.MeasuredOn, &row.Kind, &row.WeightKG, &row.HeightCM,
			&row.WaistCM, &row.NeckCM, &row.RestingHeartRateBPM, &row.Notes); err != nil {
			serverError(c, err)
			return
		}
		row.BMI = bmi(row.WeightKG, row.HeightCM)
		results = append(results, row)
	}
	if err := rows.Err(); err != nil {
		serverError(c, err)
		return
	}
	if paginated {
		c.JSON(http.StatusOK, gin.H{"data": results, "total": total})
		return
	}
	c.JSON(http.StatusOK, results)
}

func (s *Server) createMeasurement(c *gin.Context) {
	var input struct {
		MeasuredOn          string   `json:"measuredOn"`
		Kind                string   `json:"kind"`
		WeightKG            float64  `json:"weightKg"`
		HeightCM            float64  `json:"heightCm"`
		WaistCM             *float64 `json:"waistCm"`
		NeckCM              *float64 `json:"neckCm"`
		RestingHeartRateBPM *int     `json:"restingHeartRateBpm"`
		Notes               string   `json:"notes"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	if err := validateDate(input.MeasuredOn); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if input.Kind != "initial" && input.Kind != "progress" {
		writeError(c, http.StatusBadRequest, "kind must be initial or progress")
		return
	}
	if input.WeightKG <= 0 || input.HeightCM <= 0 {
		writeError(c, http.StatusBadRequest, "weight and height must be positive")
		return
	}
	if input.Kind == "initial" {
		var count int
		if err := s.DB.QueryRowContext(c, `SELECT COUNT(*) FROM fit_measurements WHERE kind='initial' AND is_deleted=0`).Scan(&count); err != nil {
			serverError(c, err)
			return
		}
		if count > 0 {
			writeError(c, http.StatusConflict, "initial setup already exists; add a progress measurement instead")
			return
		}
	} else {
		var count int
		if err := s.DB.QueryRowContext(c, `SELECT COUNT(*) FROM fit_measurements WHERE kind='initial' AND is_deleted=0`).Scan(&count); err != nil {
			serverError(c, err)
			return
		}
		if count == 0 {
			writeError(c, http.StatusConflict, "complete the initial setup before adding progress")
			return
		}
	}
	id, err := newID()
	if err != nil {
		serverError(c, err)
		return
	}
	now := database.Timestamp()
	if _, err := s.DB.ExecContext(c, `
		INSERT INTO fit_measurements(id, measured_on, kind, weight_kg, height_cm, waist_cm,
			neck_cm, resting_heart_rate_bpm, notes, updated_at, last_modified_by)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, input.MeasuredOn, input.Kind, input.WeightKG, input.HeightCM, input.WaistCM,
		input.NeckCM, input.RestingHeartRateBPM, strings.TrimSpace(input.Notes), now, clientID(c)); err != nil {
		handleDBError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "bmi": bmi(input.WeightKG, input.HeightCM)})
}

func (s *Server) updateMeasurement(c *gin.Context) {
	var input struct {
		MeasuredOn          string   `json:"measuredOn"`
		Kind                string   `json:"kind"`
		WeightKG            float64  `json:"weightKg"`
		HeightCM            float64  `json:"heightCm"`
		WaistCM             *float64 `json:"waistCm"`
		NeckCM              *float64 `json:"neckCm"`
		RestingHeartRateBPM *int     `json:"restingHeartRateBpm"`
		Notes               string   `json:"notes"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	if err := validateDate(input.MeasuredOn); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if input.Kind != "initial" && input.Kind != "progress" {
		writeError(c, http.StatusBadRequest, "kind must be initial or progress")
		return
	}
	if input.WeightKG <= 0 || input.HeightCM <= 0 {
		writeError(c, http.StatusBadRequest, "weight and height must be positive")
		return
	}
	var existingKind string
	err := s.DB.QueryRowContext(c, `
		SELECT kind FROM fit_measurements WHERE id=? AND is_deleted=0`, c.Param("id")).Scan(&existingKind)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(c, http.StatusNotFound, "measurement not found")
		return
	}
	if err != nil {
		serverError(c, err)
		return
	}
	var initialCount int
	if err := s.DB.QueryRowContext(c, `
		SELECT COUNT(*) FROM fit_measurements
		WHERE kind='initial' AND is_deleted=0 AND id<>?`, c.Param("id")).Scan(&initialCount); err != nil {
		serverError(c, err)
		return
	}
	if input.Kind == "initial" && initialCount > 0 {
		writeError(c, http.StatusConflict, "initial setup already exists")
		return
	}
	if input.Kind == "progress" && initialCount == 0 {
		writeError(c, http.StatusConflict, "complete the initial setup before adding progress")
		return
	}
	result, err := s.DB.ExecContext(c, `
		UPDATE fit_measurements
		SET measured_on=?,kind=?,weight_kg=?,height_cm=?,waist_cm=?,neck_cm=?,
			resting_heart_rate_bpm=?,notes=?,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0`,
		input.MeasuredOn, input.Kind, input.WeightKG, input.HeightCM, input.WaistCM,
		input.NeckCM, input.RestingHeartRateBPM, strings.TrimSpace(input.Notes),
		database.Timestamp(), clientID(c), c.Param("id"))
	if err != nil {
		handleDBError(c, err)
		return
	}
	if updated, err := result.RowsAffected(); err != nil {
		serverError(c, err)
	} else if updated == 0 {
		writeError(c, http.StatusNotFound, "measurement not found")
	} else {
		c.Status(http.StatusNoContent)
	}
}

func (s *Server) deleteMeasurement(c *gin.Context) {
	result, err := s.DB.ExecContext(c, `
		UPDATE fit_measurements
		SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0
		AND (kind<>'initial' OR NOT EXISTS(
			SELECT 1 FROM fit_measurements WHERE kind='progress' AND is_deleted=0))`,
		database.Timestamp(), clientID(c), c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	if deleted, err := result.RowsAffected(); err != nil {
		serverError(c, err)
		return
	} else if deleted > 0 {
		c.Status(http.StatusNoContent)
		return
	}
	var kind string
	err = s.DB.QueryRowContext(c, `
		SELECT kind FROM fit_measurements WHERE id=? AND is_deleted=0`, c.Param("id")).Scan(&kind)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(c, http.StatusNotFound, "measurement not found")
		return
	}
	if err != nil {
		serverError(c, err)
		return
	}
	if kind == "initial" {
		writeError(c, http.StatusConflict, "initial setup cannot be deleted while progress measurements exist")
		return
	}
	writeError(c, http.StatusConflict, "measurement could not be deleted")
}

func (s *Server) fitDashboard(c *gin.Context) {
	var latest measurement
	err := s.DB.QueryRowContext(c, `
		SELECT id, measured_on, kind, weight_kg, height_cm, waist_cm, neck_cm,
			resting_heart_rate_bpm, notes
		FROM fit_measurements WHERE is_deleted=0 ORDER BY measured_on DESC, updated_at DESC LIMIT 1`).Scan(
		&latest.ID, &latest.MeasuredOn, &latest.Kind, &latest.WeightKG, &latest.HeightCM,
		&latest.WaistCM, &latest.NeckCM, &latest.RestingHeartRateBPM, &latest.Notes)
	initialized := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		serverError(c, err)
		return
	}

	now := time.Now().UTC()
	weekStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	daysSinceMonday := (int(weekStart.Weekday()) + 6) % 7
	weekStart = weekStart.AddDate(0, 0, -daysSinceMonday)
	var activityMinutes int
	if err := s.DB.QueryRowContext(c, `
		SELECT COALESCE(SUM(duration_minutes), 0) FROM activity_logs
		WHERE is_deleted=0 AND performed_on >= ? AND performed_on <= ?`,
		weekStart.Format("2006-01-02"), now.Format("2006-01-02")).Scan(&activityMinutes); err != nil {
		serverError(c, err)
		return
	}
	result := gin.H{
		"initialized":           initialized,
		"weeklyActivityMinutes": activityMinutes,
		"weeklyActivityCount":   0,
		"idealBmi":              nil,
	}
	var count int
	if err := s.DB.QueryRowContext(c, `
		SELECT COUNT(*) FROM activity_logs WHERE is_deleted=0 AND performed_on >= ? AND performed_on <= ?`,
		weekStart.Format("2006-01-02"), now.Format("2006-01-02")).Scan(&count); err != nil {
		serverError(c, err)
		return
	}
	result["weeklyActivityCount"] = count
	if initialized {
		latest.BMI = bmi(latest.WeightKG, latest.HeightCM)
		result["current"] = latest
	}
	var dob sqlNullString
	if err := s.DB.QueryRowContext(c, `SELECT date_of_birth FROM profile WHERE id='profile' AND is_deleted=0`).Scan(&dob); err != nil && !errors.Is(err, sql.ErrNoRows) {
		serverError(c, err)
		return
	}
	if dob.Valid {
		if age, err := ageOn(dob.String, now); err == nil && age >= 18 {
			minimum, maximum := idealBMIRange(age)
			result["idealBmi"] = gin.H{"minimum": minimum, "maximum": maximum, "age": age}
			if initialized {
				result["bmiOutsideIdealRange"] = latest.BMI < minimum || latest.BMI > maximum
			}
		}
	}
	c.JSON(http.StatusOK, result)
}

func (s *Server) fitChart(c *gin.Context) {
	period := c.DefaultQuery("period", "all")
	if period != "week" && period != "month" && period != "year" && period != "all" {
		writeError(c, http.StatusBadRequest, "period must be week, month, year, or all")
		return
	}
	query := `SELECT id, measured_on, weight_kg, height_cm FROM fit_measurements WHERE is_deleted=0`
	args := []any{}
	now := time.Now().UTC()
	if period != "all" {
		from := now
		switch period {
		case "week":
			from = now.AddDate(0, 0, -7)
		case "month":
			from = now.AddDate(0, -1, 0)
		case "year":
			from = now.AddDate(-1, 0, 0)
		}
		query += ` AND measured_on >= ?`
		args = append(args, from.Format("2006-01-02"))
	}
	query += ` ORDER BY measured_on ASC`
	rows, err := s.DB.QueryContext(c, query, args...)
	if err != nil {
		serverError(c, err)
		return
	}
	defer rows.Close()
	results := make([]gin.H, 0)
	for rows.Next() {
		var id, date string
		var weight, height float64
		if err := rows.Scan(&id, &date, &weight, &height); err != nil {
			serverError(c, err)
			return
		}
		results = append(results, gin.H{"id": id, "date": date, "weightKg": weight, "bmi": bmi(weight, height)})
	}
	if err := rows.Err(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, results)
}

func (s *Server) listActivities(c *gin.Context) {
	start, limit, paginated, ok := masterPagination(c)
	if !ok {
		return
	}
	query := `FROM activities WHERE is_deleted=0`
	args := make([]any, 0, 3)
	if search := strings.TrimSpace(c.Query("name")); search != "" {
		query += ` AND name LIKE ? COLLATE NOCASE`
		args = append(args, "%"+search+"%")
	}
	total := 0
	if paginated {
		if err := s.DB.QueryRowContext(c, `SELECT COUNT(*) `+query, args...).Scan(&total); err != nil {
			serverError(c, err)
			return
		}
	}
	selectQuery := `SELECT id, name ` + query + ` ORDER BY name COLLATE NOCASE`
	selectArgs := append([]any(nil), args...)
	if paginated {
		selectQuery += ` LIMIT ? OFFSET ?`
		selectArgs = append(selectArgs, limit, start)
	}
	rows, err := s.DB.QueryContext(c, selectQuery, selectArgs...)
	if err != nil {
		serverError(c, err)
		return
	}
	defer rows.Close()
	results := make([]gin.H, 0)
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			serverError(c, err)
			return
		}
		results = append(results, gin.H{"id": id, "name": name})
	}
	if err := rows.Err(); err != nil {
		serverError(c, err)
		return
	}
	if paginated {
		c.JSON(http.StatusOK, gin.H{"data": results, "total": total})
		return
	}
	c.JSON(http.StatusOK, results)
}

func (s *Server) createActivity(c *gin.Context) {
	var input struct {
		Name string `json:"name"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		writeError(c, http.StatusBadRequest, "activity name is required")
		return
	}
	id, err := newID()
	if err != nil {
		serverError(c, err)
		return
	}
	_, err = s.DB.ExecContext(c, `INSERT INTO activities(id, name, updated_at, last_modified_by) VALUES(?, ?, ?, ?)`,
		id, input.Name, database.Timestamp(), clientID(c))
	if err != nil {
		handleDBError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "name": input.Name})
}

func (s *Server) updateActivity(c *gin.Context) {
	var input struct {
		Name string `json:"name"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		writeError(c, http.StatusBadRequest, "activity name is required")
		return
	}
	result, err := s.DB.ExecContext(c, `UPDATE activities
		SET name=?,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0`,
		input.Name, database.Timestamp(), clientID(c), c.Param("id"))
	if err != nil {
		handleDBError(c, err)
		return
	}
	if updated, err := result.RowsAffected(); err != nil {
		serverError(c, err)
	} else if updated == 0 {
		writeError(c, http.StatusNotFound, "activity not found")
	} else {
		c.Status(http.StatusNoContent)
	}
}

func (s *Server) deleteActivity(c *gin.Context) {
	result, err := s.DB.ExecContext(c, `UPDATE activities
		SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0
		AND NOT EXISTS(SELECT 1 FROM activity_logs WHERE activity_id=activities.id)`,
		database.Timestamp(), clientID(c), c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	if deleted, err := result.RowsAffected(); err != nil {
		serverError(c, err)
		return
	} else if deleted > 0 {
		c.Status(http.StatusNoContent)
		return
	}
	var exists, used bool
	err = s.DB.QueryRowContext(c, `SELECT
		EXISTS(SELECT 1 FROM activities WHERE id=? AND is_deleted=0),
		EXISTS(SELECT 1 FROM activity_logs WHERE activity_id=?)`, c.Param("id"), c.Param("id")).Scan(&exists, &used)
	if err != nil {
		serverError(c, err)
		return
	}
	if !exists {
		writeError(c, http.StatusNotFound, "activity not found")
	} else if used {
		writeError(c, http.StatusConflict, "activity is referenced by activity logs and cannot be deleted")
	} else {
		writeError(c, http.StatusConflict, "activity could not be deleted")
	}
}

func (s *Server) listActivityLogs(c *gin.Context) {
	start, limit, paginated, ok := masterPagination(c)
	if !ok {
		return
	}
	fromQuery := `FROM activity_logs l JOIN activities a ON a.id=l.activity_id
		WHERE l.is_deleted=0 AND a.is_deleted=0`
	args := make([]any, 0, 3)
	if activityID := strings.TrimSpace(c.Query("activityId")); activityID != "" {
		fromQuery += ` AND l.activity_id=?`
		args = append(args, activityID)
	}
	fromDate, toDate := c.Query("from"), c.Query("to")
	if fromDate != "" {
		if err := validateDate(fromDate); err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
		fromQuery += ` AND l.performed_on>=?`
		args = append(args, fromDate)
	}
	if toDate != "" {
		if err := validateDate(toDate); err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
		fromQuery += ` AND l.performed_on<=?`
		args = append(args, toDate)
	}
	if fromDate != "" && toDate != "" && fromDate > toDate {
		writeError(c, http.StatusBadRequest, "from date must not be after to date")
		return
	}
	total := 0
	if paginated {
		if err := s.DB.QueryRowContext(c, `SELECT COUNT(*) `+fromQuery, args...).Scan(&total); err != nil {
			serverError(c, err)
			return
		}
	}
	query := `SELECT l.id, l.performed_on, a.id, a.name, l.duration_minutes, l.distance_km,
		l.calories, l.perceived_effort, l.notes ` + fromQuery +
		` ORDER BY l.performed_on DESC,l.updated_at DESC,l.id DESC`
	queryArgs := append([]any(nil), args...)
	if paginated {
		query += ` LIMIT ? OFFSET ?`
		queryArgs = append(queryArgs, limit, start)
	} else {
		query += ` LIMIT 200`
	}
	rows, err := s.DB.QueryContext(c, query, queryArgs...)
	if err != nil {
		serverError(c, err)
		return
	}
	defer rows.Close()
	results := make([]gin.H, 0)
	for rows.Next() {
		var id, date, activityID, name, notes string
		var duration int
		var distance, calories, effort sqlNullFloat64
		if err := rows.Scan(&id, &date, &activityID, &name, &duration, &distance, &calories, &effort, &notes); err != nil {
			serverError(c, err)
			return
		}
		results = append(results, gin.H{
			"id": id, "performedOn": date, "activityId": activityID, "activityName": name,
			"durationMinutes": duration, "distanceKm": optionalValue(distance),
			"calories": optionalValue(calories), "perceivedEffort": optionalValue(effort), "notes": notes,
		})
	}
	if err := rows.Err(); err != nil {
		serverError(c, err)
		return
	}
	if paginated {
		c.JSON(http.StatusOK, gin.H{"data": results, "total": total})
		return
	}
	c.JSON(http.StatusOK, results)
}

func (s *Server) createActivityLog(c *gin.Context) {
	var input struct {
		ActivityID      string   `json:"activityId"`
		ActivityName    string   `json:"activityName"`
		PerformedOn     string   `json:"performedOn"`
		DurationMinutes int      `json:"durationMinutes"`
		DistanceKM      *float64 `json:"distanceKm"`
		Calories        *int     `json:"calories"`
		PerceivedEffort *int     `json:"perceivedEffort"`
		Notes           string   `json:"notes"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	if err := validateDate(input.PerformedOn); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if input.DurationMinutes <= 0 {
		writeError(c, http.StatusBadRequest, "duration must be greater than zero")
		return
	}
	if input.PerceivedEffort != nil && (*input.PerceivedEffort < 1 || *input.PerceivedEffort > 5) {
		writeError(c, http.StatusBadRequest, "perceived effort must be between 1 and 5")
		return
	}
	if input.ActivityID == "" && strings.TrimSpace(input.ActivityName) != "" {
		id, err := createActivityInDB(c, s, input.ActivityName)
		if err != nil {
			handleDBError(c, err)
			return
		}
		input.ActivityID = id
	}
	if input.ActivityID == "" {
		writeError(c, http.StatusBadRequest, "activity is required")
		return
	}
	id, err := newID()
	if err != nil {
		serverError(c, err)
		return
	}
	_, err = s.DB.ExecContext(c, `
		INSERT INTO activity_logs(id, activity_id, performed_on, duration_minutes, distance_km,
			calories, perceived_effort, notes, updated_at, last_modified_by)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, input.ActivityID, input.PerformedOn, input.DurationMinutes, input.DistanceKM,
		input.Calories, input.PerceivedEffort, strings.TrimSpace(input.Notes), database.Timestamp(), clientID(c))
	if err != nil {
		handleDBError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) updateActivityLog(c *gin.Context) {
	var input struct {
		ActivityID      string   `json:"activityId"`
		ActivityName    string   `json:"activityName"`
		PerformedOn     string   `json:"performedOn"`
		DurationMinutes int      `json:"durationMinutes"`
		DistanceKM      *float64 `json:"distanceKm"`
		Calories        *int     `json:"calories"`
		PerceivedEffort *int     `json:"perceivedEffort"`
		Notes           string   `json:"notes"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	if err := validateDate(input.PerformedOn); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if input.DurationMinutes <= 0 {
		writeError(c, http.StatusBadRequest, "duration must be greater than zero")
		return
	}
	if input.PerceivedEffort != nil && (*input.PerceivedEffort < 1 || *input.PerceivedEffort > 5) {
		writeError(c, http.StatusBadRequest, "perceived effort must be between 1 and 5")
		return
	}
	input.ActivityID = strings.TrimSpace(input.ActivityID)
	if input.ActivityID == "" && strings.TrimSpace(input.ActivityName) != "" {
		id, err := createActivityInDB(c, s, input.ActivityName)
		if err != nil {
			handleDBError(c, err)
			return
		}
		input.ActivityID = id
	}
	if input.ActivityID == "" {
		writeError(c, http.StatusBadRequest, "activity is required")
		return
	}
	var activityExists bool
	if err := s.DB.QueryRowContext(c, `SELECT EXISTS(SELECT 1 FROM activities WHERE id=? AND is_deleted=0)`,
		input.ActivityID).Scan(&activityExists); err != nil {
		serverError(c, err)
		return
	}
	if !activityExists {
		writeError(c, http.StatusNotFound, "activity not found")
		return
	}
	result, err := s.DB.ExecContext(c, `
		UPDATE activity_logs
		SET activity_id=?,performed_on=?,duration_minutes=?,distance_km=?,calories=?,
			perceived_effort=?,notes=?,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0`,
		input.ActivityID, input.PerformedOn, input.DurationMinutes, input.DistanceKM,
		input.Calories, input.PerceivedEffort, strings.TrimSpace(input.Notes),
		database.Timestamp(), clientID(c), c.Param("id"))
	if err != nil {
		handleDBError(c, err)
		return
	}
	if updated, err := result.RowsAffected(); err != nil {
		serverError(c, err)
	} else if updated == 0 {
		writeError(c, http.StatusNotFound, "activity log not found")
	} else {
		c.Status(http.StatusNoContent)
	}
}

func (s *Server) deleteActivityLog(c *gin.Context) {
	result, err := s.DB.ExecContext(c, `
		UPDATE activity_logs
		SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0`,
		database.Timestamp(), clientID(c), c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	if deleted, err := result.RowsAffected(); err != nil {
		serverError(c, err)
		return
	} else if deleted == 0 {
		writeError(c, http.StatusNotFound, "activity log not found")
		return
	}
	c.Status(http.StatusNoContent)
}

func createActivityInDB(c *gin.Context, s *Server, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("activity name is required")
	}
	var id string
	err := s.DB.QueryRowContext(c, `SELECT id FROM activities WHERE name=? COLLATE NOCASE AND is_deleted=0`, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	id, err = newID()
	if err != nil {
		return "", err
	}
	_, err = s.DB.ExecContext(c, `INSERT INTO activities(id,name,updated_at,last_modified_by) VALUES(?,?,?,?)`,
		id, name, database.Timestamp(), clientID(c))
	return id, err
}

type sqlNullString struct {
	String string
	Valid  bool
}

func (v *sqlNullString) Scan(value any) error {
	if value == nil {
		v.String, v.Valid = "", false
		return nil
	}
	if text, ok := value.(string); ok {
		v.String, v.Valid = text, true
		return nil
	}
	return fmt.Errorf("cannot scan %T into nullable string", value)
}

type sqlNullFloat64 struct {
	Float64 float64
	Valid   bool
}

func (v *sqlNullFloat64) Scan(value any) error {
	if value == nil {
		v.Float64, v.Valid = 0, false
		return nil
	}
	switch number := value.(type) {
	case float64:
		v.Float64, v.Valid = number, true
	case int64:
		v.Float64, v.Valid = float64(number), true
	default:
		return fmt.Errorf("cannot scan %T into nullable number", value)
	}
	return nil
}

func optionalValue(value sqlNullFloat64) any {
	if !value.Valid {
		return nil
	}
	return value.Float64
}

func bmi(weightKG, heightCM float64) float64 {
	heightM := heightCM / 100
	if heightM <= 0 {
		return 0
	}
	return weightKG / (heightM * heightM)
}

func ageOn(date string, at time.Time) (int, error) {
	birth, err := time.Parse("2006-01-02", date)
	if err != nil {
		return 0, err
	}
	age := at.Year() - birth.Year()
	if at.Month() < birth.Month() || (at.Month() == birth.Month() && at.Day() < birth.Day()) {
		age--
	}
	return age, nil
}

func idealBMIRange(age int) (float64, float64) {
	switch {
	case age >= 70:
		return 21.5, 24.9
	case age >= 50:
		return 20.0, 24.9
	default:
		return 18.5, 24.9
	}
}

func fmtBMI(value float64) string {
	return fmt.Sprintf("%.1f", value)
}
