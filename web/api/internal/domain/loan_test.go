package domain

import "testing"

func TestSimulateLoanSchedulesRepayPrincipal(t *testing.T) {
	for _, kind := range []string{"flat", "float"} {
		t.Run(kind, func(t *testing.T) {
			schedule, err := SimulateLoan(12_000_000, 12, 1, kind, "2026-01-31")
			if err != nil {
				t.Fatal(err)
			}
			if len(schedule) != 12 {
				t.Fatalf("got %d installments, want 12", len(schedule))
			}
			if got := schedule[len(schedule)-1].RemainingPrincipalIDR; got != 0 {
				t.Fatalf("final principal balance = %d, want 0", got)
			}
			if schedule[0].DueOn != "2026-01-31" || schedule[1].DueOn != "2026-02-28" {
				t.Fatalf("unexpected month-end due dates: %s, %s", schedule[0].DueOn, schedule[1].DueOn)
			}
		})
	}
}

func TestSimulateFlatLoanUsesMonthlyRateOnOriginalPrincipal(t *testing.T) {
	schedule, err := SimulateLoan(26_000_000, 24, 0.88, "flat", "2026-01-31")
	if err != nil {
		t.Fatal(err)
	}
	if got := schedule[0].AmountIDR; got != 1_312_133 {
		t.Fatalf("first installment = %d, want 1312133", got)
	}
	if got := schedule[0].PrincipalIDR; got != 1_083_333 {
		t.Fatalf("first principal installment = %d, want 1083333", got)
	}
	if got := schedule[0].InterestIDR; got != 228_800 {
		t.Fatalf("monthly interest = %d, want 228800", got)
	}
	if got := schedule[0].RemainingPrincipalIDR; got != 24_916_667 {
		t.Fatalf("first remaining principal = %d, want 24916667", got)
	}
	if got := schedule[23].PrincipalIDR; got != 1_083_341 {
		t.Fatalf("final principal installment = %d, want 1083341", got)
	}
	if got := schedule[23].RemainingPrincipalIDR; got != 0 {
		t.Fatalf("final principal balance = %d, want 0", got)
	}
	var totalPaid int64
	for _, installment := range schedule {
		totalPaid += installment.AmountIDR
	}
	if totalPaid != 31_491_200 {
		t.Fatalf("total paid = %d, want 31491200", totalPaid)
	}
}

func TestSimulateLoanZeroRate(t *testing.T) {
	schedule, err := SimulateLoan(1000, 3, 0, "float", "2026-01-15")
	if err != nil {
		t.Fatal(err)
	}
	if schedule[0].AmountIDR != 333 || schedule[2].AmountIDR != 334 {
		t.Fatalf("unexpected zero-rate installments: %+v", schedule)
	}
}

func TestApplyLoanPaymentsAccumulatesAndUsesAvailableBalance(t *testing.T) {
	payments := []LoanPayment{
		{InstallmentNumber: 1, AmountIDR: 2500},
		{InstallmentNumber: 2, BalanceUsedIDR: 1000},
		{InstallmentNumber: 3, AmountIDR: 500, BalanceUsedIDR: 500},
	}
	state, err := ApplyLoanPayments([]int64{1000, 1000, 1000}, payments)
	if err != nil {
		t.Fatal(err)
	}
	if want := []int64{1000, 1000, 1000}; !equalInt64s(state.PaidAmounts, want) {
		t.Fatalf("paid amounts = %v, want %v", state.PaidAmounts, want)
	}
	if state.AvailableBalanceIDR != 0 {
		t.Fatalf("available balance = %d, want 0", state.AvailableBalanceIDR)
	}
}

func TestApplyLoanPaymentsRejectsBalanceUsageAboveAvailable(t *testing.T) {
	_, err := ApplyLoanPayments([]int64{1000, 1000}, []LoanPayment{
		{InstallmentNumber: 1, AmountIDR: 500},
		{InstallmentNumber: 2, BalanceUsedIDR: 501},
	})
	if err == nil {
		t.Fatal("expected error when balance usage exceeds available balance")
	}
}

func equalInt64s(left, right []int64) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
