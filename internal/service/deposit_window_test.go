package service

import (
	"context"
	"testing"
	"time"

	"arcticexpress/internal/domain"
	"arcticexpress/internal/store"
)

// TestDepositWindowStartsWhenSpaceIsLocked asserts a freshly allocated booking
// gets the full four-hour deposit window measured from the moment its space was
// locked.
func TestDepositWindowStartsWhenSpaceIsLocked(t *testing.T) {
	clock := testClock()
	st := store.New(clock)
	bs := NewBookingService(st)
	seedCustomer(t, st, "cust1", 7)
	seedVoyage(t, st, "vy1", 100, clock.Now().Add(120*time.Hour), "")

	ctx := context.Background()
	b, err := bs.SubmitBooking(ctx, SubmitBookingRequest{
		IdempotencyKey:  "win1",
		CustomerID:      "cust1",
		VoyageID:        "vy1",
		OriginPort:      "CNSHA",
		DestinationPort: "NLRTM",
		CargoBatches:    []domain.CargoBatch{makeBatch("batch_win1", 10, -10, 25)},
		Documents:       requiredDocs(),
	})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	// The booking sits in the queue for six hours before allocation runs.
	clock.Advance(6 * time.Hour)
	lockedAt := clock.Now()
	if _, err := bs.AllocateVoyage(ctx, "vy1"); err != nil {
		t.Fatalf("allocate: %v", err)
	}

	locked, _ := bs.GetBooking(ctx, b.ID)
	if locked.Status != domain.StatusSpaceLocked {
		t.Fatalf("expected space_locked, got %s", locked.Status)
	}
	if locked.SpaceLockedAt == nil || !locked.SpaceLockedAt.Equal(lockedAt) {
		t.Fatalf("expected space locked at %s, got %v", lockedAt, locked.SpaceLockedAt)
	}
	if locked.DepositDeadline == nil {
		t.Fatal("expected a deposit deadline")
	}
	want := lockedAt.Add(time.Duration(domain.DepositDeadlineHours) * time.Hour)
	if !locked.DepositDeadline.Equal(want) {
		t.Fatalf("expected deposit deadline %s, got %s", want, *locked.DepositDeadline)
	}
	if locked.IsDepositOverdue(clock.Now()) {
		t.Fatal("a booking whose space was just locked must not be overdue")
	}
	if _, err := bs.PayDeposit(ctx, b.ID); err != nil {
		t.Fatalf("deposit should be payable right after the space is locked: %v", err)
	}
}

// TestPromotedWaitlistBookingGetsFreshDepositWindow asserts a booking promoted
// off the waitlist after the original holder's deposit expired can still pay.
func TestPromotedWaitlistBookingGetsFreshDepositWindow(t *testing.T) {
	clock := testClock()
	st := store.New(clock)
	bs := NewBookingService(st)
	seedCustomer(t, st, "cust_first", 5)
	seedCustomer(t, st, "cust_queued", 9)
	seedVoyage(t, st, "vy1", 20, clock.Now().Add(240*time.Hour), "")

	ctx := context.Background()
	first := submitAndAllocate(t, bs, "first", "cust_first", "vy1", 20)
	queued := submitAndAllocate(t, bs, "queued", "cust_queued", "vy1", 20)

	queuedAfter, _ := bs.GetBooking(ctx, queued.ID)
	if queuedAfter.Status != domain.StatusWaitlisted {
		t.Fatalf("expected the second booking waitlisted, got %s", queuedAfter.Status)
	}

	// The first holder lets the four-hour deposit window lapse.
	clock.Advance(5 * time.Hour)
	released, err := bs.ReleaseExpiredDeposits(ctx)
	if err != nil {
		t.Fatalf("release expired: %v", err)
	}
	if len(released) != 1 || released[0] != first.ID {
		t.Fatalf("expected the first booking released, got %v", released)
	}

	promoted, _ := bs.GetBooking(ctx, queued.ID)
	if promoted.Status != domain.StatusSpaceLocked {
		t.Fatalf("expected the queued booking promoted to space_locked, got %s", promoted.Status)
	}
	if promoted.DepositDeadline == nil {
		t.Fatal("expected a deposit deadline on the promoted booking")
	}
	if !promoted.DepositDeadline.After(clock.Now()) {
		t.Fatalf("promoted booking deadline %s is not in the future (now %s)",
			*promoted.DepositDeadline, clock.Now())
	}
	if promoted.IsDepositOverdue(clock.Now()) {
		t.Fatal("a booking promoted just now must not already be overdue")
	}
	if _, err := bs.PayDeposit(ctx, promoted.ID); err != nil {
		t.Fatalf("promoted booking must be able to pay its deposit: %v", err)
	}
	paid, _ := bs.GetBooking(ctx, promoted.ID)
	if paid.Status != domain.StatusDepositPaid {
		t.Fatalf("expected deposit_paid, got %s", paid.Status)
	}
}

