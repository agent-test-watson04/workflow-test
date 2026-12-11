package shiftly

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func fixture(t *testing.T) (*sql.DB, *Server) {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err = Seed(db); err != nil {
		t.Fatal(err)
	}
	return db, &Server{DB: db, secret: []byte("test-only-secret-of-at-least-32-chars")}
}
func request(t *testing.T, h http.Handler, method, path, token string, v any) (int, map[string]any) {
	t.Helper()
	var data []byte
	if v != nil {
		data, _ = json.Marshal(v)
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(data))
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	out := map[string]any{}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s: %s", method, path, w.Body.String())
	}
	return w.Code, out
}
func bearer(t *testing.T, s *Server, email string) string {
	t.Helper()
	var id int64
	if err := s.DB.QueryRow(`SELECT id FROM users WHERE email=?`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	tok, err := s.token(id)
	if err != nil {
		t.Fatal(err)
	}
	return tok
}
func addShift(t *testing.T, db *sql.DB, start time.Time, hours int, rate int64) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO shifts(starts_at,ends_at,role,rate_paise) VALUES(?,?,?,?)`, start.UTC().Format(clock), start.Add(time.Duration(hours)*time.Hour).UTC().Format(clock), "Floor", rate)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}
func addClaim(t *testing.T, db *sql.DB, shift, staff int64, status string) int64 {
	t.Helper()
	res, err := db.Exec(`INSERT INTO claims(shift_id,staff_id,status,created_at) VALUES(?,?,?,?)`, shift, staff, status, time.Now().UTC().Format(clock))
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}
func staffID(t *testing.T, db *sql.DB) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow(`SELECT id FROM users WHERE email='asha@shiftly.test'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
func code(t *testing.T, h http.Handler, manager string, id int64, expected string) {
	t.Helper()
	status, data := request(t, h, "POST", fmt.Sprintf("/api/claims/%d/approve", id), manager, nil)
	if data["error"] != expected || status != 409 {
		t.Fatalf("expected 409 %s, got %d %v", expected, status, data)
	}
}
func TestAuthorizationAndSignup(t *testing.T) {
	db, s := fixture(t)
	h := New(db, s.secret)
	staff := bearer(t, s, "asha@shiftly.test")
	manager := bearer(t, s, "manager@shiftly.test")
	if status, _ := request(t, h, "POST", "/api/shifts", staff, map[string]any{}); status != 403 {
		t.Fatalf("staff create: %d", status)
	}
	if status, _ := request(t, h, "GET", "/api/claims", "", nil); status != 401 {
		t.Fatalf("anonymous claims: %d", status)
	}
	if status, _ := request(t, h, "POST", "/api/shifts/1/claim", manager, nil); status != 403 {
		t.Fatalf("manager claim: %d", status)
	}
	status, data := request(t, h, "POST", "/api/auth/signup", "", map[string]any{"email": "new@shiftly.test", "password": "Password@123", "role": "MANAGER"})
	if status != 400 || data["error"] != "invalid_request" {
		t.Fatalf("role injection: %d %v", status, data)
	}
	status, data = request(t, h, "POST", "/api/auth/signup", "", map[string]string{"email": "new@shiftly.test", "password": "Password@123"})
	if status != 200 || data["user"].(map[string]any)["role"] != "STAFF" {
		t.Fatalf("signup: %d %v", status, data)
	}
	future := addShift(t, db, time.Now().Add(72*time.Hour), 8, 25000)
	var other int64
	if err := db.QueryRow(`SELECT id FROM users WHERE email='ravi@shiftly.test'`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	status, data = request(t, h, "POST", fmt.Sprintf("/api/shifts/%d/claim", future), staff, map[string]int64{"staff_id": other})
	if status != 201 {
		t.Fatalf("claim: %d %v", status, data)
	}
	var owner int64
	if err := db.QueryRow(`SELECT staff_id FROM claims WHERE shift_id=?`, future).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if owner != staffID(t, db) {
		t.Fatal("claim owner was taken from the request body")
	}
}
func TestApprovalOverlapAndLimit(t *testing.T) {
	db, s := fixture(t)
	h := New(db, s.secret)
	staff := staffID(t, db)
	manager := bearer(t, s, "manager@shiftly.test")
	base := time.Date(2026, 1, 5, 4, 0, 0, 0, time.UTC) // Monday 09:30 IST
	first := addShift(t, db, base, 8, 25000)
	addClaim(t, db, first, staff, "APPROVED")
	overlapping := addShift(t, db, base.Add(7*time.Hour), 4, 25000)
	id := addClaim(t, db, overlapping, staff, "PENDING")
	code(t, h, manager, id, "shift_overlap")
	// Week cap: 8 hours already worked, then 40 accepted, then 1 denied.
	long := addShift(t, db, base.Add(24*time.Hour), 24, 25000)
	addClaim(t, db, long, staff, "APPROVED")
	more := addShift(t, db, base.Add(48*time.Hour), 16, 25000)
	addClaim(t, db, more, staff, "APPROVED")
	excess := addShift(t, db, base.Add(96*time.Hour), 1, 25000)
	id = addClaim(t, db, excess, staff, "PENDING")
	code(t, h, manager, id, "weekly_limit")
	exact := WeeklyPay([]Shift{
		{ID: 1, StartsAt: base.Format(clock), EndsAt: base.Add(8 * time.Hour).Format(clock), RatePaise: 25000},
		{ID: 2, StartsAt: base.Add(24 * time.Hour).Format(clock), EndsAt: base.Add(48 * time.Hour).Format(clock), RatePaise: 25000},
		{ID: 3, StartsAt: base.Add(48 * time.Hour).Format(clock), EndsAt: base.Add(60 * time.Hour).Format(clock), RatePaise: 25000},
	}, weekKey(base))
	if exact.Minutes != 44*60 || exact.PayPaise != 1150000 {
		t.Fatalf("44h expected 1150000 paise: %+v", exact)
	}
}
func TestMidnightAndWeekBoundary(t *testing.T) {
	start := time.Date(2026, 1, 11, 17, 30, 0, 0, time.UTC) // Sunday 23:00 IST
	shift := Shift{StartsAt: start.Format(clock), EndsAt: start.Add(3 * time.Hour).Format(clock), RatePaise: 101}
	p := WeeklyPay([]Shift{shift}, weekKey(start))
	if p.Minutes != 180 || p.PayPaise != 303 {
		t.Fatalf("midnight pay: %+v", p)
	}
	if weekKey(start) == weekKey(start.Add(3*time.Hour)) {
		t.Fatal("test fixture must cross week")
	}
	if WeeklyPay([]Shift{shift}, weekKey(start.Add(3*time.Hour))).Minutes != 0 {
		t.Fatal("cross-midnight shift attributed to next week")
	}
	fraction := Shift{StartsAt: start.Format(clock), EndsAt: start.Add(time.Minute).Format(clock), RatePaise: 1}
	if WeeklyPay([]Shift{fraction}, weekKey(start)).PayPaise != 0 {
		t.Fatal("sub-half-paise rounding failed")
	}
	fraction.EndsAt = start.Add(30 * time.Minute).Format(clock)
	if WeeklyPay([]Shift{fraction}, weekKey(start)).PayPaise != 1 {
		t.Fatal("half-up rounding failed")
	}
}
func TestConcurrentClaims(t *testing.T) {
	db, s := fixture(t)
	h := New(db, s.secret)
	shift := addShift(t, db, time.Now().Add(48*time.Hour), 8, 25000)
	tokens := []string{bearer(t, s, "asha@shiftly.test"), bearer(t, s, "ravi@shiftly.test")}
	start := make(chan struct{})
	results := make(chan struct {
		status int
		body   map[string]any
	}, 2)
	var wg sync.WaitGroup
	for _, token := range tokens {
		wg.Add(1)
		go func(tok string) {
			defer wg.Done()
			<-start
			w := httptest.NewRecorder()
			r := httptest.NewRequest("POST", fmt.Sprintf("/api/shifts/%d/claim", shift), nil)
			r.Header.Set("Authorization", "Bearer "+tok)
			h.ServeHTTP(w, r)
			v := map[string]any{}
			_ = json.Unmarshal(w.Body.Bytes(), &v)
			results <- struct {
				status int
				body   map[string]any
			}{w.Code, v}
		}(token)
	}
	close(start)
	wg.Wait()
	close(results)
	wins, losses := 0, 0
	for result := range results {
		if result.status == 201 {
			wins++
		} else if result.status == 409 && result.body["error"] == "shift_taken" {
			losses++
		} else {
			t.Fatalf("unexpected claim response: %+v", result)
		}
	}
	if wins != 1 || losses != 1 {
		t.Fatalf("winners %d losers %d", wins, losses)
	}
}
func TestSeedIdempotent(t *testing.T) {
	db, _ := fixture(t)
	if err := Seed(db); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM shifts`).Scan(&count); err != nil || count != 10 {
		t.Fatalf("seed count %d %v", count, err)
	}
}

func TestApprovalReportsAndRejection(t *testing.T) {
	db, s := fixture(t)
	h := New(db, s.secret)
	staff := staffID(t, db)
	manager := bearer(t, s, "manager@shiftly.test")
	staffToken := bearer(t, s, "asha@shiftly.test")
	start := time.Date(2026, 1, 5, 4, 0, 0, 0, time.UTC)
	for day := 0; day < 5; day++ {
		shift := addShift(t, db, start.AddDate(0, 0, day), 8, 25000)
		claim := addClaim(t, db, shift, staff, "PENDING")
		status, data := request(t, h, "POST", fmt.Sprintf("/api/claims/%d/approve", claim), manager, nil)
		if status != 200 || data["status"] != "APPROVED" {
			t.Fatalf("approve: %d %v", status, data)
		}
	}
	payStatus, pay := request(t, h, "GET", "/api/my/pay?week=2026-W02", staffToken, nil)
	if payStatus != 200 || pay["minutes"] != float64(2400) || pay["pay_paise"] != float64(1000000) {
		t.Fatalf("staff pay: %d %v", payStatus, pay)
	}
	status, report := request(t, h, "GET", "/api/reports/weekly?week=2026-W02", manager, nil)
	if status != 200 {
		t.Fatalf("report: %d %v", status, report)
	}
	rows := report["staff"].([]any)
	found := false
	for _, raw := range rows {
		row := raw.(map[string]any)
		if row["email"] == "asha@shiftly.test" {
			found = true
			if row["pay_paise"] != pay["pay_paise"] {
				t.Fatalf("report cost differs from staff pay: %v %v", row, pay)
			}
		}
	}
	if !found {
		t.Fatal("staff missing from manager report")
	}
	future := addShift(t, db, time.Now().Add(48*time.Hour), 8, 25000)
	claim := addClaim(t, db, future, staff, "PENDING")
	status, _ = request(t, h, "DELETE", fmt.Sprintf("/api/shifts/%d", future), manager, nil)
	if status != 409 {
		t.Fatalf("deleted claimed shift: %d", status)
	}
	status, _ = request(t, h, "POST", fmt.Sprintf("/api/claims/%d/reject", claim), manager, nil)
	if status != 200 {
		t.Fatalf("reject: %d", status)
	}
	status, _ = request(t, h, "POST", fmt.Sprintf("/api/shifts/%d/claim", future), bearer(t, s, "ravi@shiftly.test"), nil)
	if status != 201 {
		t.Fatalf("rejected shift was not reopened: %d", status)
	}
}
