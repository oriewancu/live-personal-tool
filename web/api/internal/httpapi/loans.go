package httpapi

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"live-personal-tool/web/api/internal/database"
	"live-personal-tool/web/api/internal/domain"
)

func (s *Server) registerLoanRoutes(api *gin.RouterGroup) {
	api.GET("/loan-sources", s.listLoanSources)
	api.POST("/loan-sources", s.createLoanSource)
	api.PUT("/loan-sources/:id", s.updateLoanSource)
	api.DELETE("/loan-sources/:id", s.deleteLoanSource)
	api.GET("/credit-loans/dashboard", s.loanDashboard)
	api.GET("/credit-loans", s.listCreditLoans)
	api.POST("/credit-loans/simulate", s.simulateCreditLoan)
	api.POST("/credit-loans", s.createCreditLoan)
	api.GET("/credit-loans/:id/installments", s.listLoanInstallments)
	api.GET("/credit-loans/:id/payments", s.listLoanPayments)
	api.POST("/credit-loans/:id/payments", s.createLoanPayment)
	api.PUT("/credit-loans/:id/payments/:paymentId", s.updateLoanPayment)
	api.DELETE("/credit-loans/:id/payments/:paymentId", s.deleteLoanPayment)
	api.DELETE("/credit-loans/:id", s.deleteCreditLoan)
}

func (s *Server) listLoanSources(c *gin.Context) {
	query := `SELECT id,name,address,is_active,
		EXISTS(SELECT 1 FROM credit_loans WHERE source_id=loan_sources.id) AS used
		FROM loan_sources WHERE is_deleted=0`
	if c.Query("active") == "true" {
		query += " AND is_active=1"
	}
	query += " ORDER BY name COLLATE NOCASE"
	rows, err := s.DB.QueryContext(c, query)
	if err != nil {
		serverError(c, err)
		return
	}
	defer rows.Close()
	results := make([]gin.H, 0)
	for rows.Next() {
		var id, name, address string
		var active, used bool
		if err := rows.Scan(&id, &name, &address, &active, &used); err != nil {
			serverError(c, err)
			return
		}
		results = append(results, gin.H{"id": id, "name": name, "address": address, "active": active, "used": used})
	}
	if err := rows.Err(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, results)
}

func (s *Server) createLoanSource(c *gin.Context) {
	var input struct {
		Name    string `json:"name"`
		Address string `json:"address"`
		Active  *bool  `json:"active"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		writeError(c, http.StatusBadRequest, "source name is required")
		return
	}
	id, err := newID()
	if err != nil {
		serverError(c, err)
		return
	}
	active := true
	if input.Active != nil {
		active = *input.Active
	}
	_, err = s.DB.ExecContext(c, `INSERT INTO loan_sources(id,name,address,is_active,updated_at,last_modified_by)
		VALUES(?,?,?,?,?,?)`,
		id, input.Name, strings.TrimSpace(input.Address), active, database.Timestamp(), clientID(c))
	if err != nil {
		handleDBError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) updateLoanSource(c *gin.Context) {
	var input struct {
		Name    string `json:"name"`
		Address string `json:"address"`
		Active  *bool  `json:"active"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		writeError(c, http.StatusBadRequest, "source name is required")
		return
	}
	if input.Active == nil {
		writeError(c, http.StatusBadRequest, "source active status is required")
		return
	}
	result, err := s.DB.ExecContext(c, `UPDATE loan_sources
		SET name=?,address=?,is_active=?,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0`,
		input.Name, strings.TrimSpace(input.Address), *input.Active, database.Timestamp(), clientID(c), c.Param("id"))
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
		writeError(c, http.StatusNotFound, "loan source not found")
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) deleteLoanSource(c *gin.Context) {
	result, err := s.DB.ExecContext(c, `UPDATE loan_sources
		SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0
		AND NOT EXISTS(SELECT 1 FROM credit_loans WHERE source_id=loan_sources.id)`,
		database.Timestamp(), clientID(c), c.Param("id"))
	if err != nil {
		handleDBError(c, err)
		return
	}
	updated, err := result.RowsAffected()
	if err != nil {
		serverError(c, err)
		return
	}
	if updated > 0 {
		c.Status(http.StatusNoContent)
		return
	}
	var exists, used bool
	err = s.DB.QueryRowContext(c, `SELECT
		EXISTS(SELECT 1 FROM loan_sources WHERE id=? AND is_deleted=0),
		EXISTS(SELECT 1 FROM credit_loans WHERE source_id=?)`, c.Param("id"), c.Param("id")).Scan(&exists, &used)
	if err != nil {
		serverError(c, err)
		return
	}
	if !exists {
		writeError(c, http.StatusNotFound, "loan source not found")
		return
	}
	if used {
		writeError(c, http.StatusConflict, "loan source is used by existing credit loans; deactivate it instead")
		return
	}
	writeError(c, http.StatusConflict, "loan source could not be deleted")
}

