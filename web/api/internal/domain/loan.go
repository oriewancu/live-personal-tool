package domain

import (
	"fmt"
	"math"
	"time"
)

type Installment struct {
	Number                int    `json:"number"`
	DueOn                 string `json:"dueOn"`
	AmountIDR             int64  `json:"installmentAmount"`
	PrincipalIDR          int64  `json:"principalInstallment"`
	InterestIDR           int64  `json:"interestAmount"`
	RemainingPrincipalIDR int64  `json:"remainingPrincipal"`
}

func SimulateLoan(principalIDR int64, months int, annualRatePercent float64, kind string, firstDueOn string) ([]Installment, error) {
	if principalIDR <= 0 || months <= 0 || annualRatePercent < 0 {
		return nil, fmt.Errorf("principal and term must be positive, and rate cannot be negative")
	}
	if kind != "flat" && kind != "float" {
		return nil, fmt.Errorf("interest type must be flat or float")
	}
	firstDate, err := time.Parse("2006-01-02", firstDueOn)
	if err != nil {
		return nil, fmt.Errorf("first due date must use YYYY-MM-DD format")
	}

	schedule := make([]Installment, 0, months)
	balance := principalIDR
	monthlyRate := annualRatePercent / 1200
	flatInterest := int64(math.Round(float64(principalIDR) * annualRatePercent / 100 * float64(months) / 12))
	flatPrincipal, flatInterestPart := principalIDR/int64(months), flatInterest/int64(months)
	floatPayment := float64(principalIDR) / float64(months)
	if monthlyRate > 0 {
		floatPayment = float64(principalIDR) * monthlyRate / (1 - math.Pow(1+monthlyRate, float64(-months)))
	}

	for i := 1; i <= months; i++ {
		var principalPart, interestPart, payment int64
		if kind == "flat" {
			principalPart, interestPart = flatPrincipal, flatInterestPart
			if i == months {
				principalPart = balance
				interestPart = flatInterest - flatInterestPart*int64(months-1)
			}
			payment = principalPart + interestPart
		} else {
			interestPart = int64(math.Round(float64(balance) * monthlyRate))
			payment = int64(math.Round(floatPayment))
			principalPart = payment - interestPart
			if i == months || principalPart > balance {
				principalPart = balance
				payment = principalPart + interestPart
			}
		}
		balance -= principalPart
		dueOn := addMonths(firstDate, i-1).Format("2006-01-02")
		schedule = append(schedule, Installment{
			Number:                i,
			DueOn:                 dueOn,
			AmountIDR:             payment,
			PrincipalIDR:          principalPart,
			InterestIDR:           interestPart,
			RemainingPrincipalIDR: balance,
		})
	}
	return schedule, nil
}

func addMonths(date time.Time, months int) time.Time {
	firstOfTargetMonth := time.Date(date.Year(), date.Month()+time.Month(months), 1, 0, 0, 0, 0, date.Location())
	lastDay := time.Date(firstOfTargetMonth.Year(), firstOfTargetMonth.Month()+1, 0, 0, 0, 0, 0, date.Location()).Day()
	day := date.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(firstOfTargetMonth.Year(), firstOfTargetMonth.Month(), day, 0, 0, 0, 0, date.Location())
}
