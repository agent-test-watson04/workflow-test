package seatly

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

type codeError string

func (e codeError) Error() string { return string(e) }

var (
	errInvalid   = codeError("invalid_request")
	errSeatTaken = codeError("seat_taken")
	errNotFound  = codeError("not_found")
	errExpired   = codeError("hold_expired")
	errStarted   = codeError("event_started")
	errTooLate   = codeError("too_late_to_cancel")
	errForbidden = codeError("forbidden")
)

type Event struct {
	ID            int64     `json:"id"`
	Title         string    `json:"title"`
	Venue         string    `json:"venue"`
	StartsAt      time.Time `json:"starts_at"`
	PremiumPaise  int64     `json:"premium_paise"`
	StandardPaise int64     `json:"standard_paise"`
	EconomyPaise  int64     `json:"economy_paise"`
}
type Seat struct {
	ID         int64  `json:"-"`
	Row        string `json:"row"`
	Number     int    `json:"number"`
	PricePaise int64  `json:"price_paise"`
	State      string `json:"state"`
}
type Booking struct {
	ID            int64  `json:"id"`
	EventID       int64  `json:"event_id"`
	EventTitle    string `json:"event_title"`
	CustomerEmail string `json:"customer_email,omitempty"`
	Seats         string `json:"seats"`
	TicketPaise   int64  `json:"ticket_paise"`
	FeePaise      int64  `json:"fee_paise"`
	TotalPaise    int64  `json:"total_paise"`
	RefundPaise   int64  `json:"refund_paise"`
	Cancelled     bool   `json:"cancelled"`
}
type Metrics struct {
	SeatsSold    int64 `json:"seats_sold"`
	RevenuePaise int64 `json:"revenue_paise"`
}

type User struct {
	ID                int64
	Email, Role, CSRF string
}

func Fee(ticket int64) int64 { return (ticket*5 + 50) / 100 }
func Refund(ticket int64, until time.Duration) (int64, error) {
	if until < 24*time.Hour {
		return 0, errTooLate
	}
	if until < 48*time.Hour {
		return (ticket + 1) / 2, nil
	}
	return ticket, nil
}

func (a *App) CreateEvent(organizer int64, title, venue string, starts time.Time, prices [3]int64) (int64, error) {
	title, venue = strings.TrimSpace(title), strings.TrimSpace(venue)
	if title == "" || venue == "" || len(title) > 200 || len(venue) > 200 || !starts.After(a.Now()) {
		return 0, errInvalid
	}
	for _, p := range prices {
		if p < 0 || p > 1000000000000 {
			return 0, errInvalid
		}
	}
	tx, err := a.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	r, err := tx.Exec("INSERT INTO events(organizer_id,title,venue,starts_at,premium_paise,standard_paise,economy_paise) VALUES(?,?,?,?,?,?,?)", organizer, title, venue, starts.UTC().Unix(), prices[0], prices[1], prices[2])
	if err != nil {
		return 0, err
	}
	id, _ := r.LastInsertId()
	for row := 'A'; row <= 'J'; row++ {
		tier := 2
		if row <= 'C' {
			tier = 0
		} else if row <= 'G' {
			tier = 1
		}
		for n := 1; n <= 20; n++ {
			if _, err = tx.Exec("INSERT INTO seats(event_id,row_label,seat_number,price_paise) VALUES(?,?,?,?)", id, string(row), n, prices[tier]); err != nil {
				return 0, err
			}
		}
	}
	return id, tx.Commit()
}

