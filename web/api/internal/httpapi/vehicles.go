package httpapi

import (
	"database/sql"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"live-personal-tool/web/api/internal/database"
)

func (s *Server) registerVehicleRoutes(api *gin.RouterGroup) {
	api.GET("/vehicles", s.listVehicles)
	api.POST("/vehicles", s.createVehicle)
	api.PUT("/vehicles/:id", s.updateVehicle)
	api.DELETE("/vehicles/:id", s.deleteVehicle)
	api.GET("/maintenance-categories", s.listMaintenanceCategories)
	api.POST("/maintenance-categories", s.createMaintenanceCategory)
	api.PUT("/maintenance-categories/:id", s.updateMaintenanceCategory)
	api.DELETE("/maintenance-categories/:id", s.deleteMaintenanceCategory)
	api.GET("/maintenance/dashboard", s.maintenanceDashboard)
	api.GET("/maintenance", s.listMaintenance)
	api.POST("/maintenance", s.createMaintenance)
	api.GET("/maintenance/:id", s.getMaintenance)
	api.PUT("/maintenance/:id", s.updateMaintenance)
	api.DELETE("/maintenance/:id", s.deleteMaintenance)
	api.GET("/maintenance/:id/images", s.listMaintenanceImages)
	api.POST("/maintenance/:id/images", s.uploadMaintenanceImage)
}

