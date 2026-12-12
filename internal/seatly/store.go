package seatly

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/mail"
	"os"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
	"seatly/migrations"
)

var ErrTaken = errors.New("seat_taken")
var ErrInvalid = errors.New("invalid_request")
var ErrNotFound = errors.New("not_found")
var ErrForbidden = errors.New("forbidden")
var ErrExpired = errors.New("hold_expired")
var ErrStarted = errors.New("event_started")
var ErrTooLate = errors.New("too_late_to_cancel")

const holdDuration = 10 * time.Minute
const sessionDuration = 7 * 24 * time.Hour

type App struct {
	DB  *sql.DB
	Now func() time.Time
}
type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
}
type Event struct {
	ID          int64  `json:"id"`
	OrganizerID int64  `json:"organizer_id"`
	Title       string `json:"title"`
	Venue       string `json:"venue"`
	StartAt     int64  `json:"start_at"`
	Premium     int64  `json:"premium_paise"`
	Standard    int64  `json:"standard_paise"`
	Economy     int64  `json:"economy_paise"`
}
type Seat struct {
	Row    string `json:"row"`
	Number int    `json:"number"`
	State  string `json:"state,omitempty"`
	Price  int64  `json:"price_paise,omitempty"`
}
type Booking struct {
	ID         int64  `json:"id"`
	EventID    int64  `json:"event_id"`
	CustomerID int64  `json:"customer_id"`
	Status     string `json:"status"`
	ExpiresAt  int64  `json:"expires_at"`
	Ticket     int64  `json:"ticket_paise"`
	Fee        int64  `json:"fee_paise"`
	Total      int64  `json:"total_paise"`
	Refund     int64  `json:"refund_paise"`
	CreatedAt  int64  `json:"created_at"`
	Seats      []Seat `json:"seats"`
	EventTitle string `json:"event_title,omitempty"`
}
type EventReport struct {
	Event     Event     `json:"event"`
	SeatsSold int       `json:"seats_sold"`
	Revenue   int64     `json:"revenue_paise"`
	Bookings  []Booking `json:"bookings"`
}