type loanInput struct {
	SourceID           string  `json:"sourceId"`
	ProgramName        string  `json:"programName"`
	Marketer           string  `json:"marketer"`
	PrincipalIDR       int64   `json:"principalIdr"`
	TermMonths         int     `json:"termMonths"`
	InterestType       string  `json:"interestType"`
	MonthlyRatePercent float64 `json:"monthlyRatePercent"`
	StartedOn          string  `json:"startedOn"`
}

func (s *Server) simulateCreditLoan(c *gin.Context) {
	var input loanInput
	if !decodeJSON(c, &input) {
		return
	}
	input.InterestType = strings.ToLower(strings.TrimSpace(input.InterestType))
	if input.PrincipalIDR <= 0 || input.TermMonths <= 0 {
		writeError(c, http.StatusBadRequest, "principal and term must be positive")
		return
	}
	if input.MonthlyRatePercent < 0 {
		writeError(c, http.StatusBadRequest, "monthly rate cannot be negative")
		return
	}
	if err := validateDate(input.StartedOn); err != nil {
		writeError(c, http.StatusBadRequest, "startedOn: "+err.Error())
		return
	}
	firstDueOn, err := addCalendarMonths(input.StartedOn, 1)
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	schedule, err := domain.SimulateLoan(input.PrincipalIDR, input.TermMonths, input.MonthlyRatePercent,
		input.InterestType, *firstDueOn)
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	c.JSON(http.StatusOK, schedule)
}

