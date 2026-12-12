package seatly

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func fixture(t *testing.T) (*App, *time.Time, int64) {
	t.Helper()
	a, err := Open(filepath.Join(t.TempDir(), "seat-test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.DB.Close() })
	now := time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	a.Now = func() time.Time { return now }
	var organizer int64
	if err = a.DB.QueryRow("SELECT id FROM users WHERE email='organizer@seatly.test'").Scan(&organizer); err != nil {
		t.Fatal(err)
	}
	return a, &now, organizer
}
func customer(t *testing.T, a *App, email string) int64 {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("Customer@123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	r, err := a.DB.Exec("INSERT INTO users(email,password_hash,role) VALUES(?,?,'CUSTOMER')", email, string(hash))
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	return id
}
func event(t *testing.T, a *App, owner int64, start time.Time) int64 {
	t.Helper()
	id, err := a.CreateEvent(owner, "A great show", "City Hall", start, [3]int64{120000, 80000, 50000})
	if err != nil {
		t.Fatal(err)
	}
	return id
}
func mustHold(t *testing.T, a *App, uid, eid int64, seats ...string) int64 {
	t.Helper()
	id, err := a.Hold(uid, eid, seats)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
func mustConfirm(t *testing.T, a *App, uid, hid int64) Booking {
	t.Helper()
	b, err := a.Confirm(uid, hid)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestFeeRefundMath(t *testing.T) {
	for _, tc := range []struct {
		paise int64
		text  string
	}{{120000, "₹1,200.00"}, {360000, "₹3,600.00"}, {18000, "₹180.00"}, {378000, "₹3,780.00"}, {123456789, "₹12,34,567.89"}} {
		if got := FormatMoney(tc.paise); got != tc.text {
			t.Errorf("FormatMoney(%d)=%s want %s", tc.paise, got, tc.text)
		}
	}
	for _, tc := range []struct{ tickets, fee int64 }{{0, 0}, {1, 0}, {10, 1}, {30, 2}, {360000, 18000}} {
		if got := Fee(tc.tickets); got != tc.fee {
			t.Errorf("Fee(%d)=%d; want %d", tc.tickets, got, tc.fee)
		}
	}
	for _, tc := range []struct {
		tickets int64
		hours   time.Duration
		want    int64
		blocked bool
	}{
		{360000, 49 * time.Hour, 360000, false}, {360000, 48 * time.Hour, 360000, false},
		{360000, 30 * time.Hour, 180000, false}, {3, 30 * time.Hour, 2, false},
		{360000, 24 * time.Hour, 180000, false}, {360000, 24*time.Hour - time.Second, 0, true},
	} {
		got, err := Refund(tc.tickets, tc.hours)
		if tc.blocked {
			if !errors.Is(err, errTooLate) {
				t.Errorf("expected too_late_to_cancel: %v", err)
			}
		} else if err != nil || got != tc.want {
			t.Errorf("Refund(%d,%s)=%d,%v want %d", tc.tickets, tc.hours, got, err, tc.want)
		}
	}
}
func TestTwentyCustomersRaceOneSeat(t *testing.T) {
	a, now, owner := fixture(t)
	eid := event(t, a, owner, now.Add(72*time.Hour))
	ids := make([]int64, 20)
	for i := range ids {
		ids[i] = customer(t, a, fmt.Sprintf("race%d@test.local", i))
	}
	results := make(chan error, 20)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(uid int64) { defer wg.Done(); <-start; _, err := a.Hold(uid, eid, []string{"A1"}); results <- err }(id)
	}
	close(start)
	wg.Wait()
	close(results)
	success, taken := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, errSeatTaken) {
			taken++
		} else {
			t.Fatalf("unexpected hold error: %v", err)
		}
	}
	if success != 1 || taken != 19 {
		t.Fatalf("success=%d seat_taken=%d; want 1 and 19", success, taken)
	}
	seats, err := a.Seats(eid)
	if err != nil {
		t.Fatal(err)
	}
	if seats[0].State != "held" {
		t.Fatalf("A1 state %q", seats[0].State)
	}
}
func TestHoldExpiryAndLimits(t *testing.T) {
	a, now, owner := fixture(t)
	one := customer(t, a, "one@test.local")
	two := customer(t, a, "two@test.local")
	eid := event(t, a, owner, now.Add(72*time.Hour))
	other := event(t, a, owner, now.Add(72*time.Hour))
	if _, err := a.Hold(one, eid, []string{"A1", "A2", "A3", "A4", "A5", "A6", "A7"}); !errors.Is(err, errInvalid) {
		t.Fatalf("seven seats: %v", err)
	}
	if _, err := a.Hold(one, eid, []string{"A1", "A1"}); !errors.Is(err, errInvalid) {
		t.Fatalf("duplicate seat: %v", err)
	}
	if _, err := a.Hold(one, eid, []string{"K1"}); !errors.Is(err, errInvalid) {
		t.Fatalf("invalid seat: %v", err)
	}
	first := mustHold(t, a, one, eid, "A1")
	claim := a.DB.QueryRow("SELECT seat_id FROM seat_claims WHERE hold_id=?", first)
	var seatID int64
	if err := claim.Scan(&seatID); err != nil {
		t.Fatal(err)
	}
	r, err := a.DB.Exec("INSERT INTO holds(user_id,event_id,expires_at) VALUES(?,?,?)", two, eid, now.Add(10*time.Minute).Unix())
	if err != nil {
		t.Fatal(err)
	}
	otherHold, _ := r.LastInsertId()
	if _, err := a.DB.Exec("INSERT INTO seat_claims(seat_id,hold_id) VALUES(?,?)", seatID, otherHold); err == nil {
		t.Fatal("database allowed a second claim on the same seat")
	}
	if _, err := a.Hold(two, eid, []string{"A1"}); !errors.Is(err, errSeatTaken) {
		t.Fatalf("already held: %v", err)
	}
	if _, err := a.Hold(two, other, []string{"A1"}); err != nil {
		t.Fatalf("different event seat must be independent: %v", err)
	}
	*now = now.Add(10 * time.Minute)
	second := mustHold(t, a, two, eid, "A1")
	if first == second {
		t.Fatal("expired hold reused")
	}
	if _, err := a.Confirm(one, first); err == nil {
		t.Fatal("expired hold confirmed")
	}
	b := mustConfirm(t, a, two, second)
	if b.TicketPaise != 120000 {
		t.Fatalf("wrong seat price %d", b.TicketPaise)
	}
	if _, err := a.Hold(one, eid, []string{"A1"}); !errors.Is(err, errSeatTaken) {
		t.Fatalf("already booked: %v", err)
	}
}
func TestBookingPriceStartAndCancelWindows(t *testing.T) {
	for _, tc := range []struct {
		name    string
		hours   time.Duration
		want    int64
		blocked bool
	}{
		{"at48", 48 * time.Hour, 360000, false}, {"at30", 30 * time.Hour, 180000, false},
		{"at24", 24 * time.Hour, 180000, false}, {"under24", 23*time.Hour + 59*time.Minute, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, now, owner := fixture(t)
			one := customer(t, a, "owner@test.local")
			two := customer(t, a, "other@test.local")
			eid := event(t, a, owner, now.Add(72*time.Hour))
			hold := mustHold(t, a, one, eid, "A1", "A2", "A3")
			if _, err := a.Confirm(two, hold); !errors.Is(err, errNotFound) {
				t.Fatalf("another customer confirmed hold: %v", err)
			}
			b := mustConfirm(t, a, one, hold)
			if b.TicketPaise != 360000 || b.FeePaise != 18000 || b.TotalPaise != 378000 {
				t.Fatalf("booking amounts: %+v", b)
			}
			*now = now.Add(72*time.Hour - tc.hours)
			if _, err := a.Cancel(two, b.ID); !errors.Is(err, errForbidden) {
				t.Fatalf("another customer cancelled: %v", err)
			}
			refund, err := a.Cancel(one, b.ID)
			if tc.blocked {
				if !errors.Is(err, errTooLate) {
					t.Fatalf("late cancel: %v", err)
				}
				return
			}
			if err != nil || refund != tc.want {
				t.Fatalf("refund=%d error=%v; want %d", refund, err, tc.want)
			}
			bookings, err := a.Bookings(one, false, 0)
			if err != nil || len(bookings) != 1 || bookings[0].RefundPaise != tc.want {
				t.Fatalf("bookings=%+v err=%v", bookings, err)
			}
			m, err := a.OrganizerMetrics(owner, eid)
			if err != nil || m.SeatsSold != 0 || m.RevenuePaise != 378000-tc.want {
				t.Fatalf("metrics=%+v err=%v", m, err)
			}
			if _, err := a.Cancel(one, b.ID); err == nil {
				t.Fatal("cancelled twice")
			}
			if _, err := a.Hold(two, eid, []string{"A1"}); err != nil {
				t.Fatalf("cancelled seat not released: %v", err)
			}
		})
	}
	a, now, owner := fixture(t)
	one := customer(t, a, "late@test.local")
	eid := event(t, a, owner, now.Add(5*time.Minute))
	hold := mustHold(t, a, one, eid, "B1")
	*now = now.Add(5 * time.Minute)
	if _, err := a.Hold(one, eid, []string{"B2"}); !errors.Is(err, errStarted) {
		t.Fatalf("hold after start: %v", err)
	}
	if _, err := a.Confirm(one, hold); !errors.Is(err, errStarted) {
		t.Fatalf("confirm after start: %v", err)
	}
}
func apiRequest(h http.Handler, method, path string, body any, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	var data []byte
	if body != nil {
		data, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	out := httptest.NewRecorder()
	h.ServeHTTP(out, req)
	return out
}
func apiLogin(t *testing.T, h http.Handler, email, password string) (*http.Cookie, string) {
	t.Helper()
	w := apiRequest(h, "POST", "/api/login", map[string]string{"email": email, "password": password}, nil, "")
	if w.Code != 200 {
		t.Fatalf("login: %d %s", w.Code, w.Body.String())
	}
	var response struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	cookie := w.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie flags: %+v", cookie)
	}
	return cookie, response.CSRF
}
func TestAPIFlowsAndAuthorization(t *testing.T) {
	a, now, _ := fixture(t)
	h := a.Handler()
	admin, adminCSRF := apiLogin(t, h, "organizer@seatly.test", "Organizer@123")
	eventPayload := map[string]any{"title": "Dance night", "venue": "Hall", "starts_at": now.Add(72 * time.Hour).Format(time.RFC3339), "premium_paise": 120000, "standard_paise": 80000, "economy_paise": 50000}
	w := apiRequest(h, "POST", "/api/events", eventPayload, admin, adminCSRF)
	if w.Code != 201 {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var created struct {
		ID int64 `json:"id"`
	}
	json.Unmarshal(w.Body.Bytes(), &created)
	w = apiRequest(h, "POST", "/api/signup", map[string]string{"email": "customer@test.local", "password": "Customer@123"}, nil, "")
	if w.Code != 200 {
		t.Fatalf("signup: %d %s", w.Code, w.Body.String())
	}
	var joined struct {
		CSRF string `json:"csrf_token"`
	}
	json.Unmarshal(w.Body.Bytes(), &joined)
	cust := w.Result().Cookies()[0]
	w = apiRequest(h, "POST", "/api/events", eventPayload, cust, joined.CSRF)
	if w.Code != 403 || !strings.Contains(w.Body.String(), `"error":"forbidden"`) {
		t.Fatalf("customer create: %d %s", w.Code, w.Body.String())
	}
	holdPath := fmt.Sprintf("/api/events/%d/holds", created.ID)
	w = apiRequest(h, "POST", holdPath, map[string]any{"seats": []string{"A1", "A2", "A3"}}, cust, "")
	if w.Code != 403 {
		t.Fatalf("csrf not required: %d", w.Code)
	}
	w = apiRequest(h, "POST", holdPath, map[string]any{"seats": []string{"A1", "A2", "A3"}}, cust, joined.CSRF)
	if w.Code != 201 {
		t.Fatalf("hold: %d %s", w.Code, w.Body.String())
	}
	var held struct {
		HoldID int64 `json:"hold_id"`
	}
	json.Unmarshal(w.Body.Bytes(), &held)
	w = apiRequest(h, "POST", holdPath, map[string]any{"seats": []string{"A1"}}, cust, joined.CSRF)
	if w.Code != 409 || strings.TrimSpace(w.Body.String()) != `{"error":"seat_taken"}` {
		t.Fatalf("collision: %d %s", w.Code, w.Body.String())
	}
	w = apiRequest(h, "GET", fmt.Sprintf("/checkout/%d", held.HoldID), nil, cust, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "₹3,780.00") {
		t.Fatalf("checkout summary: %d %s", w.Code, w.Body.String())
	}
	w = apiRequest(h, "POST", fmt.Sprintf("/api/holds/%d/confirm", held.HoldID), nil, cust, joined.CSRF)
	if w.Code != 201 {
		t.Fatalf("confirm: %d %s", w.Code, w.Body.String())
	}
	var b Booking
	json.Unmarshal(w.Body.Bytes(), &b)
	if b.TicketPaise != 360000 || b.FeePaise != 18000 || b.TotalPaise != 378000 {
		t.Fatalf("amounts: %+v", b)
	}
	w = apiRequest(h, "GET", fmt.Sprintf("/api/organizer/events/%d", created.ID), nil, admin, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"seats_sold":3`) {
		t.Fatalf("organizer report: %d %s", w.Code, w.Body.String())
	}
	w = apiRequest(h, "GET", "/events/"+fmt.Sprint(created.ID), nil, cust, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Seat guide") {
		t.Fatalf("HTML event page: %d %s", w.Code, w.Body.String())
	}
	*now = now.Add(42 * time.Hour)
	w = apiRequest(h, "POST", fmt.Sprintf("/api/bookings/%d/cancel", b.ID), nil, cust, joined.CSRF)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"refund_paise":180000`) {
		t.Fatalf("cancel: %d %s", w.Code, w.Body.String())
	}
}
