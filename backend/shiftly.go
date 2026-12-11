package shiftly

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
	"shiftly/migrations"
)

var ist = time.FixedZone("IST", 5*3600+30*60)

const clock = "2006-01-02T15:04:05Z"

type Shift struct {
	ID        int64  `json:"id"`
	StartsAt  string `json:"starts_at"`
	EndsAt    string `json:"ends_at"`
	Role      string `json:"role"`
	RatePaise int64  `json:"rate_paise"`
	Status    string `json:"status,omitempty"`
	StaffID   int64  `json:"staff_id,omitempty"`
}
type Claim struct {
	ID       int64  `json:"id"`
	ShiftID  int64  `json:"shift_id"`
	StaffID  int64  `json:"staff_id"`
	Email    string `json:"email"`
	Status   string `json:"status"`
	StartsAt string `json:"starts_at"`
	EndsAt   string `json:"ends_at"`
	Role     string `json:"role"`
}
type Person struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}
type WeekRow struct {
	StaffID  int64  `json:"staff_id"`
	Email    string `json:"email"`
	Minutes  int64  `json:"minutes"`
	PayPaise int64  `json:"pay_paise"`
}
type Pay struct {
	Week     string `json:"week"`
	Minutes  int64  `json:"minutes"`
	PayPaise int64  `json:"pay_paise"`
}
type Server struct {
	DB     *sql.DB
	secret []byte
}