func (s *Server) listVehicles(c *gin.Context) {
	start, limit, paginated, ok := masterPagination(c)
	if !ok {
		return
	}
	search := strings.TrimSpace(c.Query("name"))
	query := `FROM vehicles WHERE is_deleted=0`
	args := make([]any, 0, 3)
	if search != "" {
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
	selectQuery := `SELECT id, name, license_plate, vehicle_type, location ` + query + ` ORDER BY name COLLATE NOCASE`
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
		var id, name, plate, kind, location string
		if err := rows.Scan(&id, &name, &plate, &kind, &location); err != nil {
			serverError(c, err)
			return
		}
		results = append(results, gin.H{"id": id, "name": name, "licensePlate": plate, "vehicleType": kind, "location": location})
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

func (s *Server) updateVehicle(c *gin.Context) {
	var input struct {
		Name         string `json:"name"`
		LicensePlate string `json:"licensePlate"`
		VehicleType  string `json:"vehicleType"`
		Location     string `json:"location"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	input.Name, input.LicensePlate = strings.TrimSpace(input.Name), strings.TrimSpace(input.LicensePlate)
	input.VehicleType = strings.ToLower(strings.TrimSpace(input.VehicleType))
	if input.Name == "" || input.LicensePlate == "" {
		writeError(c, http.StatusBadRequest, "vehicle name and license plate are required")
		return
	}
	if input.VehicleType != "motorcycle" && input.VehicleType != "car" {
		writeError(c, http.StatusBadRequest, "vehicle type must be motorcycle or car")
		return
	}
	result, err := s.DB.ExecContext(c, `UPDATE vehicles
		SET name=?,license_plate=?,vehicle_type=?,location=?,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0`,
		input.Name, input.LicensePlate, input.VehicleType, strings.TrimSpace(input.Location),
		database.Timestamp(), clientID(c), c.Param("id"))
	if err != nil {
		handleDBError(c, err)
		return
	}
	if updated, err := result.RowsAffected(); err != nil {
		serverError(c, err)
	} else if updated == 0 {
		writeError(c, http.StatusNotFound, "vehicle not found")
	} else {
		c.Status(http.StatusNoContent)
	}
}

func (s *Server) deleteVehicle(c *gin.Context) {
	result, err := s.DB.ExecContext(c, `UPDATE vehicles
		SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0
		AND NOT EXISTS(SELECT 1 FROM maintenance_records WHERE vehicle_id=vehicles.id)`,
		database.Timestamp(), clientID(c), c.Param("id"))
	if err != nil {
		handleDBError(c, err)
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
		EXISTS(SELECT 1 FROM vehicles WHERE id=? AND is_deleted=0),
		EXISTS(SELECT 1 FROM maintenance_records WHERE vehicle_id=?)`, c.Param("id"), c.Param("id")).Scan(&exists, &used)
	if err != nil {
		serverError(c, err)
		return
	}
	if !exists {
		writeError(c, http.StatusNotFound, "vehicle not found")
	} else if used {
		writeError(c, http.StatusConflict, "vehicle is referenced by maintenance records and cannot be deleted")
	} else {
		writeError(c, http.StatusConflict, "vehicle could not be deleted")
	}
}

func (s *Server) createVehicle(c *gin.Context) {
	var input struct {
		Name         string `json:"name"`
		LicensePlate string `json:"licensePlate"`
		VehicleType  string `json:"vehicleType"`
		Location     string `json:"location"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	input.Name, input.LicensePlate = strings.TrimSpace(input.Name), strings.TrimSpace(input.LicensePlate)
	input.VehicleType = strings.ToLower(strings.TrimSpace(input.VehicleType))
	if input.Name == "" || input.LicensePlate == "" {
		writeError(c, http.StatusBadRequest, "vehicle name and license plate are required")
		return
	}
	if input.VehicleType != "motorcycle" && input.VehicleType != "car" {
		writeError(c, http.StatusBadRequest, "vehicle type must be motorcycle or car")
		return
	}
	id, err := newID()
	if err != nil {
		serverError(c, err)
		return
	}
	_, err = s.DB.ExecContext(c, `INSERT INTO vehicles(id,name,license_plate,vehicle_type,location,updated_at,last_modified_by)
		VALUES(?,?,?,?,?,?,?)`, id, input.Name, input.LicensePlate, input.VehicleType, strings.TrimSpace(input.Location),
		database.Timestamp(), clientID(c))
	if err != nil {
		handleDBError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) listMaintenanceCategories(c *gin.Context) {
	start, limit, paginated, ok := masterPagination(c)
	if !ok {
		return
	}
	search := strings.TrimSpace(c.Query("name"))
	query := `FROM maintenance_categories WHERE is_deleted=0`
	args := make([]any, 0, 3)
	if search != "" {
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
	selectQuery := `SELECT id,name,period_months,interval_km ` + query + ` ORDER BY name COLLATE NOCASE`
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
		var months, interval sql.NullInt64
		if err := rows.Scan(&id, &name, &months, &interval); err != nil {
			serverError(c, err)
			return
		}
		results = append(results, gin.H{
			"id": id, "name": name, "periodMonths": nullInt(months), "intervalKm": nullInt(interval),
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

func (s *Server) updateMaintenanceCategory(c *gin.Context) {
	var input struct {
		Name         string `json:"name"`
		PeriodMonths *int   `json:"periodMonths"`
		IntervalKM   *int64 `json:"intervalKm"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		writeError(c, http.StatusBadRequest, "category name is required")
		return
	}
	if input.PeriodMonths != nil && *input.PeriodMonths < 1 {
		writeError(c, http.StatusBadRequest, "period must be positive")
		return
	}
	if input.IntervalKM != nil && *input.IntervalKM < 1 {
		writeError(c, http.StatusBadRequest, "odometer interval must be positive")
		return
	}
	result, err := s.DB.ExecContext(c, `UPDATE maintenance_categories
		SET name=?,period_months=?,interval_km=?,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0`,
		input.Name, input.PeriodMonths, input.IntervalKM, database.Timestamp(), clientID(c), c.Param("id"))
	if err != nil {
		handleDBError(c, err)
		return
	}
	if updated, err := result.RowsAffected(); err != nil {
		serverError(c, err)
	} else if updated == 0 {
		writeError(c, http.StatusNotFound, "maintenance category not found")
	} else {
		c.Status(http.StatusNoContent)
	}
}

func (s *Server) deleteMaintenanceCategory(c *gin.Context) {
	result, err := s.DB.ExecContext(c, `UPDATE maintenance_categories
		SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0
		AND NOT EXISTS(SELECT 1 FROM maintenance_records WHERE category_id=maintenance_categories.id)`,
		database.Timestamp(), clientID(c), c.Param("id"))
	if err != nil {
		handleDBError(c, err)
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
		EXISTS(SELECT 1 FROM maintenance_categories WHERE id=? AND is_deleted=0),
		EXISTS(SELECT 1 FROM maintenance_records WHERE category_id=?)`, c.Param("id"), c.Param("id")).Scan(&exists, &used)
	if err != nil {
		serverError(c, err)
		return
	}
	if !exists {
		writeError(c, http.StatusNotFound, "maintenance category not found")
	} else if used {
		writeError(c, http.StatusConflict, "maintenance category is referenced by maintenance records and cannot be deleted")
	} else {
		writeError(c, http.StatusConflict, "maintenance category could not be deleted")
	}
}

func (s *Server) createMaintenanceCategory(c *gin.Context) {
	var input struct {
		Name         string `json:"name"`
		PeriodMonths *int   `json:"periodMonths"`
		IntervalKM   *int64 `json:"intervalKm"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		writeError(c, http.StatusBadRequest, "category name is required")
		return
	}
	if input.PeriodMonths != nil && *input.PeriodMonths < 1 {
		writeError(c, http.StatusBadRequest, "period must be positive")
		return
	}
	if input.IntervalKM != nil && *input.IntervalKM < 1 {
		writeError(c, http.StatusBadRequest, "odometer interval must be positive")
		return
	}
	id, err := newID()
	if err != nil {
		serverError(c, err)
		return
	}
	_, err = s.DB.ExecContext(c, `INSERT INTO maintenance_categories(id,name,period_months,interval_km,updated_at,last_modified_by)
		VALUES(?,?,?,?,?,?)`, id, input.Name, input.PeriodMonths, input.IntervalKM, database.Timestamp(), clientID(c))
	if err != nil {
		handleDBError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func masterPagination(c *gin.Context) (start, limit int, paginated, ok bool) {
	paginated = c.Query("start") != "" || c.Query("limit") != "" || c.Query("page") != ""
	limit = 10
	if raw := c.Query("start"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			writeError(c, http.StatusBadRequest, "start must be a non-negative integer")
			return 0, 0, paginated, false
		}
		start = value
	}
	if raw := c.Query("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			writeError(c, http.StatusBadRequest, "limit must be between 1 and 100")
			return 0, 0, paginated, false
		}
		limit = value
	}
	return start, limit, paginated, true
}

func (s *Server) maintenanceDashboard(c *gin.Context) {
	period := c.DefaultQuery("period", "month")
	if period != "month" && period != "year" {
		writeError(c, http.StatusBadRequest, "period must be month or year")
		return
	}
	now := time.Now().UTC()
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if period == "year" {
		from = time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	}
	query := `SELECT COUNT(DISTINCT v.id), COALESCE(SUM(sp.total),0)+COALESCE(SUM(sf.total),0)
		FROM vehicles v
		LEFT JOIN maintenance_records m ON m.vehicle_id=v.id AND m.is_deleted=0 AND m.performed_on>=?
		LEFT JOIN (SELECT maintenance_id, SUM(ROUND(quantity*unit_price_idr)) total
			FROM maintenance_spare_parts WHERE is_deleted=0 GROUP BY maintenance_id) sp ON sp.maintenance_id=m.id
		LEFT JOIN (SELECT maintenance_id, SUM(price_idr) total
			FROM maintenance_service_fees WHERE is_deleted=0 GROUP BY maintenance_id) sf ON sf.maintenance_id=m.id
		WHERE v.is_deleted=0`
	args := []any{from.Format("2006-01-02")}
	query, args = appendIDFilter(query, args, "v.id", c.QueryArray("vehicleId"))
	var vehicleCount int
	var expenditure int64
	if err := s.DB.QueryRowContext(c, query, args...).Scan(&vehicleCount, &expenditure); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"vehicleCount":   vehicleCount,
		"expenditureIDR": expenditure,
		"period":         period,
	})
}

