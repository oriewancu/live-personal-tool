package domain

import "testing"

func TestSimulateLoanSchedulesRepayPrincipal(t *testing.T) {
	for _, kind := range []string{"flat", "float"} {
		t.Run(kind, func(t *testing.T) {
			schedule, err := SimulateLoan(12_000_000, 12, 12, kind, "2026-01-31")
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

func TestSimulateLoanZeroRate(t *testing.T) {
	schedule, err := SimulateLoan(1000, 3, 0, "float", "2026-01-15")
	if err != nil {
		t.Fatal(err)
	}
	if schedule[0].AmountIDR != 333 || schedule[2].AmountIDR != 334 {
		t.Fatalf("unexpected zero-rate installments: %+v", schedule)
	}
}
