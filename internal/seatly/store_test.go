package seatly

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testApp(t *testing.T) (*App, *atomic.Int64) {
	t.Helper()
	a, err := Open(filepath.Join(t.TempDir(), "seatly.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	clock := &atomic.Int64{}
	clock.Store(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC).Unix())
	a.Now = func() time.Time { return time.Unix(clock.Load(), 0).UTC() }
	return a, clock
}
func customer(t *testing.T, a *App, name string) (User, string, string) {
	t.Helper()
	email := name + "@example.test"
	if err := a.Register(email, "password123"); err != nil {
		t.Fatal(err)
	}
	u, c, csrf, err := a.Login(email, "password123")
	if err != nil {
		t.Fatal(err)
	}
	return u, c, csrf
}
func organizer(t *testing.T, a *App) User {
	t.Helper()
	u, _, _, err := a.Login("organizer@seatly.test", "Organizer@123")
	if err != nil {
		t.Fatal(err)
	}
	return u
}
func event(t *testing.T, a *App, start time.Time) int64 {
	t.Helper()
	id, err := a.CreateEvent(organizer(t, a), Event{Title: "Concert", Venue: "Arena", StartAt: start.Unix(), Premium: 120000, Standard: 80000, Economy: 40000})
	if err != nil {
		t.Fatal(err)
	}
	return id
}
func seat(row string, n int) Seat { return Seat{Row: row, Number: n} }
func TestMoneyAndRefund(t *testing.T) {
	tickets := int64(3 * 120000)
	if tickets != 360000 || Fee(tickets) != 18000 || tickets+Fee(tickets) != 378000 {
		t.Fatal("three premium seat example incorrect")
	}
	for _, tc := range []struct {
		ticket  int64
		hours   int
		want    int64
		invalid bool
	}{{101, 48, 101, false}, {101, 30, 51, false}, {360000, 30, 180000, false}, {101, 24, 51, false}, {101, 23, 0, true}, {1, 30, 1, false}} {
		got, err := Refund(tc.ticket, time.Duration(tc.hours)*time.Hour)
		if got != tc.want || (err != nil) != tc.invalid {
			t.Errorf("Refund(%d,%dh) = %d, %v; want %d, invalid %v", tc.ticket, tc.hours, got, err, tc.want, tc.invalid)
		}
	}
	if money(360000) != "₹3,600.00" || money(18000) != "₹180.00" || money(378000) != "₹3,780.00" {
		t.Fatal("displayed money does not match worked example")
	}
	if Fee(10) != 1 || Fee(9) != 0 || Fee(30) != 2 {
		t.Fatal("fee half-up rounding incorrect")
	}
}
func apiRequest(a *App, method, url string, payload any, cookie, csrf string) *httptest.ResponseRecorder {
	var body bytes.Buffer
	if payload != nil {
		_ = json.NewEncoder(&body).Encode(payload)
	}
	r := httptest.NewRequest(method, url, &body)
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: "seatly_session", Value: cookie})
	}
	if csrf != "" {
		r.Header.Set("X-CSRF-Token", csrf)
	}
	w := httptest.NewRecorder()
	a.Router().ServeHTTP(w, r)
	return w
}
func assertError(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status || w.Body.String() != fmt.Sprintf("{\"error\":%q}\n", code) {
		t.Fatalf("got %d %s, want %d %s", w.Code, w.Body.String(), status, code)
	}
}
func TestConcurrentSeatClaims(t *testing.T) {
	a, clock := testApp(t)
	id := event(t, a, time.Unix(clock.Load(), 0).Add(72*time.Hour))
	type result struct {
		code int
		body string
	}
	out := make(chan result, 20)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		_, c, csrf := customer(t, a, fmt.Sprintf("buyer%d", i))
		wg.Add(1)
		go func() {
			defer wg.Done()
			w := apiRequest(a, "POST", fmt.Sprintf("/api/events/%d/holds", id), map[string]any{"seats": []Seat{seat("A", 1)}}, c, csrf)
			out <- result{w.Code, w.Body.String()}
		}()
	}
	wg.Wait()
	close(out)
	wins := 0
	conflicts := 0
	for r := range out {
		switch r.code {
		case 201:
			wins++
		case 409:
			if r.body != "{\"error\":\"seat_taken\"}\n" {
				t.Errorf("unexpected conflict: %s", r.body)
			}
			conflicts++
		default:
			t.Errorf("unexpected status %d: %s", r.code, r.body)
		}
	}
	if wins != 1 || conflicts != 19 {
		t.Fatalf("wins=%d conflicts=%d", wins, conflicts)
	}
}
func TestExpiryAndBookingConstraints(t *testing.T) {
	a, clock := testApp(t)
	start := time.Unix(clock.Load(), 0).Add(72 * time.Hour)
	id := event(t, a, start)
	u, _, _ := customer(t, a, "first")
	v, _, _ := customer(t, a, "second")
	if _, err := a.Hold(u, id, []Seat{seat("A", 1), seat("A", 1)}); err != ErrInvalid {
		t.Fatalf("duplicate seat: %v", err)
	}
	seven := []Seat{}
	for i := 1; i <= 7; i++ {
		seven = append(seven, seat("A", i))
	}
	if _, err := a.Hold(u, id, seven); err != ErrInvalid {
		t.Fatalf("seven seats: %v", err)
	}
	b, err := a.Hold(u, id, []Seat{seat("A", 1), seat("A", 2), seat("A", 3)})
	if err != nil {
		t.Fatal(err)
	}
	if b.Ticket != 360000 || b.Fee != 18000 || b.Total != 378000 {
		t.Fatalf("booking amounts: %+v", b)
	}
	if _, err = a.Hold(v, id, []Seat{seat("A", 3), seat("B", 3)}); err != ErrTaken {
		t.Fatalf("seat taken: %v", err)
	}
	// The failed multi-seat claim must roll back both the new booking and its first seat.
	if _, err = a.Hold(v, id, []Seat{seat("B", 3)}); err != nil {
		t.Fatalf("partial claim leaked: %v", err)
	}
	clock.Add(int64(10 * time.Minute / time.Second))
	bookings, err := a.Bookings(u)
	if err != nil || len(bookings) != 1 || bookings[0].Status != "EXPIRED" {
		t.Fatalf("booking should show expired hold: %+v, %v", bookings, err)
	}
	if _, err = a.Confirm(u, b.ID); err != ErrExpired {
		t.Fatalf("expired hold confirmed: %v", err)
	}
	if _, err = a.Hold(v, id, []Seat{seat("A", 1)}); err != nil {
		t.Fatalf("expired seat not released: %v", err)
	}
	clock.Store(start.Unix())
	if _, err = a.Hold(u, id, []Seat{seat("A", 5)}); err != ErrStarted {
		t.Fatalf("hold after start: %v", err)
	}
}
func TestCancelWindowsAndOwnership(t *testing.T) {
	for _, tc := range []struct {
		name   string
		hours  int
		want   int64
		denied bool
	}{{"early", 48, 120000, false}, {"middle", 30, 60000, false}, {"boundary", 24, 60000, false}, {"late", 23, 0, true}} {
		t.Run(tc.name, func(t *testing.T) {
			a, clock := testApp(t)
			start := time.Unix(clock.Load(), 0).Add(72 * time.Hour)
			id := event(t, a, start)
			u, _, _ := customer(t, a, "owner")
			v, _, _ := customer(t, a, "stranger")
			b, err := a.Hold(u, id, []Seat{seat("A", 1)})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = a.Confirm(v, b.ID); err != ErrForbidden {
				t.Fatalf("another customer's confirm: %v", err)
			}
			if _, err = a.Confirm(u, b.ID); err != nil {
				t.Fatal(err)
			}
			if _, err = a.Cancel(v, b.ID); err != ErrForbidden {
				t.Fatalf("another customer's cancel: %v", err)
			}
			clock.Store(start.Add(-time.Duration(tc.hours) * time.Hour).Unix())
			cancelled, err := a.Cancel(u, b.ID)
			if tc.denied {
				if err != ErrTooLate {
					t.Fatalf("late cancel: %v", err)
				}
				if _, err = a.Hold(v, id, []Seat{seat("A", 1)}); err != ErrTaken {
					t.Fatalf("seat unexpectedly freed: %v", err)
				}
				return
			}
			if err != nil || cancelled.Refund != tc.want {
				t.Fatalf("cancel: %+v %v, want refund %d", cancelled, err, tc.want)
			}
			if _, err = a.Hold(v, id, []Seat{seat("A", 1)}); err != nil {
				t.Fatalf("cancel did not release seat: %v", err)
			}
			rep, err := a.Report(organizer(t, a), id)
			if err != nil || rep.SeatsSold != 0 || rep.Revenue != b.Total-tc.want {
				t.Fatalf("report: %+v %v", rep, err)
			}
		})
	}
}
func TestAPIAuthAndRoles(t *testing.T) {
	a, clock := testApp(t)
	id := event(t, a, time.Unix(clock.Load(), 0).Add(72*time.Hour))
	u, c, csrf := customer(t, a, "buyer")
	if u.Role != "CUSTOMER" {
		t.Fatal(u)
	}
	url := fmt.Sprintf("/api/events/%d/holds", id)
	data := map[string]any{"customer_id": 999, "seats": []Seat{seat("A", 1)}}
	assertError(t, apiRequest(a, "POST", url, data, c, csrf), 400, "invalid_request")
	assertError(t, apiRequest(a, "POST", url, map[string]any{"seats": []Seat{seat("A", 1)}}, c, ""), 403, "forbidden")
	org, orgCookie, orgCSRF, err := a.Login("organizer@seatly.test", "Organizer@123")
	if err != nil || org.Role != "ORGANIZER" {
		t.Fatal(err)
	}
	assertError(t, apiRequest(a, "POST", url, map[string]any{"seats": []Seat{seat("A", 1)}}, orgCookie, orgCSRF), 403, "forbidden")
	assertError(t, apiRequest(a, "GET", fmt.Sprintf("/api/organizer/events/%d/report", id), nil, c, csrf), 403, "forbidden")
	w := apiRequest(a, "GET", fmt.Sprintf("/api/organizer/events/%d/report", id), nil, orgCookie, orgCSRF)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = apiRequest(a, "POST", url, map[string]any{"seats": []Seat{seat("A", 1)}}, c, csrf)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var b Booking
	if err = json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	w = apiRequest(a, "POST", fmt.Sprintf("/api/bookings/%d/confirm", b.ID), nil, c, csrf)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = apiRequest(a, "GET", "/api/bookings", nil, c, csrf)
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("CONFIRMED")) {
		t.Fatal(w.Code, w.Body.String())
	}
}
func TestExistingDatabaseKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.db")
	b, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = b.Register("keep@example.test", "password123"); err != nil {
		t.Fatal(err)
	}
	b.Close()
	b, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	_, _, _, err = b.Login("keep@example.test", "password123")
	if err != nil {
		t.Fatal(err)
	}
}