func (s *Server) listMaintenance(c *gin.Context) {
	selectQuery := `SELECT m.id,m.performed_on,m.vehicle_id,v.name,v.license_plate,m.category_id,cat.name,
		m.maintenance_name,m.odometer_km,m.target_date,m.target_odometer_km,m.notes,
		COALESCE(sp.total,0)+COALESCE(sf.total,0) total_idr`
	fromQuery := `FROM maintenance_records m
		JOIN vehicles v ON v.id=m.vehicle_id AND v.is_deleted=0
		JOIN maintenance_categories cat ON cat.id=m.category_id AND cat.is_deleted=0
		LEFT JOIN (SELECT maintenance_id,SUM(ROUND(quantity*unit_price_idr)) total FROM maintenance_spare_parts WHERE is_deleted=0 GROUP BY maintenance_id) sp ON sp.maintenance_id=m.id
		LEFT JOIN (SELECT maintenance_id,SUM(price_idr) total FROM maintenance_service_fees WHERE is_deleted=0 GROUP BY maintenance_id) sf ON sf.maintenance_id=m.id
		WHERE m.is_deleted=0`
	args := make([]any, 0)
	if search := strings.TrimSpace(c.Query("search")); search != "" {
		fromQuery += ` AND m.maintenance_name LIKE ?`
		args = append(args, "%"+search+"%")
	}
	fromQuery, args = appendIDFilter(fromQuery, args, "m.vehicle_id", c.QueryArray("vehicleId"))
	fromQuery, args = appendIDFilter(fromQuery, args, "m.category_id", c.QueryArray("categoryId"))
	if date := c.Query("from"); date != "" {
		if err := validateDate(date); err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
		fromQuery += ` AND m.performed_on>=?`
		args = append(args, date)
	}
	if date := c.Query("to"); date != "" {
		if err := validateDate(date); err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
		fromQuery += ` AND m.performed_on<=?`
		args = append(args, date)
	}
	if from, to := c.Query("from"), c.Query("to"); from != "" && to != "" && from > to {
		writeError(c, http.StatusBadRequest, "from date must not be after to date")
		return
	}
	limit := 10
	if raw := c.Query("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 500 {
			writeError(c, http.StatusBadRequest, "limit must be between 1 and 500")
			return
		}
		limit = value
	}
	paginated := c.Query("paginate") == "true" || c.Query("paginate") == "1"
	start := 0
	if paginated {
		if raw := c.Query("start"); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil || value < 0 {
				writeError(c, http.StatusBadRequest, "start must be a non-negative integer")
				return
			}
			start = value
		}
	}
	total := 0
	if paginated {
		if err := s.DB.QueryRowContext(c, `SELECT COUNT(*) `+fromQuery, args...).Scan(&total); err != nil {
			serverError(c, err)
			return
		}
	}
	query := selectQuery + ` ` + fromQuery + ` ORDER BY m.performed_on DESC,m.updated_at DESC LIMIT ?`
	args = append(args, limit)
	if paginated {
		query += ` OFFSET ?`
		args = append(args, start)
	}
	rows, err := s.DB.QueryContext(c, query, args...)
	if err != nil {
		serverError(c, err)
		return
	}
	defer rows.Close()
	results := make([]gin.H, 0)
	for rows.Next() {
		var id, performedOn, vehicleID, vehicleName, plate, categoryID, categoryName, name, notes string
		var odometer, targetOdometer sql.NullInt64
		var targetDate sql.NullString
		var total int64
		if err := rows.Scan(&id, &performedOn, &vehicleID, &vehicleName, &plate, &categoryID, &categoryName,
			&name, &odometer, &targetDate, &targetOdometer, &notes, &total); err != nil {
			serverError(c, err)
			return
		}
		results = append(results, gin.H{
			"id": id, "performedOn": performedOn, "vehicleId": vehicleID, "vehicleName": vehicleName,
			"licensePlate": plate, "categoryId": categoryID, "categoryName": categoryName, "name": name,
			"odometerKm": nullInt(odometer), "targetDate": nullString(targetDate),
			"targetOdometerKm": nullInt(targetOdometer), "notes": notes, "totalCostIDR": total,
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

func (s *Server) getMaintenance(c *gin.Context) {
	var id, performedOn, vehicleID, categoryID, name, notes string
	var odometer, targetOdometer sql.NullInt64
	var targetDate sql.NullString
	err := s.DB.QueryRowContext(c, `SELECT id,vehicle_id,category_id,maintenance_name,performed_on,
		odometer_km,target_date,target_odometer_km,notes
		FROM maintenance_records WHERE id=? AND is_deleted=0`, c.Param("id")).Scan(
		&id, &vehicleID, &categoryID, &name, &performedOn, &odometer, &targetDate, &targetOdometer, &notes)
	if err != nil {
		if err == sql.ErrNoRows {
			writeError(c, http.StatusNotFound, "maintenance record not found")
		} else {
			serverError(c, err)
		}
		return
	}

	spareParts, err := s.maintenanceCostLines(c, id, true)
	if err != nil {
		serverError(c, err)
		return
	}
	serviceFees, err := s.maintenanceCostLines(c, id, false)
	if err != nil {
		serverError(c, err)
		return
	}
	images, err := s.maintenanceImageRows(c, id)
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id": id, "vehicleId": vehicleID, "categoryId": categoryID, "name": name,
		"performedOn": performedOn, "odometerKm": nullInt(odometer), "targetDate": nullString(targetDate),
		"targetOdometerKm": nullInt(targetOdometer), "notes": notes,
		"spareParts": spareParts, "serviceFees": serviceFees, "images": images,
	})
}

func appendIDFilter(query string, args []any, column string, ids []string) (string, []any) {
	filteredIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		if id = strings.TrimSpace(id); id != "" {
			filteredIDs = append(filteredIDs, id)
		}
	}
	if len(filteredIDs) == 0 {
		return query, args
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(filteredIDs)), ",")
	query += ` AND ` + column + ` IN (` + placeholders + `)`
	for _, id := range filteredIDs {
		args = append(args, id)
	}
	return query, args
}