// Open initializes a brand-new local database. Existing databases are never migrated or seeded implicitly.
func Open(path string) (*App, error) {
	if path == "" {
		return nil, fmt.Errorf("database path required")
	}
	_, statErr := os.Stat(path)
	fresh := errors.Is(statErr, os.ErrNotExist) || path == ":memory:"
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return nil, statErr
	}
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	app := &App{DB: db, Now: time.Now}
	if err = db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if fresh {
		if err = app.initialize(); err != nil {
			db.Close()
			return nil, err
		}
	} else {
		var version int
		err = db.QueryRow("SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1").Scan(&version)
		if err != nil || version != 1 {
			db.Close()
			return nil, fmt.Errorf("existing database schema not at version 1: %w", err)
		}
	}
	return app, nil
}
func (a *App) initialize() error {
	tx, err := a.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec("CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY)"); err != nil {
		return err
	}
	names, err := fs.Glob(migrations.Files, "*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	for i, name := range names {
		var data []byte
		data, err = fs.ReadFile(migrations.Files, name)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(string(data)); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
		if _, err = tx.Exec("INSERT INTO schema_migrations(version) VALUES(?)", i+1); err != nil {
			return err
		}
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("Organizer@123"), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO users(email,password_hash,role) VALUES(?,?, 'ORGANIZER')", "organizer@seatly.test", string(hash)); err != nil {
		return err
	}
	return tx.Commit()
}
func token() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
func hashToken(t string) string { h := sha256.Sum256([]byte(t)); return hex.EncodeToString(h[:]) }
func (a *App) Register(email, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	address, addressErr := mail.ParseAddress(email)
	if addressErr != nil || address.Address != email || len(email) > 254 || len(password) < 8 || len(password) > 72 {
		return ErrInvalid
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = a.DB.Exec("INSERT INTO users(email,password_hash,role) VALUES(?,?,'CUSTOMER')", email, string(hash))
	if err != nil {
		return ErrInvalid
	}
	return nil
}
func (a *App) Login(email, password string) (User, string, string, error) {
	var u User
	var hash string
	err := a.DB.QueryRow("SELECT id,email,role,password_hash FROM users WHERE email=?", strings.TrimSpace(email)).Scan(&u.ID, &u.Email, &u.Role, &hash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return u, "", "", errors.New("invalid_credentials")
	}
	t, err := token()
	if err != nil {
		return u, "", "", err
	}
	csrf, err := token()
	if err != nil {
		return u, "", "", err
	}
	_, err = a.DB.Exec("INSERT INTO sessions(token_hash,user_id,csrf,expires_at) VALUES(?,?,?,?)", hashToken(t), u.ID, csrf, a.Now().Add(sessionDuration).Unix())
	return u, t, csrf, err
}
func (a *App) Session(t string) (User, string, error) {
	var u User
	var csrf string
	if t == "" {
		return u, "", ErrForbidden
	}
	err := a.DB.QueryRow("SELECT u.id,u.email,u.role,s.csrf FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.expires_at>?", hashToken(t), a.Now().Unix()).Scan(&u.ID, &u.Email, &u.Role, &csrf)
	if err != nil {
		return u, "", ErrForbidden
	}
	return u, csrf, nil
}
func (a *App) Logout(t string) { a.DB.Exec("DELETE FROM sessions WHERE token_hash=?", hashToken(t)) }
func (a *App) CreateEvent(u User, e Event) (int64, error) {
	if u.Role != "ORGANIZER" {
		return 0, ErrForbidden
	}
	if strings.TrimSpace(e.Title) == "" || strings.TrimSpace(e.Venue) == "" || len(e.Title) > 200 || len(e.Venue) > 200 || e.StartAt <= a.Now().Unix() || e.Premium <= 0 || e.Standard <= 0 || e.Economy <= 0 || e.Premium > 1e9 || e.Standard > 1e9 || e.Economy > 1e9 {
		return 0, ErrInvalid
	}
	r, err := a.DB.Exec("INSERT INTO events(organizer_id,title,venue,start_at,premium_paise,standard_paise,economy_paise) VALUES(?,?,?,?,?,?,?)", u.ID, strings.TrimSpace(e.Title), strings.TrimSpace(e.Venue), e.StartAt, e.Premium, e.Standard, e.Economy)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}
func scanEvent(s interface{ Scan(...any) error }) (Event, error) {
	var e Event
	err := s.Scan(&e.ID, &e.OrganizerID, &e.Title, &e.Venue, &e.StartAt, &e.Premium, &e.Standard, &e.Economy)
	return e, err
}

const eventCols = "id,organizer_id,title,venue,start_at,premium_paise,standard_paise,economy_paise"

func (a *App) Event(id int64) (Event, error) {
	e, err := scanEvent(a.DB.QueryRow("SELECT "+eventCols+" FROM events WHERE id=?", id))
	if err != nil {
		return e, ErrNotFound
	}
	return e, nil
}
func (a *App) Events(upcoming bool) ([]Event, error) {
	q := "SELECT " + eventCols + " FROM events"
	args := []any{}
	if upcoming {
		q += " WHERE start_at>?"
		args = append(args, a.Now().Unix())
	}
	q += " ORDER BY start_at,id"
	rows, err := a.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
func (e Event) Price(row string) int64 {
	if row <= "C" {
		return e.Premium
	}
	if row <= "G" {
		return e.Standard
	}
	return e.Economy
}
func validSeat(s Seat) bool {
	return len(s.Row) == 1 && s.Row[0] >= 'A' && s.Row[0] <= 'J' && s.Number >= 1 && s.Number <= 20
}
func Fee(tickets int64) int64 { return (tickets*5 + 50) / 100 }
func Refund(tickets int64, until time.Duration) (int64, error) {
	if until < 24*time.Hour {
		return 0, ErrTooLate
	}
	if until < 48*time.Hour {
		return (tickets + 1) / 2, nil
	}
	return tickets, nil
}
func (a *App) expire(tx *sql.Tx, now int64) error {
	_, err := tx.Exec("DELETE FROM seat_claims WHERE booking_id IN (SELECT id FROM bookings WHERE status='HELD' AND expires_at<=?)", now)
	if err != nil {
		return err
	}
	_, err = tx.Exec("UPDATE bookings SET status='EXPIRED' WHERE status='HELD' AND expires_at<=?", now)
	return err
}
func (a *App) Seats(eventID int64) ([]Seat, error) {
	if _, err := a.Event(eventID); err != nil {
		return nil, err
	}
	tx, err := a.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = a.expire(tx, a.Now().Unix()); err != nil {
		return nil, err
	}
	rows, err := tx.Query("SELECT row_label,seat_number,b.status FROM seat_claims c JOIN bookings b ON b.id=c.booking_id WHERE c.event_id=?", eventID)
	if err != nil {
		return nil, err
	}
	states := map[string]string{}
	for rows.Next() {
		var row, status string
		var num int
		if err = rows.Scan(&row, &num, &status); err != nil {
			rows.Close()
			return nil, err
		}
		states[fmt.Sprintf("%s%d", row, num)] = status
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	out := make([]Seat, 0, 200)
	for r := 'A'; r <= 'J'; r++ {
		for n := 1; n <= 20; n++ {
			s := Seat{Row: string(r), Number: n, State: "FREE"}
			if state := states[fmt.Sprintf("%c%d", r, n)]; state != "" {
				s.State = state
			}
			out = append(out, s)
		}
	}
	return out, nil
}
func (a *App) Hold(u User, eventID int64, seats []Seat) (Booking, error) {
	var b Booking
	if u.Role != "CUSTOMER" {
		return b, ErrForbidden
	}
	if len(seats) == 0 || len(seats) > 6 {
		return b, ErrInvalid
	}
	seen := map[string]bool{}
	for _, s := range seats {
		if !validSeat(s) || seen[fmt.Sprintf("%s%d", s.Row, s.Number)] {
			return b, ErrInvalid
		}
		seen[fmt.Sprintf("%s%d", s.Row, s.Number)] = true
	}
	tx, err := a.DB.Begin()
	if err != nil {
		return b, err
	}
	defer tx.Rollback()
	now := a.Now().Unix()
	if err = a.expire(tx, now); err != nil {
		return b, err
	}
	e, err := scanEvent(tx.QueryRow("SELECT "+eventCols+" FROM events WHERE id=?", eventID))
	if err != nil {
		return b, ErrNotFound
	}
	if e.StartAt <= now {
		return b, ErrStarted
	}
	b = Booking{EventID: eventID, CustomerID: u.ID, Status: "HELD", ExpiresAt: a.Now().Add(holdDuration).Unix(), CreatedAt: now, Seats: seats}
	for i := range seats {
		b.Seats[i].Price = e.Price(seats[i].Row)
		b.Ticket += b.Seats[i].Price
	}
	b.Fee = Fee(b.Ticket)
	b.Total = b.Ticket + b.Fee
	res, err := tx.Exec("INSERT INTO bookings(event_id,customer_id,status,expires_at,ticket_paise,fee_paise,total_paise,created_at) VALUES(?,?,?,?,?,?,?,?)", eventID, u.ID, b.Status, b.ExpiresAt, b.Ticket, b.Fee, b.Total, now)
	if err != nil {
		return b, err
	}
	b.ID, _ = res.LastInsertId()
	for _, s := range b.Seats {
		if _, err = tx.Exec("INSERT INTO seat_claims(event_id,row_label,seat_number,booking_id) VALUES(?,?,?,?)", eventID, s.Row, s.Number, b.ID); err != nil {
			return Booking{}, ErrTaken
		}
		if _, err = tx.Exec("INSERT INTO booking_seats(booking_id,row_label,seat_number,price_paise) VALUES(?,?,?,?)", b.ID, s.Row, s.Number, s.Price); err != nil {
			return Booking{}, err
		}
	}
	if err = tx.Commit(); err != nil {
		return Booking{}, err
	}
	return b, nil
}
func scanBooking(s interface{ Scan(...any) error }) (Booking, error) {
	var b Booking
	err := s.Scan(&b.ID, &b.EventID, &b.CustomerID, &b.Status, &b.ExpiresAt, &b.Ticket, &b.Fee, &b.Total, &b.Refund, &b.CreatedAt, &b.EventTitle)
	return b, err
}

const bookingCols = "b.id,b.event_id,b.customer_id,b.status,b.expires_at,b.ticket_paise,b.fee_paise,b.total_paise,b.refund_paise,b.created_at,e.title"

func (a *App) Booking(id int64) (Booking, error) {
	b, err := scanBooking(a.DB.QueryRow("SELECT "+bookingCols+" FROM bookings b JOIN events e ON e.id=b.event_id WHERE b.id=?", id))
	if err != nil {
		return b, ErrNotFound
	}
	rows, err := a.DB.Query("SELECT row_label,seat_number,price_paise FROM booking_seats WHERE booking_id=? ORDER BY row_label,seat_number", id)
	if err != nil {
		return b, err
	}
	defer rows.Close()
	b.Seats = []Seat{}
	for rows.Next() {
		var s Seat
		if err = rows.Scan(&s.Row, &s.Number, &s.Price); err != nil {
			return b, err
		}
		b.Seats = append(b.Seats, s)
	}
	return b, rows.Err()
}
func (a *App) transition(u User, id int64, action string) (Booking, error) {
	var zero Booking
	if u.Role != "CUSTOMER" {
		return zero, ErrForbidden
	}
	tx, err := a.DB.Begin()
	if err != nil {
		return zero, err
	}
	defer tx.Rollback()
	now := a.Now().Unix()
	if err = a.expire(tx, now); err != nil {
		return zero, err
	}
	var owner, eventID, expires, tickets, start int64
	var status string
	err = tx.QueryRow("SELECT b.customer_id,b.event_id,b.expires_at,b.ticket_paise,b.status,e.start_at FROM bookings b JOIN events e ON e.id=b.event_id WHERE b.id=?", id).Scan(&owner, &eventID, &expires, &tickets, &status, &start)
	if err != nil {
		return zero, ErrNotFound
	}
	if owner != u.ID {
		return zero, ErrForbidden
	}
	if action == "confirm" {
		if status != "HELD" || expires <= now {
			return zero, ErrExpired
		}
		if start <= now {
			return zero, ErrStarted
		}
		_, err = tx.Exec("UPDATE bookings SET status='CONFIRMED' WHERE id=?", id)
	} else {
		if status != "CONFIRMED" {
			return zero, ErrInvalid
		}
		refund, refundErr := Refund(tickets, time.Duration(start-now)*time.Second)
		if refundErr != nil {
			return zero, refundErr
		}
		_, err = tx.Exec("DELETE FROM seat_claims WHERE booking_id=?", id)
		if err == nil {
			_, err = tx.Exec("UPDATE bookings SET status='CANCELLED',refund_paise=? WHERE id=?", refund, id)
		}
	}
	if err != nil {
		return zero, err
	}
	if err = tx.Commit(); err != nil {
		return zero, err
	}
	return a.Booking(id)
}
func (a *App) Confirm(u User, id int64) (Booking, error) { return a.transition(u, id, "confirm") }
func (a *App) Cancel(u User, id int64) (Booking, error)  { return a.transition(u, id, "cancel") }
func (a *App) Bookings(u User) ([]Booking, error) {
	tx, err := a.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = a.expire(tx, a.Now().Unix()); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	rows, err := a.DB.Query("SELECT id FROM bookings WHERE customer_id=? ORDER BY created_at DESC,id DESC", u.ID)
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	out := []Booking{}
	for _, id := range ids {
		b, err := a.Booking(id)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}
func (a *App) Report(u User, id int64) (EventReport, error) {
	var report EventReport
	if u.Role != "ORGANIZER" {
		return report, ErrForbidden
	}
	e, err := a.Event(id)
	if err != nil {
		return report, err
	}
	if e.OrganizerID != u.ID {
		return report, ErrForbidden
	}
	report.Event = e
	err = a.DB.QueryRow("SELECT COUNT(*) FROM seat_claims c JOIN bookings b ON b.id=c.booking_id WHERE b.event_id=? AND b.status='CONFIRMED'", id).Scan(&report.SeatsSold)
	if err != nil {
		return report, err
	}
	// Realized revenue includes fees retained on cancelled bookings and excludes ticket refunds.
	err = a.DB.QueryRow("SELECT COALESCE(SUM(total_paise-refund_paise),0) FROM bookings WHERE event_id=? AND status IN ('CONFIRMED','CANCELLED')", id).Scan(&report.Revenue)
	if err != nil {
		return report, err
	}
	rows, err := a.DB.Query("SELECT id FROM bookings WHERE event_id=? AND status IN ('CONFIRMED','CANCELLED') ORDER BY created_at DESC,id DESC", id)
	if err != nil {
		return report, err
	}
	ids := []int64{}
	for rows.Next() {
		var bid int64
		if err = rows.Scan(&bid); err != nil {
			rows.Close()
			return report, err
		}
		ids = append(ids, bid)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return report, err
	}
	report.Bookings = []Booking{}
	for _, bid := range ids {
		b, err := a.Booking(bid)
		if err != nil {
			return report, err
		}
		report.Bookings = append(report.Bookings, b)
	}
	return report, nil
}
func (a *App) Close() error                   { return a.DB.Close() }
func (a *App) Ping(ctx context.Context) error { return a.DB.PingContext(ctx) }
