package domain

import "fmt"

type LoanPayment struct {
	InstallmentNumber int
	AmountIDR         int64
	BalanceUsedIDR    int64
}

type LoanPaymentState struct {
	PaidAmounts         []int64
	AvailableBalanceIDR int64
}

func ApplyLoanPayments(installmentAmounts []int64, payments []LoanPayment) (LoanPaymentState, error) {
	state := LoanPaymentState{PaidAmounts: make([]int64, len(installmentAmounts))}
	for _, amount := range installmentAmounts {
		if amount < 0 {
			return LoanPaymentState{}, fmt.Errorf("installment amount cannot be negative")
		}
	}

	for _, payment := range payments {
		if payment.InstallmentNumber < 1 || payment.InstallmentNumber > len(installmentAmounts) {
			return LoanPaymentState{}, fmt.Errorf("payment installment number is out of range")
		}
		if payment.AmountIDR < 0 || payment.BalanceUsedIDR < 0 {
			return LoanPaymentState{}, fmt.Errorf("payment amounts cannot be negative")
		}
		if payment.AmountIDR == 0 && payment.BalanceUsedIDR == 0 {
			return LoanPaymentState{}, fmt.Errorf("payment must contain a transfer or balance usage")
		}

		index := payment.InstallmentNumber - 1
		remaining := installmentAmounts[index] - state.PaidAmounts[index]
		if remaining < 0 {
			remaining = 0
		}
		if payment.BalanceUsedIDR > state.AvailableBalanceIDR {
			return LoanPaymentState{}, fmt.Errorf("payment uses more than the available balance")
		}
		if payment.BalanceUsedIDR > remaining {
			return LoanPaymentState{}, fmt.Errorf("balance usage exceeds the installment remainder")
		}

		state.AvailableBalanceIDR -= payment.BalanceUsedIDR
		state.PaidAmounts[index] += payment.BalanceUsedIDR
		remaining -= payment.BalanceUsedIDR

		appliedTransfer := payment.AmountIDR
		if appliedTransfer > remaining {
			appliedTransfer = remaining
		}
		state.PaidAmounts[index] += appliedTransfer
		state.AvailableBalanceIDR += payment.AmountIDR - appliedTransfer
	}
	return state, nil
}