// TestPromotedBookingSurvivesNextSchedulerPass asserts the promoted booking is
// not immediately released again by the next deposit-deadline sweep.
func TestPromotedBookingSurvivesNextSchedulerPass(t *testing.T) {
	clock := testClock()
	st := store.New(clock)
	bs := NewBookingService(st)
	seedCustomer(t, st, "cust_first", 5)
	seedCustomer(t, st, "cust_queued", 9)
	seedVoyage(t, st, "vy1", 20, clock.Now().Add(240*time.Hour), "")

	ctx := context.Background()
	submitAndAllocate(t, bs, "first", "cust_first", "vy1", 20)
	queued := submitAndAllocate(t, bs, "queued", "cust_queued", "vy1", 20)

	clock.Advance(5 * time.Hour)
	if _, err := bs.ReleaseExpiredDeposits(ctx); err != nil {
		t.Fatalf("first sweep: %v", err)
	}

	// A second sweep runs a minute later, before the promoted holder has paid.
	clock.Advance(1 * time.Minute)
	releasedAgain, err := bs.ReleaseExpiredDeposits(ctx)
	if err != nil {
		t.Fatalf("second sweep: %v", err)
	}
	for _, id := range releasedAgain {
		if id == queued.ID {
			t.Fatal("the just-promoted booking must not be released by the next sweep")
		}
	}
	still, _ := bs.GetBooking(ctx, queued.ID)
	if still.Status != domain.StatusSpaceLocked {
		t.Fatalf("expected the promoted booking to still hold space, got %s", still.Status)
	}
	voyage, _ := st.GetVoyage(ctx, "vy1")
	if voyage.UsedCapacity != 20 {
		t.Fatalf("expected the promoted booking to still occupy 20 CBM, got %.1f", voyage.UsedCapacity)
	}
}

// TestPromotedAfterCancellationGetsFreshDepositWindow covers the other path that
// promotes the waitlist: an explicit cancellation.
func TestPromotedAfterCancellationGetsFreshDepositWindow(t *testing.T) {
	clock := testClock()
	st := store.New(clock)
	bs := NewBookingService(st)
	seedCustomer(t, st, "cust_first", 5)
	seedCustomer(t, st, "cust_queued", 9)
	seedVoyage(t, st, "vy1", 20, clock.Now().Add(240*time.Hour), "")

	ctx := context.Background()
	first := submitAndAllocate(t, bs, "first", "cust_first", "vy1", 20)
	queued := submitAndAllocate(t, bs, "queued", "cust_queued", "vy1", 20)

	// The queue waits nine hours before the holder walks away.
	clock.Advance(9 * time.Hour)
	_, promotion, err := bs.CancelBooking(ctx, first.ID)
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if len(promotion.Allocated) != 1 || promotion.Allocated[0] != queued.ID {
		t.Fatalf("expected the queued booking promoted, got %v", promotion.Allocated)
	}

	promoted, _ := bs.GetBooking(ctx, queued.ID)
	if promoted.DepositDeadline == nil || !promoted.DepositDeadline.After(clock.Now()) {
		t.Fatalf("promoted booking must get a future deposit deadline, got %v", promoted.DepositDeadline)
	}
	if _, err := bs.PayDeposit(ctx, promoted.ID); err != nil {
		t.Fatalf("promoted booking must be able to pay its deposit: %v", err)
	}
}

// TestDepositRejectedAfterWindowLapses keeps the genuine late-payment rejection
// covered so the fix cannot simply drop the deadline check.
func TestDepositRejectedAfterWindowLapses(t *testing.T) {
	clock := testClock()
	st := store.New(clock)
	bs := NewBookingService(st)
	seedCustomer(t, st, "cust1", 7)
	seedVoyage(t, st, "vy1", 100, clock.Now().Add(240*time.Hour), "")

	ctx := context.Background()
	b := submitAndAllocate(t, bs, "late", "cust1", "vy1", 10)
	if b.Status != domain.StatusSpaceLocked {
		t.Fatalf("expected space_locked, got %s", b.Status)
	}

	// Exactly on the deadline the payment is still accepted.
	clock.Advance(time.Duration(domain.DepositDeadlineHours) * time.Hour)
	if b.IsDepositOverdue(clock.Now()) {
		t.Fatal("a booking exactly on its deadline is not yet overdue")
	}

	// One second later it is too late.
	clock.Advance(time.Second)
	if !b.IsDepositOverdue(clock.Now()) {
		t.Fatal("expected the booking overdue one second past the deadline")
	}
	if _, err := bs.PayDeposit(ctx, b.ID); err == nil {
		t.Fatal("expected a late deposit payment to be rejected")
	}
}
