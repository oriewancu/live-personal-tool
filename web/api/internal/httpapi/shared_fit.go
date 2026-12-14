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
	fit.GET("/chart", s.fitChart)
	fit.GET("/activities", s.listActivities)
	fit.POST("/activities", s.createActivity)
	fit.GET("/activity-logs", s.listActivityLogs)
	fit.POST("/activity-logs", s.createActivityLog)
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
	rows, err := s.DB.QueryContext(c, `
		SELECT id, measured_on, kind, weight_kg, height_cm, waist_cm, neck_cm,
			resting_heart_rate_bpm, notes
		FROM fit_measurements WHERE is_deleted=0 ORDER BY measured_on DESC, updated_at DESC`)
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
	rows, err := s.DB.QueryContext(c, `SELECT id, name FROM activities WHERE is_deleted=0 ORDER BY name COLLATE NOCASE`)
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

func (s *Server) listActivityLogs(c *gin.Context) {
	rows, err := s.DB.QueryContext(c, `
		SELECT l.id, l.performed_on, a.id, a.name, l.duration_minutes, l.distance_km,
			l.calories, l.perceived_effort, l.notes
		FROM activity_logs l JOIN activities a ON a.id=l.activity_id
		WHERE l.is_deleted=0 AND a.is_deleted=0
		ORDER BY l.performed_on DESC LIMIT 200`)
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