func databasePath(path string) string {
	if path == "" {
		return "shiftly.db"
	}
	return path
}
func Connect(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", databasePath(path))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	if _, err = db.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		db.Close()
		return nil, err
	}
	// Pragmas are connection-local, so include them in every SQLite connection's DSN instead.
	db.Close()
	db, err = sql.Open("sqlite", databasePath(path)+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	return db, nil
}
func Open(path string) (*sql.DB, error) {
	path = databasePath(path)
	_, err := os.Stat(path)
	fresh := errors.Is(err, os.ErrNotExist)
	if err != nil && !fresh {
		return nil, err
	}
	db, err := Connect(path)
	if err != nil {
		return nil, err
	}
	if fresh {
		if err = migrations.Apply(db); err != nil {
			db.Close()
			return nil, err
		}
	} else {
		var count int
		err = db.QueryRow(`SELECT count(*) FROM schema_migrations`).Scan(&count)
		if err != nil || count < 1 {
			db.Close()
			return nil, fmt.Errorf("existing database needs migrations: run go run ./cmd/migrate")
		}
	}
	return db, nil
}
func Seed(db *sql.DB) error {
	users := []struct{ email, pass, role string }{
		{"manager@shiftly.test", "Manager@123", "MANAGER"},
		{"asha@shiftly.test", "Staff@123", "STAFF"},
		{"ravi@shiftly.test", "Staff@123", "STAFF"},
		{"neha@shiftly.test", "Staff@123", "STAFF"},
	}
	for _, u := range users {
		hash, err := bcrypt.GenerateFromPassword([]byte(u.pass), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		if _, err = db.Exec(`INSERT OR IGNORE INTO users(email,password_hash,role) VALUES(?,?,?)`, u.email, string(hash), u.role); err != nil {
			return err
		}
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM shifts`).Scan(&count); err != nil {
		return err
	}
	if count != 0 {
		return nil
	}
	now := time.Now().In(ist)
	monday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, ist).AddDate(0, 0, -(int(now.Weekday())+6)%7)
	for week := 0; week < 2; week++ {
		for day := 0; day < 5; day++ {
			start := monday.AddDate(0, 0, week*7+day).Add(9 * time.Hour).UTC()
			_, err := db.Exec(`INSERT INTO shifts(starts_at,ends_at,role,rate_paise) VALUES(?,?,?,?)`, start.Format(clock), start.Add(8*time.Hour).Format(clock), []string{"Barista", "Cashier", "Floor"}[day%3], 25000)
			if err != nil {
				return err
			}
		}
	}
	return nil
}
func New(db *sql.DB, secret []byte) http.Handler {
	s := &Server{DB: db, secret: secret}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/signup", s.auth(true))
	mux.HandleFunc("POST /api/auth/login", s.auth(false))
	mux.HandleFunc("GET /api/me", s.guard("", s.me))
	mux.HandleFunc("GET /api/shifts", s.guard("", s.listShifts))
	mux.HandleFunc("POST /api/shifts", s.guard("MANAGER", s.createShift))
	mux.HandleFunc("PUT /api/shifts/{id}", s.guard("MANAGER", s.changeShift))
	mux.HandleFunc("DELETE /api/shifts/{id}", s.guard("MANAGER", s.deleteShift))
	mux.HandleFunc("POST /api/shifts/{id}/claim", s.guard("STAFF", s.claimShift))
	mux.HandleFunc("GET /api/my/shifts", s.guard("STAFF", s.myShifts))
	mux.HandleFunc("GET /api/my/pay", s.guard("STAFF", s.myPay))
	mux.HandleFunc("GET /api/claims", s.guard("MANAGER", s.listClaims))
	mux.HandleFunc("POST /api/claims/{id}/approve", s.guard("MANAGER", s.decide(true)))
	mux.HandleFunc("POST /api/claims/{id}/reject", s.guard("MANAGER", s.decide(false)))
	mux.HandleFunc("GET /api/reports/weekly", s.guard("MANAGER", s.report))
	return mux
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, code string) {
	respond(w, status, map[string]string{"error": code})
}
func body(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 65537))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("extra JSON data")
	}
	return nil
}
func (s *Server) auth(signup bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var v struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if body(r, &v) != nil {
			fail(w, 400, "invalid_request")
			return
		}
		v.Email = strings.ToLower(strings.TrimSpace(v.Email))
		if !strings.Contains(v.Email, "@") || len(v.Email) > 254 || len(v.Password) < 8 || len(v.Password) > 72 {
			fail(w, 400, "invalid_credentials")
			return
		}
		var person Person
		if signup {
			hash, err := bcrypt.GenerateFromPassword([]byte(v.Password), bcrypt.DefaultCost)
			if err != nil {
				fail(w, 500, "internal_error")
				return
			}
			res, err := s.DB.Exec(`INSERT INTO users(email,password_hash,role) VALUES(?,?,'STAFF')`, v.Email, string(hash))
			if err != nil {
				fail(w, 409, "email_taken")
				return
			}
			person.ID, _ = res.LastInsertId()
			person.Email = v.Email
			person.Role = "STAFF"
		} else {
			var hash string
			err := s.DB.QueryRow(`SELECT id,email,role,password_hash FROM users WHERE email=?`, v.Email).Scan(&person.ID, &person.Email, &person.Role, &hash)
			if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(v.Password)) != nil {
				fail(w, 401, "invalid_credentials")
				return
			}
		}
		token, err := s.token(person.ID)
		if err != nil {
			fail(w, 500, "internal_error")
			return
		}
		respond(w, 200, map[string]any{"token": token, "user": person})
	}
}
func (s *Server) token(id int64) (string, error) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, err := json.Marshal(map[string]int64{"sub": id, "exp": time.Now().Add(24 * time.Hour).Unix()})
	if err != nil {
		return "", err
	}
	unsigned := header + "." + base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}
func (s *Server) identity(r *http.Request) (Person, error) {
	raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if raw == r.Header.Get("Authorization") {
		return Person{}, errors.New("no bearer")
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return Person{}, errors.New("bad token")
	}
	if parts[0] != base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`)) {
		return Person{}, errors.New("bad algorithm")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return Person{}, err
	}
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return Person{}, errors.New("bad signature")
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Person{}, err
	}
	var claims struct {
		Sub int64 `json:"sub"`
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(data, &claims) != nil || claims.Sub <= 0 || claims.Exp <= time.Now().Unix() {
		return Person{}, errors.New("expired or invalid token")
	}
	var p Person
	err = s.DB.QueryRowContext(r.Context(), `SELECT id,email,role FROM users WHERE id=?`, claims.Sub).Scan(&p.ID, &p.Email, &p.Role)
	return p, err
}