func (s *Server) createCreditLoan(c *gin.Context) {
	var input loanInput
	if !decodeJSON(c, &input) {
		return
	}
	input.InterestType = strings.ToLower(strings.TrimSpace(input.InterestType))
	input.ProgramName = strings.TrimSpace(input.ProgramName)
	if input.SourceID == "" || input.ProgramName == "" {
		writeError(c, http.StatusBadRequest, "source and program name are required")
		return
	}
	if input.PrincipalIDR <= 0 || input.TermMonths <= 0 || input.MonthlyRatePercent < 0 {
		writeError(c, http.StatusBadRequest, "principal and term must be positive and rate cannot be negative")
		return
	}
	if err := validateDate(input.StartedOn); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	firstDueOn, err := addCalendarMonths(input.StartedOn, 1)
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	schedule, err := domain.SimulateLoan(input.PrincipalIDR, input.TermMonths, input.MonthlyRatePercent,
		input.InterestType, *firstDueOn)
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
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
	var sourceActive bool
	if err := tx.QueryRowContext(c, `SELECT is_active FROM loan_sources WHERE id=? AND is_deleted=0`,
		input.SourceID).Scan(&sourceActive); err != nil {
		if err == sql.ErrNoRows {
			writeError(c, http.StatusNotFound, "loan source not found")
		} else {
			serverError(c, err)
		}
		return
	}
	if !sourceActive {
		writeError(c, http.StatusConflict, "loan source is inactive")
		return
	}
	now := database.Timestamp()
	// Store the monthly input as an equivalent nominal annual rate for compatibility with existing synced records.
	if _, err := tx.ExecContext(c, `INSERT INTO credit_loans(id,source_id,program_name,marketer,principal_idr,
		term_months,interest_type,annual_rate_percent,started_on,updated_at,last_modified_by)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`, id, input.SourceID, input.ProgramName, strings.TrimSpace(input.Marketer),
		input.PrincipalIDR, input.TermMonths, strings.ToLower(input.InterestType), input.MonthlyRatePercent*12,
		input.StartedOn, now, clientID(c)); err != nil {
		handleDBError(c, err)
		return
	}
	for _, installment := range schedule {
		installmentID, err := newID()
		if err != nil {
			serverError(c, err)
			return
		}
		if _, err := tx.ExecContext(c, `INSERT INTO loan_installments(id,loan_id,installment_number,due_on,
			installment_amount_idr,principal_installment_idr,interest_amount_idr,remaining_principal_idr,
			updated_at,last_modified_by) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			installmentID, id, installment.Number, installment.DueOn, installment.AmountIDR,
			installment.PrincipalIDR, installment.InterestIDR, installment.RemainingPrincipalIDR, now, clientID(c)); err != nil {
			serverError(c, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "installments": schedule})
}

func (s *Server) listCreditLoans(c *gin.Context) {
	search := strings.TrimSpace(c.Query("search"))
	sourceID := strings.TrimSpace(c.Query("sourceId"))
	conditions := []string{"l.is_deleted=0", "src.is_deleted=0"}
	args := make([]any, 0, 4)
	if search != "" {
		conditions = append(conditions, "l.program_name LIKE ? COLLATE NOCASE")
		args = append(args, "%"+search+"%")
	}
	if sourceID != "" {
		conditions = append(conditions, "l.source_id=?")
		args = append(args, sourceID)
	}
	where := " WHERE " + strings.Join(conditions, " AND ")
	paginated := c.Query("start") != "" || c.Query("limit") != "" || c.Query("page") != ""
	start, limit := 0, 10
	if rawStart := c.Query("start"); rawStart != "" {
		parsed, err := strconv.Atoi(rawStart)
		if err != nil || parsed < 0 {
			writeError(c, http.StatusBadRequest, "start must be a non-negative integer")
			return
		}
		start = parsed
	}
	if rawLimit := c.Query("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 || parsed > 100 {
			writeError(c, http.StatusBadRequest, "limit must be between 1 and 100")
			return
		}
		limit = parsed
	}
	total := 0
	if paginated {
		err := s.DB.QueryRowContext(c, `SELECT COUNT(*) FROM credit_loans l
			JOIN loan_sources src ON src.id=l.source_id`+where, args...).Scan(&total)
		if err != nil {
			serverError(c, err)
			return
		}
	}
	query := `
		SELECT l.id,l.program_name,l.source_id,src.name,l.marketer,l.principal_idr,
			l.interest_type,l.annual_rate_percent
		FROM credit_loans l
		JOIN loan_sources src ON src.id=l.source_id` + where + `
		ORDER BY l.started_on DESC,l.updated_at DESC`
	queryArgs := append([]any(nil), args...)
	if paginated {
		query += " LIMIT ? OFFSET ?"
		queryArgs = append(queryArgs, limit, start)
	}
	rows, err := s.DB.QueryContext(c, query, queryArgs...)
	if err != nil {
		serverError(c, err)
		return
	}
	type creditLoan struct {
		id, name, sourceID, sourceName, marketer, interestType string
		principal                                              int64
		annualRatePercent                                      float64
	}
	loans := make([]creditLoan, 0)
	for rows.Next() {
		var loan creditLoan
		if err := rows.Scan(&loan.id, &loan.name, &loan.sourceID, &loan.sourceName, &loan.marketer,
			&loan.principal, &loan.interestType, &loan.annualRatePercent); err != nil {
			rows.Close()
			serverError(c, err)
			return
		}
		loans = append(loans, loan)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		serverError(c, err)
		return
	}
	if err := rows.Close(); err != nil {
		serverError(c, err)
		return
	}

	results := make([]gin.H, 0, len(loans))
	for _, loan := range loans {
		installments, payments, err := loadLoanPaymentData(c, s.DB, loan.id)
		if err != nil {
			serverError(c, err)
			return
		}
		paymentState, err := applyLoanPayments(installments, payments)
		if err != nil {
			serverError(c, err)
			return
		}
		var installmentAmount, remainingAmount, shortfall int64
		var doneCount int
		for i, installment := range installments {
			if installment.Number == 1 {
				installmentAmount = installment.AmountIDR
			}
			unpaid := installment.AmountIDR - paymentState.PaidAmounts[i]
			if unpaid < 0 {
				unpaid = 0
			}
			remainingAmount += unpaid
			if installment.Overdue {
				shortfall += unpaid
			}
			if paymentState.PaidAmounts[i] >= installment.AmountIDR {
				doneCount++
			}
		}
		results = append(results, gin.H{
			"id": loan.id, "name": loan.name, "sourceId": loan.sourceID, "sourceName": loan.sourceName,
			"marketer": loan.marketer, "interestType": loan.interestType,
			"monthlyRatePercent": loan.annualRatePercent / 12,
			"principalIDR":       loan.principal, "installmentAmountIDR": installmentAmount,
			"installmentCount": len(installments), "done": doneCount,
			"remainingAmountIDR": remainingAmount, "shortfallIDR": shortfall,
			"availableBalanceIDR": paymentState.AvailableBalanceIDR,
		})
	}
	if paginated {
		c.JSON(http.StatusOK, gin.H{"data": results, "total": total})
		return
	}
	c.JSON(http.StatusOK, results)
}

func (s *Server) listLoanInstallments(c *gin.Context) {
	installments, payments, err := loadLoanPaymentData(c, s.DB, c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	paymentState, err := applyLoanPayments(installments, payments)
	if err != nil {
		serverError(c, err)
		return
	}
	results := make([]gin.H, 0, len(installments))
	for i, installment := range installments {
		results = append(results, gin.H{
			"id": installment.ID, "number": installment.Number, "dueOn": installment.DueOn,
			"installmentAmount": installment.AmountIDR, "principalInstallment": installment.PrincipalIDR,
			"interestAmount": installment.InterestIDR, "remainingPrincipal": installment.RemainingPrincipalIDR,
			"paidAmount": paymentState.PaidAmounts[i], "done": paymentState.PaidAmounts[i] >= installment.AmountIDR,
		})
	}
	c.JSON(http.StatusOK, results)
}

func (s *Server) listLoanPayments(c *gin.Context) {
	_, payments, err := loadLoanPaymentData(c, s.DB, c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	if err := sortLoanPayments(payments, true); err != nil {
		serverError(c, err)
		return
	}
	results := make([]gin.H, 0, len(payments))
	for _, payment := range payments {
		results = append(results, gin.H{
			"id": payment.ID, "loanId": c.Param("id"), "paidOn": payment.PaidOn,
			"installmentNumber": payment.InstallmentNumber, "amountIDR": payment.AmountIDR,
			"balanceUsedIDR": payment.BalanceUsedIDR,
		})
	}
	c.JSON(http.StatusOK, results)
}

func (s *Server) createLoanPayment(c *gin.Context) {
	var input struct {
		InstallmentID       string `json:"installmentId"`
		PaidOn              string `json:"paidOn"`
		AmountIDR           *int64 `json:"amountIdr"`
		UseAvailableBalance bool   `json:"useAvailableBalance"`
		Notes               string `json:"notes"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	if input.InstallmentID == "" {
		writeError(c, http.StatusBadRequest, "installmentId is required")
		return
	}
	if err := validateDate(input.PaidOn); err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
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
	installments, payments, err := loadLoanPaymentData(c, tx, c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	selected := -1
	for i, installment := range installments {
		if installment.ID == input.InstallmentID {
			selected = i
			break
		}
	}
	if selected < 0 {
		writeError(c, http.StatusNotFound, "installment not found")
		return
	}
	paymentState, err := applyLoanPayments(installments, payments)
	if err != nil {
		serverError(c, err)
		return
	}
	remaining := installments[selected].AmountIDR - paymentState.PaidAmounts[selected]
	if remaining < 0 {
		remaining = 0
	}
	balanceUsed := int64(0)
	if input.UseAvailableBalance {
		balanceUsed = paymentState.AvailableBalanceIDR
		if balanceUsed > remaining {
			balanceUsed = remaining
		}
	}
	amount := remaining - balanceUsed
	if input.AmountIDR != nil {
		amount = *input.AmountIDR
	}
	if amount < 0 || (amount == 0 && balanceUsed == 0) {
		writeError(c, http.StatusBadRequest, "enter a positive transfer amount or use available balance")
		return
	}
	now := database.Timestamp()
	payments = append(payments, persistedLoanPayment{
		LoanPayment: domain.LoanPayment{
			InstallmentNumber: installments[selected].Number,
			AmountIDR:         amount,
			BalanceUsedIDR:    balanceUsed,
		},
		PaidOn:    input.PaidOn,
		UpdatedAt: now,
		ID:        id,
	})
	if err := sortLoanPayments(payments, false); err != nil {
		serverError(c, err)
		return
	}
	candidateIndex := -1
	for i, payment := range payments {
		if payment.ID == id {
			candidateIndex = i
			break
		}
	}
	newState, err := applyLoanPayments(installments, payments)
	if err != nil {
		writeError(c, http.StatusBadRequest, err.Error())
		return
	}
	if candidateIndex < 0 {
		serverError(c, fmt.Errorf("new payment was not included in the loan payment calculation"))
		return
	}
	_, err = tx.ExecContext(c, `INSERT INTO loan_payments(id,installment_id,paid_on,amount_idr,balance_used_idr,
		notes,updated_at,last_modified_by) VALUES(?,?,?,?,?,?,?,?)`,
		id, input.InstallmentID, input.PaidOn, amount, balanceUsed, strings.TrimSpace(input.Notes), now, clientID(c))
	if err != nil {
		handleDBError(c, err)
		return
	}
	if err := tx.Commit(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"id": id, "amountIdr": amount, "balanceUsedIdr": balanceUsed,
		"availableBalanceIDR": newState.AvailableBalanceIDR,
	})
}

func (s *Server) updateLoanPayment(c *gin.Context) {
	var input struct {
		PaidOn string `json:"paidOn"`
	}
	if !decodeJSON(c, &input) {
		return
	}
	if err := validateDate(input.PaidOn); err != nil {
		writeError(c, http.StatusBadRequest, "paidOn: "+err.Error())
		return
	}

	tx, err := s.DB.BeginTx(c, nil)
	if err != nil {
		serverError(c, err)
		return
	}
	defer tx.Rollback()
	now := database.Timestamp()
	result, err := tx.ExecContext(c, `UPDATE loan_payments
		SET paid_on=?,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0 AND installment_id IN (
			SELECT id FROM loan_installments WHERE loan_id=?
		)`, input.PaidOn, now, clientID(c), c.Param("paymentId"), c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		serverError(c, err)
		return
	}
	if affected == 0 {
		writeError(c, http.StatusNotFound, "payment not found")
		return
	}

	installments, payments, err := loadLoanPaymentData(c, tx, c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	if _, err := applyLoanPayments(installments, payments); err != nil {
		writeError(c, http.StatusConflict, "payment date would apply available balance before it was received")
		return
	}
	if err := tx.Commit(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": c.Param("paymentId"), "paidOn": input.PaidOn})
}

func (s *Server) deleteLoanPayment(c *gin.Context) {
	tx, err := s.DB.BeginTx(c, nil)
	if err != nil {
		serverError(c, err)
		return
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(c, `UPDATE loan_payments
		SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0 AND installment_id IN (
			SELECT id FROM loan_installments WHERE loan_id=?
		)`, database.Timestamp(), clientID(c), c.Param("paymentId"), c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		serverError(c, err)
		return
	}
	if affected == 0 {
		writeError(c, http.StatusNotFound, "payment not found")
		return
	}

	installments, payments, err := loadLoanPaymentData(c, tx, c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	if _, err := applyLoanPayments(installments, payments); err != nil {
		writeError(c, http.StatusConflict,
			"payment balance has already been used; delete the balance-funded payments first")
		return
	}
	if err := tx.Commit(); err != nil {
		serverError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) deleteCreditLoan(c *gin.Context) {
	tx, err := s.DB.BeginTx(c, nil)
	if err != nil {
		serverError(c, err)
		return
	}
	defer tx.Rollback()
	now := database.Timestamp()
	loanID := c.Param("id")

	result, err := tx.ExecContext(c, `UPDATE credit_loans
		SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE id=? AND is_deleted=0`, now, clientID(c), loanID)
	if err != nil {
		serverError(c, err)
		return
	}
	affected, err := result.RowsAffected()
	if err != nil {
		serverError(c, err)
		return
	}
	if affected == 0 {
		writeError(c, http.StatusNotFound, "credit loan not found")
		return
	}
	if _, err := tx.ExecContext(c, `UPDATE loan_payments
		SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE is_deleted=0 AND installment_id IN (
			SELECT id FROM loan_installments WHERE loan_id=?
		)`, now, clientID(c), loanID); err != nil {
		serverError(c, err)
		return
	}
	if _, err := tx.ExecContext(c, `UPDATE loan_installments
		SET is_deleted=1,updated_at=?,last_modified_by=?,sync_status='PENDING'
		WHERE loan_id=? AND is_deleted=0`, now, clientID(c), loanID); err != nil {
		serverError(c, err)
		return
	}
	if err := tx.Commit(); err != nil {
		serverError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type loanQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type loanInstallmentRecord struct {
	ID                    string
	Number                int
	DueOn                 string
	AmountIDR             int64
	PrincipalIDR          int64
	InterestIDR           int64
	RemainingPrincipalIDR int64
	Overdue               bool
}

type persistedLoanPayment struct {
	domain.LoanPayment
	PaidOn    string
	UpdatedAt string
	ID        string
}

func loadLoanPaymentData(ctx context.Context, queryer loanQueryer, loanID string) ([]loanInstallmentRecord, []persistedLoanPayment, error) {
	rows, err := queryer.QueryContext(ctx, `
		SELECT i.id,i.installment_number,i.due_on,i.installment_amount_idr,i.principal_installment_idr,
			i.interest_amount_idr,i.remaining_principal_idr,CASE WHEN i.due_on<date('now') THEN 1 ELSE 0 END
		FROM loan_installments i
		JOIN credit_loans l ON l.id=i.loan_id AND l.is_deleted=0
		WHERE i.loan_id=? AND i.is_deleted=0 ORDER BY i.installment_number`, loanID)
	if err != nil {
		return nil, nil, err
	}
	installments := make([]loanInstallmentRecord, 0)
	for rows.Next() {
		var installment loanInstallmentRecord
		var overdue int
		if err := rows.Scan(&installment.ID, &installment.Number, &installment.DueOn, &installment.AmountIDR,
			&installment.PrincipalIDR, &installment.InterestIDR, &installment.RemainingPrincipalIDR, &overdue); err != nil {
			rows.Close()
			return nil, nil, err
		}
		installment.Overdue = overdue != 0
		installments = append(installments, installment)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, nil, err
	}

	rows, err = queryer.QueryContext(ctx, `
		SELECT i.installment_number,p.amount_idr,p.balance_used_idr,p.paid_on,p.updated_at,p.id
		FROM loan_payments p
		JOIN loan_installments i ON i.id=p.installment_id AND i.is_deleted=0
		WHERE i.loan_id=? AND p.is_deleted=0 ORDER BY p.paid_on,p.id`, loanID)
	if err != nil {
		return nil, nil, err
	}
	payments := make([]persistedLoanPayment, 0)
	for rows.Next() {
		var payment persistedLoanPayment
		if err := rows.Scan(&payment.InstallmentNumber, &payment.AmountIDR, &payment.BalanceUsedIDR,
			&payment.PaidOn, &payment.UpdatedAt, &payment.ID); err != nil {
			rows.Close()
			return nil, nil, err
		}
		payments = append(payments, payment)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, nil, err
	}
	if err := sortLoanPayments(payments, false); err != nil {
		return nil, nil, err
	}
	return installments, payments, nil
}

func sortLoanPayments(payments []persistedLoanPayment, newestFirst bool) error {
	timestamps := make(map[string]time.Time, len(payments))
	for _, payment := range payments {
		parsed, err := time.Parse(time.RFC3339Nano, payment.UpdatedAt)
		if err != nil {
			return fmt.Errorf("parse payment update time: %w", err)
		}
		timestamps[payment.ID] = parsed
	}
	sort.SliceStable(payments, func(i, j int) bool {
		if payments[i].PaidOn != payments[j].PaidOn {
			if newestFirst {
				return payments[i].PaidOn > payments[j].PaidOn
			}
			return payments[i].PaidOn < payments[j].PaidOn
		}
		left, right := timestamps[payments[i].ID], timestamps[payments[j].ID]
		if left.Equal(right) {
			return payments[i].ID < payments[j].ID
		}
		if newestFirst {
			return left.After(right)
		}
		return left.Before(right)
	})
	return nil
}

func applyLoanPayments(installments []loanInstallmentRecord, payments []persistedLoanPayment) (domain.LoanPaymentState, error) {
	installmentAmounts := make([]int64, len(installments))
	for i, installment := range installments {
		installmentAmounts[i] = installment.AmountIDR
	}
	loanPayments := make([]domain.LoanPayment, len(payments))
	for i, payment := range payments {
		loanPayments[i] = payment.LoanPayment
	}
	return domain.ApplyLoanPayments(installmentAmounts, loanPayments)
}

func (s *Server) loanDashboard(c *gin.Context) {
	rows, err := s.DB.QueryContext(c, `SELECT id,principal_idr FROM credit_loans WHERE is_deleted=0`)
	if err != nil {
		serverError(c, err)
		return
	}
	type loanPrincipal struct {
		id        string
		principal int64
	}
	loans := make([]loanPrincipal, 0)
	for rows.Next() {
		var loan loanPrincipal
		if err := rows.Scan(&loan.id, &loan.principal); err != nil {
			rows.Close()
			serverError(c, err)
			return
		}
		loans = append(loans, loan)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		serverError(c, err)
		return
	}
	if err := rows.Close(); err != nil {
		serverError(c, err)
		return
	}
	var outstanding int64
	for _, loan := range loans {
		installments, payments, err := loadLoanPaymentData(c, s.DB, loan.id)
		if err != nil {
			serverError(c, err)
			return
		}
		paymentState, err := applyLoanPayments(installments, payments)
		if err != nil {
			serverError(c, err)
			return
		}
		loanOutstanding := loan.principal
		for i, installment := range installments {
			if paymentState.PaidAmounts[i] < installment.AmountIDR {
				break
			}
			loanOutstanding = installment.RemainingPrincipalIDR
		}
		outstanding += loanOutstanding
	}
	rows, err = s.DB.QueryContext(c, `
		SELECT p.id,p.paid_on,p.amount_idr,p.balance_used_idr,l.id,l.program_name,i.installment_number
		FROM loan_payments p
		JOIN loan_installments i ON i.id=p.installment_id
		JOIN credit_loans l ON l.id=i.loan_id
		WHERE p.is_deleted=0 AND i.is_deleted=0 AND l.is_deleted=0
		ORDER BY p.paid_on DESC,p.updated_at DESC LIMIT 10`)
	if err != nil {
		serverError(c, err)
		return
	}
	defer rows.Close()
	latest := make([]gin.H, 0)
	for rows.Next() {
		var id, date, loanID, name string
		var amount, balanceUsed int64
		var number int
		if err := rows.Scan(&id, &date, &amount, &balanceUsed, &loanID, &name, &number); err != nil {
			serverError(c, err)
			return
		}
		latest = append(latest, gin.H{
			"id": id, "paidOn": date, "amountIDR": amount, "balanceUsedIDR": balanceUsed,
			"loanId": loanID, "loanName": name, "installmentNumber": number,
		})
	}
	if err := rows.Err(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"totalCreditLoanIDR": outstanding, "latestPayments": latest})
}