func (a *App) Events(upcoming bool) ([]Event, error)    { return a.eventList(upcoming, 0) }
func (a *App) OwnedEvents(owner int64) ([]Event, error) { return a.eventList(false, owner) }
func (a *App) eventList(upcoming bool, owner int64) ([]Event, error) {
	query := "SELECT id,title,venue,starts_at,premium_paise,standard_paise,economy_paise FROM events WHERE 1=1"
	args := []any{}
	if upcoming {
		query += " AND starts_at > ?"
		args = append(args, a.Now().Unix())
	}
	if owner != 0 {
		query += " AND organizer_id=?"
		args = append(args, owner)
	}
	query += " ORDER BY starts_at,id"
	rows, err := a.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		var ts int64
		if err = rows.Scan(&e.ID, &e.Title, &e.Venue, &ts, &e.PremiumPaise, &e.StandardPaise, &e.EconomyPaise); err != nil {
			return nil, err
		}
		e.StartsAt = time.Unix(ts, 0).UTC()
		out = append(out, e)
	}
	return out, rows.Err()
}
func (a *App) Event(id int64) (Event, error) {
	var e Event
	var ts int64
	err := a.DB.QueryRow("SELECT id,title,venue,starts_at,premium_paise,standard_paise,economy_paise FROM events WHERE id=?", id).Scan(&e.ID, &e.Title, &e.Venue, &ts, &e.PremiumPaise, &e.StandardPaise, &e.EconomyPaise)
	if errors.Is(err, sql.ErrNoRows) {
		return e, errNotFound
	}
	if err != nil {
		return e, err
	}
	e.StartsAt = time.Unix(ts, 0).UTC()
	return e, nil
}
func (a *App) Seats(eventID int64) ([]Seat, error) {
	// Expire claims and list seats in one transaction for a consistent view.
	tx, err := a.DB.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = expire(tx, a.Now().Unix()); err != nil {
		return nil, err
	}
	rows, err := tx.Query(`SELECT s.id,s.row_label,s.seat_number,s.price_paise,
 CASE WHEN c.booking_id IS NOT NULL THEN 'booked' WHEN c.hold_id IS NOT NULL THEN 'held' ELSE 'free' END
 FROM seats s LEFT JOIN seat_claims c ON c.seat_id=s.id WHERE s.event_id=? ORDER BY s.row_label,s.seat_number`, eventID)
	if err != nil {
		return nil, err
	}
	out := []Seat{}
	for rows.Next() {
		var s Seat
		if err = rows.Scan(&s.ID, &s.Row, &s.Number, &s.PricePaise, &s.State); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, s)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}
func expire(tx *sql.Tx, now int64) error {
	if _, err := tx.Exec("DELETE FROM seat_claims WHERE hold_id IN (SELECT id FROM holds WHERE expires_at<=?)", now); err != nil {
		return err
	}
	_, err := tx.Exec("DELETE FROM holds WHERE expires_at<=?", now)
	return err
}