type costLineInput struct {
	Name         string  `json:"name"`
	Quantity     float64 `json:"quantity"`
	UnitPriceIDR int64   `json:"unitPriceIdr"`
	PriceIDR     int64   `json:"priceIdr"`
}

func (s *Server) createMaintenance(c *gin.Context) {
	var input struct {
		VehicleID        string          `json:"vehicleId"`
		CategoryID       string          `json:"categoryId"`
		Name             string          `json:"name"`
		PerformedOn      string          `json:"performedOn"`
		OdometerKM       *int64          `json:"odometerKm"`
		TargetDate       *string         `json:"targetDate"`
		TargetOdometerKM *int64          `json:"targetOdometerKm"`
		Notes            string          `json:"notes"`
		SpareParts       []costLineInput `json:"spareParts"`
		ServiceFees      []costLineInput `json:"serviceFees"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || input.VehicleID == "" || input.CategoryID == "" {
		writeError(c, http.StatusBadRequest, "vehicle, category, and maintenance name are required")
		return
	}
	if err := validateDate(input.PerformedOn); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if input.OdometerKM != nil && *input.OdometerKM < 0 {
		writeError(c, http.StatusBadRequest, "odometer cannot be negative")
		return
	}
	id, err := newID()
	if err != nil {
		serverError(c, err)
		return
	}
	tx, err := s.DB.BeginTx(c, nil)
	if err != nil {
		serverError(c, err)
		return
	}
	defer tx.Rollback()

	var periodMonths, intervalKM sql.NullInt64
	if err := tx.QueryRowContext(c, `SELECT period_months,interval_km FROM maintenance_categories
		WHERE id=? AND is_deleted=0`, input.CategoryID).Scan(&periodMonths, &intervalKM); err != nil {
		handleDBError(c, err)
		return
	}
	var targetDate any
	var targetDateString string
	if input.TargetDate != nil && strings.TrimSpace(*input.TargetDate) != "" {
		targetDateString = strings.TrimSpace(*input.TargetDate)
		targetDate = targetDateString
	} else if periodMonths.Valid {
		value, err := addCalendarMonths(input.PerformedOn, int(periodMonths.Int64))
		if err != nil {
			writeError(c, http.StatusBadRequest, err.Error())
			return
		}
		targetDateString = *value
		targetDate = targetDateString
	}
	if targetDateString != "" {
		if err := validateDate(targetDateString); err != nil {
			writeError(c, http.StatusBadRequest, "target date: "+err.Error())
			return
		}
	}
	targetOdometer := input.TargetOdometerKM
	if targetOdometer == nil && intervalKM.Valid && input.OdometerKM != nil {
		value := *input.OdometerKM + intervalKM.Int64
		targetOdometer = &value
	}
	for _, line := range input.SpareParts {
		if strings.TrimSpace(line.Name) == "" || line.Quantity <= 0 || line.UnitPriceIDR < 0 {
			writeError(c, http.StatusBadRequest, "each spare part needs a name, positive quantity, and non-negative unit price")
			return
		}
	}
	for _, line := range input.ServiceFees {
		if strings.TrimSpace(line.Name) == "" || line.PriceIDR < 0 {
			writeError(c, http.StatusBadRequest, "each service fee needs a name and non-negative price")
			return
		}
	}
	now := database.Timestamp()
	if _, err := tx.ExecContext(c, `INSERT INTO maintenance_records(id,vehicle_id,category_id,maintenance_name,
		performed_on,odometer_km,target_date,target_odometer_km,notes,updated_at,last_modified_by)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`, id, input.VehicleID, input.CategoryID, input.Name, input.PerformedOn,
		input.OdometerKM, targetDate, targetOdometer, strings.TrimSpace(input.Notes), now, clientID(c)); err != nil {
		handleDBError(c, err)
		return
	}
	for _, line := range input.SpareParts {
		lineID, err := newID()
		if err != nil {
			serverError(c, err)
			return
		}
		if _, err := tx.ExecContext(c, `INSERT INTO maintenance_spare_parts(id,maintenance_id,name,quantity,
			unit_price_idr,updated_at,last_modified_by) VALUES(?,?,?,?,?,?,?)`,
			lineID, id, strings.TrimSpace(line.Name), line.Quantity, line.UnitPriceIDR, now, clientID(c)); err != nil {
			serverError(c, err)
			return
		}
	}
	for _, line := range input.ServiceFees {
		lineID, err := newID()
		if err != nil {
			serverError(c, err)
			return
		}
		if _, err := tx.ExecContext(c, `INSERT INTO maintenance_service_fees(id,maintenance_id,name,price_idr,
			updated_at,last_modified_by) VALUES(?,?,?,?,?,?)`,
			lineID, id, strings.TrimSpace(line.Name), line.PriceIDR, now, clientID(c)); err != nil {
			serverError(c, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "targetDate": targetDate, "targetOdometerKm": targetOdometer})
}

func (s *Server) updateMaintenance(c *gin.Context) {
	var input struct {
		VehicleID        string          `json:"vehicleId"`
		CategoryID       string          `json:"categoryId"`
		Name             string          `json:"name"`
		PerformedOn      string          `json:"performedOn"`
		OdometerKM       *int64          `json:"odometerKm"`
		TargetDate       *string         `json:"targetDate"`
		TargetOdometerKM *int64          `json:"targetOdometerKm"`
		Notes            string          `json:"notes"`
		SpareParts       []costLineInput `json:"spareParts"`
		ServiceFees      []costLineInput `json:"serviceFees"`
		ExistingImageIDs []string        `json:"existingImageIds"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || input.VehicleID == "" || input.CategoryID == "" {
		writeError(c, http.StatusBadRequest, "vehicle, category, and maintenance name are required")
		return
	}
	if err := validateDate(input.PerformedOn); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if input.OdometerKM != nil && *input.OdometerKM < 0 {
		writeError(c, http.StatusBadRequest, "odometer cannot be negative")
		return
	}
	if input.TargetOdometerKM != nil && *input.TargetOdometerKM < 0 {
		writeError(c, http.StatusBadRequest, "target odometer cannot be negative")
		return
	}
	var targetDate any
	if input.TargetDate != nil && strings.TrimSpace(*input.TargetDate) != "" {
		value := strings.TrimSpace(*input.TargetDate)
		if err := validateDate(value); err != nil {
			writeError(c, http.StatusBadRequest, "target date: "+err.Error())
			return
		}
		targetDate = value
	}
	for _, line := range input.SpareParts {
		if strings.TrimSpace(line.Name) == "" || line.Quantity <= 0 || line.UnitPriceIDR < 0 {
			writeError(c, http.StatusBadRequest, "each spare part needs a name, positive quantity, and non-negative unit price")
			return
		}
	}
	for _, line := range input.ServiceFees {
		if strings.TrimSpace(line.Name) == "" || line.PriceIDR < 0 {
			writeError(c, http.StatusBadRequest, "each service fee needs a name and non-negative price")
			return
		}
	}

	tx, err := s.DB.BeginTx(c, nil)
	if err != nil {
		serverError(c, err)
		return
	}
	defer tx.Rollback()
	now := database.Timestamp()
	result, err := tx.ExecContext(c, `UPDATE maintenance_records
		SET vehicle_id=?,category_id=?,maintenance_name=?,performed_on=?,odometer_km=?,target_date=?,
		target_odometer_km=?,notes=?,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0`,
		input.VehicleID, input.CategoryID, input.Name, input.PerformedOn, input.OdometerKM,
		targetDate, input.TargetOdometerKM, strings.TrimSpace(input.Notes), now, clientID(c), c.Param("id"))
	if err != nil {
		handleDBError(c, err)
		return
	}
	updated, err := result.RowsAffected()
	if err != nil {
		serverError(c, err)
		return
	}
	if updated == 0 {
		writeError(c, http.StatusNotFound, "maintenance record not found")
		return
	}

	for _, table := range []string{"maintenance_spare_parts", "maintenance_service_fees"} {
		if _, err := tx.ExecContext(c, `UPDATE `+table+`
			SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
			WHERE maintenance_id=? AND is_deleted=0`, now, clientID(c), c.Param("id")); err != nil {
			serverError(c, err)
			return
		}
	}
	imageDeleteQuery := `UPDATE maintenance_images
		SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE maintenance_id=? AND is_deleted=0`
	imageDeleteArgs := []any{now, clientID(c), c.Param("id")}
	if len(input.ExistingImageIDs) > 0 {
		imageDeleteQuery += ` AND id NOT IN (` + strings.TrimSuffix(strings.Repeat("?,", len(input.ExistingImageIDs)), ",") + `)`
		for _, id := range input.ExistingImageIDs {
			imageDeleteArgs = append(imageDeleteArgs, id)
		}
	}
	if _, err := tx.ExecContext(c, imageDeleteQuery, imageDeleteArgs...); err != nil {
		serverError(c, err)
		return
	}
	for _, line := range input.SpareParts {
		lineID, err := newID()
		if err != nil {
			serverError(c, err)
			return
		}
		if _, err := tx.ExecContext(c, `INSERT INTO maintenance_spare_parts(id,maintenance_id,name,quantity,
			unit_price_idr,updated_at,last_modified_by) VALUES(?,?,?,?,?,?,?)`,
			lineID, c.Param("id"), strings.TrimSpace(line.Name), line.Quantity, line.UnitPriceIDR, now, clientID(c)); err != nil {
			serverError(c, err)
			return
		}
	}
	for _, line := range input.ServiceFees {
		lineID, err := newID()
		if err != nil {
			serverError(c, err)
			return
		}
		if _, err := tx.ExecContext(c, `INSERT INTO maintenance_service_fees(id,maintenance_id,name,price_idr,
			updated_at,last_modified_by) VALUES(?,?,?,?,?,?)`,
			lineID, c.Param("id"), strings.TrimSpace(line.Name), line.PriceIDR, now, clientID(c)); err != nil {
			serverError(c, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		serverError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) deleteMaintenance(c *gin.Context) {
	tx, err := s.DB.BeginTx(c, nil)
	if err != nil {
		serverError(c, err)
		return
	}
	defer tx.Rollback()
	now := database.Timestamp()
	result, err := tx.ExecContext(c, `UPDATE maintenance_records
		SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0`, now, clientID(c), c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		serverError(c, err)
		return
	}
	if deleted == 0 {
		writeError(c, http.StatusNotFound, "maintenance record not found")
		return
	}
	for _, table := range []string{"maintenance_spare_parts", "maintenance_service_fees", "maintenance_images"} {
		if _, err := tx.ExecContext(c, `UPDATE `+table+`
			SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
			WHERE maintenance_id=? AND is_deleted=0`, now, clientID(c), c.Param("id")); err != nil {
			serverError(c, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		serverError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) uploadMaintenanceImage(c *gin.Context) {
	var exists int
	if err := s.DB.QueryRowContext(c, `SELECT COUNT(*) FROM maintenance_records WHERE id=? AND is_deleted=0`, c.Param("id")).Scan(&exists); err != nil {
		serverError(c, err)
		return
	}
	if exists == 0 {
		writeError(c, http.StatusNotFound, "maintenance record not found")
		return
	}
	file, header, err := c.Request.FormFile("image")
	if err != nil {
		writeError(c, http.StatusBadRequest, "image file is required")
		return
	}
	defer file.Close()
	path, mimeType, size, hash, err := saveImage(s.Config.MediaDir, file, header)
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	id, err := newID()
	if err != nil {
		serverError(c, err)
		return
	}
	_, err = s.DB.ExecContext(c, `INSERT INTO maintenance_images(id,maintenance_id,file_path,original_name,mime_type,
		byte_size,sha256,updated_at,last_modified_by) VALUES(?,?,?,?,?,?,?,?,?)`,
		id, c.Param("id"), "/api/v1/uploads/"+filepath.Base(path), filepath.Base(header.Filename),
		mimeType, size, hash, database.Timestamp(), clientID(c))
	if err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "filePath": "/api/v1/uploads/" + filepath.Base(path)})
}

func (s *Server) listMaintenanceImages(c *gin.Context) {
	rows, err := s.DB.QueryContext(c, `SELECT id,file_path,original_name,mime_type,byte_size,sha256
		FROM maintenance_images WHERE maintenance_id=? AND is_deleted=0 ORDER BY updated_at`,
		c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	defer rows.Close()
	results := make([]gin.H, 0)
	for rows.Next() {
		var id, path, name, mimeType, hash string
		var size int64
		if err := rows.Scan(&id, &path, &name, &mimeType, &size, &hash); err != nil {
			serverError(c, err)
			return
		}
		results = append(results, gin.H{"id": id, "filePath": path, "originalName": name, "mimeType": mimeType, "byteSize": size, "sha256": hash})
	}
	if err := rows.Err(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, results)
}

func (s *Server) maintenanceCostLines(c *gin.Context, maintenanceID string, spareParts bool) ([]gin.H, error) {
	query := `SELECT name,price_idr FROM maintenance_service_fees
		WHERE maintenance_id=? AND is_deleted=0 ORDER BY updated_at,id`
	if spareParts {
		query = `SELECT name,quantity,unit_price_idr FROM maintenance_spare_parts
			WHERE maintenance_id=? AND is_deleted=0 ORDER BY updated_at,id`
	}
	rows, err := s.DB.QueryContext(c, query, maintenanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := make([]gin.H, 0)
	for rows.Next() {
		var name string
		if spareParts {
			var quantity float64
			var unitPrice int64
			if err := rows.Scan(&name, &quantity, &unitPrice); err != nil {
				return nil, err
			}
			results = append(results, gin.H{"name": name, "quantity": quantity, "unitPriceIdr": unitPrice})
			continue
		}
		var price int64
		if err := rows.Scan(&name, &price); err != nil {
			return nil, err
		}
		results = append(results, gin.H{"name": name, "priceIdr": price})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func (s *Server) maintenanceImageRows(c *gin.Context, maintenanceID string) ([]gin.H, error) {
	rows, err := s.DB.QueryContext(c, `SELECT id,file_path,original_name,mime_type,byte_size,sha256
		FROM maintenance_images WHERE maintenance_id=? AND is_deleted=0 ORDER BY updated_at,id`, maintenanceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := make([]gin.H, 0)
	for rows.Next() {
		var id, path, name, mimeType, hash string
		var size int64
		if err := rows.Scan(&id, &path, &name, &mimeType, &size, &hash); err != nil {
			return nil, err
		}
		results = append(results, gin.H{"id": id, "filePath": path, "originalName": name, "mimeType": mimeType, "byteSize": size, "sha256": hash})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func nullInt(value sql.NullInt64) any {
	if !value.Valid {
		return nil
	}
	return value.Int64
}

func nullString(value sql.NullString) any {
	if !value.Valid {
		return nil
	}
	return value.String
}

func addCalendarMonths(date string, months int) (*string, error) {
	parsed, err := time.Parse("2006-01-02", date)
	if err != nil {
		return nil, fmt.Errorf("invalid performed date")
	}
	target := time.Date(parsed.Year(), parsed.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	lastDay := time.Date(target.Year(), target.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	day := parsed.Day()
	if day > lastDay {
		day = lastDay
	}
	value := time.Date(target.Year(), target.Month(), day, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	return &value, nil
}
