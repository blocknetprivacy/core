package main

import (
	"strings"
	"testing"
)

// Regression test for the fee-tamper gap found during the 2026-12-05
// adversarial test pass (see core-attack-test-2026-12-05.md §6.1):
// no test proved that changing a transaction's fee after signing is
// rejected end-to-end.
//
// The fee is bound to the signed payload twice over: it is hashed into
// tx.SigningHash (so a changed fee invalidates the RingCT signatures,
// caught by verifyTxProofs before anything else runs) and it enters the
// commitment-balance equation sum(pseudo-outputs) = sum(outputs) + fee.
// Either way a fee changed after signing must be rejected.
func TestValidateTransactionRejectsTamperedFee(t *testing.T) {
	for _, fee := range []uint64{1, 1_000_000} {
		tx := mustBuildValidRingCTBindingTestTx(t)
		if tx.Fee != 0 {
			t.Fatalf("baseline tx fee should be 0, got %d", tx.Fee)
		}
		tx.Fee = fee

		err := ValidateTransaction(
			tx,
			func(_ [32]byte) bool { return false },
			func(_, _ [32]byte) bool { return true },
		)
		if err == nil {
			t.Fatalf("fee tampered to %d: expected rejection, got nil", fee)
		}
		if !strings.Contains(err.Error(), "invalid RingCT signature") {
			t.Fatalf("fee tampered to %d: unexpected error: %v", fee, err)
		}
	}
}

// Same tamper at the mempool layer: a fee changed after signing must
// never be admitted, and the mempool must stay empty.
func TestMempoolRejectsTamperedFee(t *testing.T) {
	tx := mustBuildValidRingCTBindingTestTx(t)
	tx.Fee = 1

	mempool := NewMempool(
		DefaultMempoolConfig(),
		func(_ [32]byte) bool { return false },
		func(_, _ [32]byte) bool { return true },
	)
	err := mempool.AddTransaction(tx, tx.Serialize())
	if err == nil {
		t.Fatal("expected fee-tampered transaction to be rejected by mempool")
	}
	if !strings.Contains(err.Error(), "invalid RingCT signature") {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := mempool.Size(); got != 0 {
		t.Fatalf("mempool should remain empty, size=%d", got)
	}
}
