package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"live-personal-tool/web/api/internal/database"
	"live-personal-tool/web/api/internal/domain"
)

func (s *Server) registerLoanRoutes(api *gin.RouterGroup) {
	api.GET("/loan-sources", s.listLoanSources)
	api.POST("/loan-sources", s.createLoanSource)
	api.GET("/credit-loans/dashboard", s.loanDashboard)
	api.GET("/credit-loans", s.listCreditLoans)
	api.POST("/credit-loans/simulate", s.simulateCreditLoan)
	api.POST("/credit-loans", s.createCreditLoan)
	api.GET("/credit-loans/:id/installments", s.listLoanInstallments)
	api.POST("/credit-loans/:id/payments", s.createLoanPayment)
}

func (s *Server) listLoanSources(c *gin.Context) {
	rows, err := s.DB.QueryContext(c, `SELECT id,name,address FROM loan_sources WHERE is_deleted=0 ORDER BY name COLLATE NOCASE`)
	if err != nil {
		serverError(c, err)
		return
	}
	defer rows.Close()
	results := make([]gin.H, 0)
	for rows.Next() {
		var id, name, address string
		if err := rows.Scan(&id, &name, &address); err != nil {
			serverError(c, err)
			return
		}
		results = append(results, gin.H{"id": id, "name": name, "address": address})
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
	_, err = s.DB.ExecContext(c, `INSERT INTO loan_sources(id,name,address,updated_at,last_modified_by) VALUES(?,?,?,?,?)`,
		id, input.Name, strings.TrimSpace(input.Address), database.Timestamp(), clientID(c))
	if err != nil {
		handleDBError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

type loanInput struct {
	SourceID          string  `json:"sourceId"`
	ProgramName       string  `json:"programName"`
	Marketer          string  `json:"marketer"`
	PrincipalIDR      int64   `json:"principalIdr"`
	TermMonths        int     `json:"termMonths"`
	InterestType      string  `json:"interestType"`
	AnnualRatePercent float64 `json:"annualRatePercent"`
	StartedOn         string  `json:"startedOn"`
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
	if input.AnnualRatePercent < 0 {
		writeError(c, http.StatusBadRequest, "annual rate cannot be negative")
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
	schedule, err := domain.SimulateLoan(input.PrincipalIDR, input.TermMonths, input.AnnualRatePercent,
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
	if input.PrincipalIDR <= 0 || input.TermMonths <= 0 || input.AnnualRatePercent < 0 {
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
	schedule, err := domain.SimulateLoan(input.PrincipalIDR, input.TermMonths, input.AnnualRatePercent,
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
	now := database.Timestamp()
	if _, err := tx.ExecContext(c, `INSERT INTO credit_loans(id,source_id,program_name,marketer,principal_idr,
		term_months,interest_type,annual_rate_percent,started_on,updated_at,last_modified_by)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`, id, input.SourceID, input.ProgramName, strings.TrimSpace(input.Marketer),
		input.PrincipalIDR, input.TermMonths, strings.ToLower(input.InterestType), input.AnnualRatePercent,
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
	rows, err := s.DB.QueryContext(c, `
		SELECT l.id,l.program_name,l.source_id,src.name,l.principal_idr,l.term_months,
			COUNT(DISTINCT i.id) installment_count,
			COUNT(DISTINCT CASE WHEN COALESCE(p.paid,0)>=i.installment_amount_idr THEN i.id END) done_count,
			COALESCE(SUM(CASE WHEN i.due_on<date('now') AND COALESCE(p.paid,0)<i.installment_amount_idr
				THEN i.installment_amount_idr-COALESCE(p.paid,0) ELSE 0 END),0) shortfall_idr,
			COALESCE(MAX(CASE WHEN i.installment_number=1 THEN i.installment_amount_idr END),0) installment_amount
		FROM credit_loans l
		JOIN loan_sources src ON src.id=l.source_id AND src.is_deleted=0
		LEFT JOIN loan_installments i ON i.loan_id=l.id AND i.is_deleted=0
		LEFT JOIN (SELECT installment_id,SUM(amount_idr) paid FROM loan_payments WHERE is_deleted=0 GROUP BY installment_id) p
			ON p.installment_id=i.id
		WHERE l.is_deleted=0
		GROUP BY l.id ORDER BY l.started_on DESC,l.updated_at DESC`)
	if err != nil {
		serverError(c, err)
		return
	}
	defer rows.Close()
	results := make([]gin.H, 0)
	for rows.Next() {
		var id, name, sourceID, sourceName string
		var principal, installmentAmount, shortfall int64
		var term, installmentCount, doneCount int
		if err := rows.Scan(&id, &name, &sourceID, &sourceName, &principal, &term,
			&installmentCount, &doneCount, &shortfall, &installmentAmount); err != nil {
			serverError(c, err)
			return
		}
		results = append(results, gin.H{
			"id": id, "name": name, "sourceId": sourceID, "sourceName": sourceName,
			"principalIDR": principal, "installmentAmountIDR": installmentAmount,
			"installmentCount": installmentCount, "done": doneCount, "shortfallIDR": shortfall,
		})
	}
	if err := rows.Err(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, results)
}

func (s *Server) listLoanInstallments(c *gin.Context) {
	rows, err := s.DB.QueryContext(c, `
		SELECT i.id,i.installment_number,i.due_on,i.installment_amount_idr,i.principal_installment_idr,
			i.interest_amount_idr,i.remaining_principal_idr,COALESCE(p.paid,0)
		FROM loan_installments i
		JOIN credit_loans l ON l.id=i.loan_id AND l.is_deleted=0
		LEFT JOIN (SELECT installment_id,SUM(amount_idr) paid FROM loan_payments WHERE is_deleted=0 GROUP BY installment_id) p
			ON p.installment_id=i.id
		WHERE i.loan_id=? AND i.is_deleted=0 ORDER BY i.installment_number`,
		c.Param("id"))
	if err != nil {
		serverError(c, err)
		return
	}
	defer rows.Close()
	results := make([]gin.H, 0)
	for rows.Next() {
		var id, dueOn string
		var number int
		var amount, principal, interest, remaining, paid int64
		if err := rows.Scan(&id, &number, &dueOn, &amount, &principal, &interest, &remaining, &paid); err != nil {
			serverError(c, err)
			return
		}
		results = append(results, gin.H{
			"id": id, "number": number, "dueOn": dueOn, "installmentAmount": amount,
			"principalInstallment": principal, "interestAmount": interest,
			"remainingPrincipal": remaining, "paidAmount": paid, "done": paid >= amount,
		})
	}
	if err := rows.Err(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, results)
}

func (s *Server) createLoanPayment(c *gin.Context) {
	var input struct {
		InstallmentID string `json:"installmentId"`
		PaidOn        string `json:"paidOn"`
		AmountIDR     *int64 `json:"amountIdr"`
		Notes         string `json:"notes"`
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
	var installmentAmount int64
	if err := s.DB.QueryRowContext(c, `SELECT i.installment_amount_idr FROM loan_installments i
		JOIN credit_loans l ON l.id=i.loan_id
		WHERE i.id=? AND i.loan_id=? AND i.is_deleted=0 AND l.is_deleted=0`,
		input.InstallmentID, c.Param("id")).Scan(&installmentAmount); err != nil {
		handleDBError(c, err)
		return
	}
	amount := installmentAmount
	if input.AmountIDR != nil {
		amount = *input.AmountIDR
	}
	if amount <= 0 {
		writeError(c, http.StatusBadRequest, "payment amount must be positive")
		return
	}
	id, err := newID()
	if err != nil {
		serverError(c, err)
		return
	}
	_, err = s.DB.ExecContext(c, `INSERT INTO loan_payments(id,installment_id,paid_on,amount_idr,notes,updated_at,last_modified_by)
		VALUES(?,?,?,?,?,?,?)`, id, input.InstallmentID, input.PaidOn, amount,
		strings.TrimSpace(input.Notes), database.Timestamp(), clientID(c))
	if err != nil {
		handleDBError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "amountIdr": amount})
}

func (s *Server) loanDashboard(c *gin.Context) {
	var outstanding int64
	if err := s.DB.QueryRowContext(c, `
		SELECT COALESCE(SUM(COALESCE(
			(SELECT i.remaining_principal_idr FROM loan_installments i
				WHERE i.loan_id=l.id AND i.is_deleted=0
				AND i.installment_number <= COALESCE((
					SELECT MAX(i2.installment_number) FROM loan_installments i2
					WHERE i2.loan_id=l.id AND i2.is_deleted=0 AND
					COALESCE((SELECT SUM(p.amount_idr) FROM loan_payments p
						WHERE p.installment_id=i2.id AND p.is_deleted=0),0)>=i2.installment_amount_idr
				),0)
				ORDER BY i.installment_number DESC LIMIT 1),
			l.principal_idr)),0)
		FROM credit_loans l WHERE l.is_deleted=0`).Scan(&outstanding); err != nil {
		serverError(c, err)
		return
	}
	rows, err := s.DB.QueryContext(c, `
		SELECT p.id,p.paid_on,p.amount_idr,l.id,l.program_name,i.installment_number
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
		var amount int64
		var number int
		if err := rows.Scan(&id, &date, &amount, &loanID, &name, &number); err != nil {
			serverError(c, err)
			return
		}
		latest = append(latest, gin.H{"id": id, "paidOn": date, "amountIDR": amount, "loanId": loanID, "loanName": name, "installmentNumber": number})
	}
	if err := rows.Err(); err != nil {
		serverError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"totalCreditLoanIDR": outstanding, "latestPayments": latest})
}