func TestThreePremiumSeatsCancelThirtyHoursBeforeStart(t *testing.T) {
	a, clock := testApp(t)
	start := time.Unix(clock.Load(), 0).Add(72 * time.Hour)
	eventID := event(t, a, start)
	u, _, _ := customer(t, a, "example")
	b, err := a.Hold(u, eventID, []Seat{seat("A", 1), seat("B", 2), seat("C", 3)})
	if err != nil || b.Ticket != 360000 || b.Fee != 18000 || b.Total != 378000 {
		t.Fatalf("3 premium seats: %+v, %v", b, err)
	}
	if _, err = a.Confirm(u, b.ID); err != nil {
		t.Fatal(err)
	}
	clock.Store(start.Add(-30 * time.Hour).Unix())
	b, err = a.Cancel(u, b.ID)
	if err != nil || b.Refund != 180000 {
		t.Fatalf("expected ₹1,800 ticket refund: %+v, %v", b, err)
	}
}

func TestConfirmAfterEventStarts(t *testing.T) {
	a, clock := testApp(t)
	start := time.Unix(clock.Load(), 0).Add(5 * time.Minute)
	id := event(t, a, start)
	u, _, _ := customer(t, a, "lateconfirm")
	b, err := a.Hold(u, id, []Seat{seat("D", 1)})
	if err != nil {
		t.Fatal(err)
	}
	clock.Store(start.Unix())
	if _, err = a.Confirm(u, b.ID); err != ErrStarted {
		t.Fatalf("expected event_started for unexpired hold after start, got %v", err)
	}
}