type userKey struct{}

func user(r *http.Request) Person { return r.Context().Value(userKey{}).(Person) }
func (s *Server) guard(role string, fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := s.identity(r)
		if err != nil {
			fail(w, 401, "unauthorized")
			return
		}
		if role != "" && p.Role != role {
			fail(w, 403, "forbidden")
			return
		}
		fn(w, r.WithContext(context.WithValue(r.Context(), userKey{}, p)))
	}
}
func (s *Server) me(w http.ResponseWriter, r *http.Request) { respond(w, 200, user(r)) }
func parseShift(r *http.Request) (Shift, error) {
	var input struct {
		StartsAt  string `json:"starts_at"`
		EndsAt    string `json:"ends_at"`
		Role      string `json:"role"`
		RatePaise int64  `json:"rate_paise"`
	}
	if err := body(r, &input); err != nil {
		return Shift{}, err
	}
	v := Shift{StartsAt: input.StartsAt, EndsAt: input.EndsAt, Role: input.Role, RatePaise: input.RatePaise}
	start, e1 := time.Parse(time.RFC3339, v.StartsAt)
	end, e2 := time.Parse(time.RFC3339, v.EndsAt)
	if e1 != nil || e2 != nil || !end.After(start) || end.Sub(start) > 24*time.Hour || start.Second() != 0 || end.Second() != 0 || start.Nanosecond() != 0 || end.Nanosecond() != 0 || strings.TrimSpace(v.Role) == "" || len(v.Role) > 80 || v.RatePaise <= 0 || v.RatePaise > 10000000 {
		return v, errors.New("invalid shift")
	}
	v.StartsAt = start.UTC().Format(clock)
	v.EndsAt = end.UTC().Format(clock)
	v.Role = strings.TrimSpace(v.Role)
	return v, nil
}
func (s *Server) createShift(w http.ResponseWriter, r *http.Request) {
	v, err := parseShift(r)
	if err != nil {
		fail(w, 400, "invalid_shift")
		return
	}
	res, err := s.DB.ExecContext(r.Context(), `INSERT INTO shifts(starts_at,ends_at,role,rate_paise) VALUES(?,?,?,?)`, v.StartsAt, v.EndsAt, v.Role, v.RatePaise)
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	v.ID, _ = res.LastInsertId()
	respond(w, 201, v)
}
func pathID(r *http.Request) (int64, error) {
	id, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, e
}
func (s *Server) changeShift(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, 400, "invalid_request")
		return
	}
	v, err := parseShift(r)
	if err != nil {
		fail(w, 400, "invalid_shift")
		return
	}
	s.modifyShift(w, r, id, &v)
}
func (s *Server) deleteShift(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, 400, "invalid_request")
		return
	}
	s.modifyShift(w, r, id, nil)
}
func (s *Server) modifyShift(w http.ResponseWriter, r *http.Request, id int64, v *Shift) {
	err := s.write(r.Context(), func(c *sql.Conn) error {
		var count int
		err := c.QueryRowContext(r.Context(), `SELECT count(*) FROM shifts WHERE id=? AND deleted_at IS NULL`, id).Scan(&count)
		if err != nil {
			return err
		}
		if count == 0 {
			return apiError{404, "not_found"}
		}
		err = c.QueryRowContext(r.Context(), `SELECT count(*) FROM claims WHERE shift_id=? AND status IN ('PENDING','APPROVED')`, id).Scan(&count)
		if err != nil {
			return err
		}
		if count != 0 {
			return apiError{409, "shift_has_claims"}
		}
		if v == nil {
			_, err = c.ExecContext(r.Context(), `UPDATE shifts SET deleted_at=? WHERE id=?`, time.Now().UTC().Format(clock), id)
		} else {
			_, err = c.ExecContext(r.Context(), `UPDATE shifts SET starts_at=?,ends_at=?,role=?,rate_paise=? WHERE id=?`, v.StartsAt, v.EndsAt, v.Role, v.RatePaise, id)
		}
		return err
	})
	if sendError(w, err) {
		return
	}
	if v == nil {
		respond(w, 200, map[string]bool{"deleted": true})
	} else {
		v.ID = id
		respond(w, 200, v)
	}
}
func (s *Server) listShifts(w http.ResponseWriter, r *http.Request) {
	query := `SELECT s.id,s.starts_at,s.ends_at,s.role,s.rate_paise,COALESCE(c.status,''),COALESCE(c.staff_id,0) FROM shifts s LEFT JOIN claims c ON c.shift_id=s.id AND c.status IN ('PENDING','APPROVED') WHERE s.deleted_at IS NULL`
	if user(r).Role == "STAFF" {
		query += ` AND c.id IS NULL AND s.starts_at >= ?`
	}
	query += ` ORDER BY s.starts_at,s.id`
	var rows *sql.Rows
	var err error
	if user(r).Role == "STAFF" {
		rows, err = s.DB.QueryContext(r.Context(), query, time.Now().UTC().Format(clock))
	} else {
		rows, err = s.DB.QueryContext(r.Context(), query)
	}
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	defer rows.Close()
	out := []Shift{}
	for rows.Next() {
		var v Shift
		if rows.Scan(&v.ID, &v.StartsAt, &v.EndsAt, &v.Role, &v.RatePaise, &v.Status, &v.StaffID) != nil {
			fail(w, 500, "internal_error")
			return
		}
		if v.Status == "" {
			v.Status = "OPEN"
		}
		out = append(out, v)
	}
	if rows.Err() != nil {
		fail(w, 500, "internal_error")
		return
	}
	respond(w, 200, out)
}
func (s *Server) myShifts(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT s.id,s.starts_at,s.ends_at,s.role,s.rate_paise,c.status FROM claims c JOIN shifts s ON s.id=c.shift_id WHERE c.staff_id=? AND c.status IN ('PENDING','APPROVED') ORDER BY s.starts_at`, user(r).ID)
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	defer rows.Close()
	out := []Shift{}
	for rows.Next() {
		var v Shift
		if rows.Scan(&v.ID, &v.StartsAt, &v.EndsAt, &v.Role, &v.RatePaise, &v.Status) != nil {
			fail(w, 500, "internal_error")
			return
		}
		out = append(out, v)
	}
	if rows.Err() != nil {
		fail(w, 500, "internal_error")
		return
	}
	respond(w, 200, out)
}

type apiError struct {
	status int
	code   string
}

func (e apiError) Error() string { return e.code }
func sendError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	var a apiError
	if errors.As(err, &a) {
		fail(w, a.status, a.code)
	} else {
		fail(w, 500, "internal_error")
	}
	return true
}

// write acquires a SQLite RESERVED lock before reading, making the checks and update atomic across processes.
func (s *Server) write(ctx context.Context, fn func(*sql.Conn) error) error {
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return err
	}
	defer conn.ExecContext(context.Background(), `ROLLBACK`)
	if err = fn(conn); err != nil {
		return err
	}
	_, err = conn.ExecContext(ctx, `COMMIT`)
	return err
}
func (s *Server) claimShift(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		fail(w, 400, "invalid_request")
		return
	}
	var claimID int64
	err = s.write(r.Context(), func(c *sql.Conn) error {
		var count int
		err := c.QueryRowContext(r.Context(), `SELECT count(*) FROM shifts WHERE id=? AND deleted_at IS NULL AND starts_at >= ?`, id, time.Now().UTC().Format(clock)).Scan(&count)
		if err != nil {
			return err
		}
		if count == 0 {
			return apiError{404, "not_found"}
		}
		err = c.QueryRowContext(r.Context(), `SELECT count(*) FROM claims WHERE shift_id=? AND status IN ('PENDING','APPROVED')`, id).Scan(&count)
		if err != nil {
			return err
		}
		if count != 0 {
			return apiError{409, "shift_taken"}
		}
		res, err := c.ExecContext(r.Context(), `INSERT INTO claims(shift_id,staff_id,status,created_at) VALUES(?,?,'PENDING',?)`, id, user(r).ID, time.Now().UTC().Format(clock))
		if err != nil {
			return err
		}
		claimID, _ = res.LastInsertId()
		return nil
	})
	if sendError(w, err) {
		return
	}
	respond(w, 201, map[string]any{"id": claimID, "status": "PENDING"})
}
func (s *Server) listClaims(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT c.id,c.shift_id,c.staff_id,u.email,c.status,s.starts_at,s.ends_at,s.role FROM claims c JOIN users u ON u.id=c.staff_id JOIN shifts s ON s.id=c.shift_id ORDER BY c.id DESC`)
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	defer rows.Close()
	out := []Claim{}
	for rows.Next() {
		var v Claim
		if rows.Scan(&v.ID, &v.ShiftID, &v.StaffID, &v.Email, &v.Status, &v.StartsAt, &v.EndsAt, &v.Role) != nil {
			fail(w, 500, "internal_error")
			return
		}
		out = append(out, v)
	}
	if rows.Err() != nil {
		fail(w, 500, "internal_error")
		return
	}
	respond(w, 200, out)
}
func (s *Server) decide(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r)
		if err != nil {
			fail(w, 400, "invalid_request")
			return
		}
		err = s.write(r.Context(), func(c *sql.Conn) error {
			var v Shift
			var staff int64
			var status string
			err := c.QueryRowContext(r.Context(), `SELECT c.staff_id,c.status,s.id,s.starts_at,s.ends_at,s.role,s.rate_paise FROM claims c JOIN shifts s ON s.id=c.shift_id WHERE c.id=?`, id).Scan(&staff, &status, &v.ID, &v.StartsAt, &v.EndsAt, &v.Role, &v.RatePaise)
			if errors.Is(err, sql.ErrNoRows) {
				return apiError{404, "not_found"}
			}
			if err != nil {
				return err
			}
			if status != "PENDING" {
				return apiError{409, "claim_decided"}
			}
			if approve {
				approved, err := approvedShifts(r.Context(), c, staff)
				if err != nil {
					return err
				}
				start, _ := time.Parse(clock, v.StartsAt)
				end, _ := time.Parse(clock, v.EndsAt)
				minutes := int64(end.Sub(start) / time.Minute)
				for _, a := range approved {
					as, _ := time.Parse(clock, a.StartsAt)
					ae, _ := time.Parse(clock, a.EndsAt)
					if start.Before(ae) && as.Before(end) {
						return apiError{409, "shift_overlap"}
					}
					if weekKey(as) == weekKey(start) {
						aeMinutes := int64(ae.Sub(as) / time.Minute)
						minutes += aeMinutes
					}
				}
				if minutes > 48*60 {
					return apiError{409, "weekly_limit"}
				}
			}
			next := "REJECTED"
			if approve {
				next = "APPROVED"
			}
			_, err = c.ExecContext(r.Context(), `UPDATE claims SET status=?,decided_at=? WHERE id=?`, next, time.Now().UTC().Format(clock), id)
			return err
		})
		if sendError(w, err) {
			return
		}
		status := "REJECTED"
		if approve {
			status = "APPROVED"
		}
		respond(w, 200, map[string]string{"status": status})
	}
}
func approvedShifts(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, staff int64) ([]Shift, error) {
	rows, err := q.QueryContext(ctx, `SELECT s.id,s.starts_at,s.ends_at,s.role,s.rate_paise FROM shifts s JOIN claims c ON c.shift_id=s.id WHERE c.staff_id=? AND c.status='APPROVED' ORDER BY s.starts_at,s.id`, staff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Shift{}
	for rows.Next() {
		var v Shift
		if err = rows.Scan(&v.ID, &v.StartsAt, &v.EndsAt, &v.Role, &v.RatePaise); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func weekKey(t time.Time) string { y, w := t.In(ist).ISOWeek(); return fmt.Sprintf("%04d-W%02d", y, w) }
func requestedWeek(r *http.Request) (string, error) {
	week := r.URL.Query().Get("week")
	if week == "" {
		return weekKey(time.Now()), nil
	}
	if len(week) != 8 || week[4] != '-' || week[5] != 'W' {
		return "", errors.New("invalid week")
	}
	year, e1 := strconv.Atoi(week[:4])
	num, e2 := strconv.Atoi(week[6:])
	if e1 != nil || e2 != nil || num < 1 || num > 53 || year < 1 || year > 9999 {
		return "", errors.New("invalid week")
	}
	jan4 := time.Date(year, 1, 4, 12, 0, 0, 0, ist)
	monday := jan4.AddDate(0, 0, -(int(jan4.Weekday())+6)%7+(num-1)*7)
	if weekKey(monday) != week {
		return "", errors.New("invalid week")
	}
	return week, nil
}

// WeeklyPay uses integer paise-minutes; the final weekly total is rounded half up.
func WeeklyPay(shifts []Shift, week string) Pay {
	ordered := append([]Shift(nil), shifts...)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].StartsAt == ordered[j].StartsAt {
			return ordered[i].ID < ordered[j].ID
		}
		return ordered[i].StartsAt < ordered[j].StartsAt
	})
	p := Pay{Week: week}
	var weighted int64
	for _, v := range ordered {
		start, e1 := time.Parse(clock, v.StartsAt)
		end, e2 := time.Parse(clock, v.EndsAt)
		if e1 != nil || e2 != nil || !end.After(start) || weekKey(start) != week {
			continue
		}
		mins := int64(end.Sub(start) / time.Minute)
		regular := min(mins, max(0, 40*60-p.Minutes))
		overtime := mins - regular
		weighted += v.RatePaise * (2*regular + 3*overtime)
		p.Minutes += mins
	}
	p.PayPaise = (weighted + 60) / 120
	return p
}
func (s *Server) myPay(w http.ResponseWriter, r *http.Request) {
	week, err := requestedWeek(r)
	if err != nil {
		fail(w, 400, "invalid_week")
		return
	}
	shifts, err := approvedShifts(r.Context(), s.DB, user(r).ID)
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	respond(w, 200, WeeklyPay(shifts, week))
}
func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	week, err := requestedWeek(r)
	if err != nil {
		fail(w, 400, "invalid_week")
		return
	}
	rows, err := s.DB.QueryContext(r.Context(), `SELECT id,email FROM users WHERE role='STAFF' ORDER BY email`)
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	people := []Person{}
	for rows.Next() {
		var p Person
		if err = rows.Scan(&p.ID, &p.Email); err != nil {
			break
		}
		people = append(people, p)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "internal_error")
		return
	}
	out := []WeekRow{}
	for _, p := range people {
		shifts, err := approvedShifts(r.Context(), s.DB, p.ID)
		if err != nil {
			fail(w, 500, "internal_error")
			return
		}
		pay := WeeklyPay(shifts, week)
		out = append(out, WeekRow{StaffID: p.ID, Email: p.Email, Minutes: pay.Minutes, PayPaise: pay.PayPaise})
	}
	respond(w, 200, map[string]any{"week": week, "staff": out})
}