// Hold atomically claims at most six distinct seats. The seat_claims primary key
// enforces exclusivity even when multiple HTTP requests race.
func (a *App) Hold(userID, eventID int64, names []string) (int64, error) {
	if len(names) == 0 || len(names) > 6 {
		return 0, errInvalid
	}
	seen := map[string]bool{}
	for _, name := range names {
		if len(name) < 2 || len(name) > 3 || name[0] < 'A' || name[0] > 'J' || seen[name] {
			return 0, errInvalid
		}
		seen[name] = true
	}
	now := a.Now().UTC()
	tx, err := a.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err = expire(tx, now.Unix()); err != nil {
		return 0, err
	}
	var start int64
	err = tx.QueryRow("SELECT starts_at FROM events WHERE id=?", eventID).Scan(&start)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errNotFound
	}
	if err != nil {
		return 0, err
	}
	if start <= now.Unix() {
		return 0, errStarted
	}
	ids := make([]int64, 0, len(names))
	for _, name := range names {
		var id int64
		err = tx.QueryRow("SELECT id FROM seats WHERE event_id=? AND row_label=? AND seat_number=?", eventID, name[:1], name[1:]).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, errInvalid
		}
		if err != nil {
			return 0, err
		}
		ids = append(ids, id)
	}
	r, err := tx.Exec("INSERT INTO holds(user_id,event_id,expires_at) VALUES(?,?,?)", userID, eventID, now.Add(10*time.Minute).Unix())
	if err != nil {
		return 0, err
	}
	holdID, _ := r.LastInsertId()
	for _, id := range ids {
		if _, err = tx.Exec("INSERT INTO seat_claims(seat_id,hold_id) VALUES(?,?)", id, holdID); err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return 0, errSeatTaken
			}
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return holdID, nil
}
func (a *App) Confirm(userID, holdID int64) (Booking, error) {
	var b Booking
	tx, err := a.DB.Begin()
	if err != nil {
		return b, err
	}
	defer tx.Rollback()
	now := a.Now().UTC().Unix()
	var eventID, expires, start int64
	err = tx.QueryRow("SELECT h.event_id,h.expires_at,e.starts_at FROM holds h JOIN events e ON e.id=h.event_id WHERE h.id=? AND h.user_id=?", holdID, userID).Scan(&eventID, &expires, &start)
	if errors.Is(err, sql.ErrNoRows) {
		return b, errNotFound
	}
	if err != nil {
		return b, err
	}
	if expires <= now {
		return b, errExpired
	}
	if start <= now {
		return b, errStarted
	}
	rows, err := tx.Query("SELECT s.id,s.price_paise FROM seat_claims c JOIN seats s ON s.id=c.seat_id WHERE c.hold_id=?", holdID)
	if err != nil {
		return b, err
	}
	type item struct{ id, price int64 }
	items := []item{}
	for rows.Next() {
		var i item
		if err = rows.Scan(&i.id, &i.price); err != nil {
			rows.Close()
			return b, err
		}
		items = append(items, i)
		b.TicketPaise += i.price
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return b, err
	}
	if len(items) == 0 || len(items) > 6 {
		return b, errInvalid
	}
	b.FeePaise = Fee(b.TicketPaise)
	b.TotalPaise = b.TicketPaise + b.FeePaise
	b.EventID = eventID
	r, err := tx.Exec("INSERT INTO bookings(user_id,event_id,ticket_paise,fee_paise,created_at) VALUES(?,?,?,?,?)", userID, eventID, b.TicketPaise, b.FeePaise, now)
	if err != nil {
		return b, err
	}
	b.ID, _ = r.LastInsertId()
	for _, i := range items {
		if _, err = tx.Exec("INSERT INTO booking_seats(booking_id,seat_id,price_paise) VALUES(?,?,?)", b.ID, i.id, i.price); err != nil {
			return b, err
		}
	}
	if _, err = tx.Exec("UPDATE seat_claims SET booking_id=?,hold_id=NULL WHERE hold_id=?", b.ID, holdID); err != nil {
		return b, err
	}
	if _, err = tx.Exec("DELETE FROM holds WHERE id=?", holdID); err != nil {
		return b, err
	}
	if err = tx.Commit(); err != nil {
		return b, err
	}
	return b, nil
}
func (a *App) Cancel(userID, bookingID int64) (int64, error) {
	tx, err := a.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var ticket, start int64
	var cancelled sql.NullInt64
	err = tx.QueryRow("SELECT b.ticket_paise,e.starts_at,b.cancelled_at FROM bookings b JOIN events e ON e.id=b.event_id WHERE b.id=? AND b.user_id=?", bookingID, userID).Scan(&ticket, &start, &cancelled)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errForbidden
	}
	if err != nil {
		return 0, err
	}
	if cancelled.Valid {
		return 0, codeError("already_cancelled")
	}
	refund, err := Refund(ticket, time.Unix(start, 0).Sub(a.Now().UTC()))
	if err != nil {
		return 0, err
	}
	if _, err = tx.Exec("UPDATE bookings SET cancelled_at=?,refund_paise=? WHERE id=?", a.Now().UTC().Unix(), refund, bookingID); err != nil {
		return 0, err
	}
	if _, err = tx.Exec("DELETE FROM seat_claims WHERE booking_id=?", bookingID); err != nil {
		return 0, err
	}
	return refund, tx.Commit()
}
func (a *App) Bookings(userID int64, organizer bool, eventID int64) ([]Booking, error) {
	query := `SELECT b.id,b.event_id,e.title,u.email,COALESCE(group_concat(s.row_label || s.seat_number, ', '),''),b.ticket_paise,b.fee_paise,b.refund_paise,b.cancelled_at
 FROM bookings b JOIN events e ON e.id=b.event_id JOIN users u ON u.id=b.user_id
 LEFT JOIN booking_seats bs ON bs.booking_id=b.id LEFT JOIN seats s ON s.id=bs.seat_id WHERE `
	args := []any{userID}
	if organizer {
		query += "e.organizer_id=? AND e.id=?"
		args = append(args, eventID)
	} else {
		query += "b.user_id=?"
	}
	query += " GROUP BY b.id ORDER BY b.id DESC"
	rows, err := a.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Booking{}
	for rows.Next() {
		var b Booking
		var cancelled sql.NullInt64
		if err = rows.Scan(&b.ID, &b.EventID, &b.EventTitle, &b.CustomerEmail, &b.Seats, &b.TicketPaise, &b.FeePaise, &b.RefundPaise, &cancelled); err != nil {
			return nil, err
		}
		b.TotalPaise = b.TicketPaise + b.FeePaise
		b.Cancelled = cancelled.Valid
		out = append(out, b)
	}
	return out, rows.Err()
}
func (a *App) OrganizerMetrics(organizerID, eventID int64) (Metrics, error) {
	var m Metrics
	err := a.DB.QueryRow(`SELECT (SELECT count(*) FROM seat_claims c JOIN bookings b ON b.id=c.booking_id WHERE b.event_id=e.id),
 COALESCE((SELECT sum(b.ticket_paise+b.fee_paise-b.refund_paise) FROM bookings b WHERE b.event_id=e.id),0)
 FROM events e WHERE e.id=? AND e.organizer_id=?`, eventID, organizerID).Scan(&m.SeatsSold, &m.RevenuePaise)
	if errors.Is(err, sql.ErrNoRows) {
		return m, errNotFound
	}
	return m, err
}