func TestRenderedPagesAndSameOrigin(t *testing.T) {
	a, clock := testApp(t)
	eventID := event(t, a, time.Unix(clock.Load(), 0).Add(72*time.Hour))
	for _, path := range []string{"/", "/signup", "/login", fmt.Sprintf("/events/%d", eventID)} {
		w := apiRequest(a, "GET", path, nil, "", "")
		if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("Seatly")) {
			t.Errorf("GET %s: %d %s", path, w.Code, w.Body.String())
		}
	}
	u, cookie, csrf := customer(t, a, "pagevisitor")
	b, err := a.Hold(u, eventID, []Seat{seat("A", 2)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Confirm(u, b.ID); err != nil {
		t.Fatal(err)
	}
	_, orgCookie, _, err := a.Login("organizer@seatly.test", "Organizer@123")
	if err != nil {
		t.Fatal(err)
	}
	for _, page := range []struct{ path, cookie, text string }{
		{"/my-bookings", cookie, "A2"},
		{"/organizer", orgCookie, "Create an event"},
		{fmt.Sprintf("/organizer/events/%d", eventID), orgCookie, "SEATS SOLD"},
	} {
		response := apiRequest(a, "GET", page.path, nil, page.cookie, csrf)
		if response.Code != 200 || !bytes.Contains(response.Body.Bytes(), []byte(page.text)) {
			t.Errorf("GET %s: %d %s", page.path, response.Code, response.Body.String())
		}
	}
	r := httptest.NewRequest("POST", "/login", bytes.NewBufferString("email=organizer%40seatly.test&password=Organizer%40123"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Origin", "https://untrusted.test")
	w := httptest.NewRecorder()
	a.Router().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("cross-site login allowed: %d", w.Code)
	}
}
