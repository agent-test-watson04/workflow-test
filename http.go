package seatly

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type server struct {
	app   *App
	pages *template.Template
}
type view struct {
	User        *User
	CSRF, Error string
	Events      []Event
	Event       Event
	Seats       []Seat
	HoldID      int64
	HoldSeats   string
	TicketPaise int64
	FeePaise    int64
	TotalPaise  int64
	Bookings    []Booking
	Metrics     Metrics
	Organizer   bool
}

// FormatMoney displays integer paise with Indian digit grouping.
func FormatMoney(p int64) string {
	rupees := strconv.FormatInt(p/100, 10)
	if len(rupees) > 3 {
		last := rupees[len(rupees)-3:]
		prefix := rupees[:len(rupees)-3]
		groups := ""
		for len(prefix) > 2 {
			groups = "," + prefix[len(prefix)-2:] + groups
			prefix = prefix[:len(prefix)-2]
		}
		rupees = prefix + groups + "," + last
	}
	return fmt.Sprintf("₹%s.%02d", rupees, p%100)
}

func (a *App) Handler() http.Handler {
	t := template.Must(template.New("pages").Funcs(template.FuncMap{
		"money": FormatMoney,
		"ist": func(t time.Time) string {
			loc := time.FixedZone("IST", 5*3600+30*60)
			return t.In(loc).Format("02 Jan 2006, 03:04 PM IST")
		},
		"dateInput": func(t time.Time) string { return t.In(time.FixedZone("IST", 19800)).Format("2006-01-02T15:04") },
	}).ParseFS(assets, "templates/*.html"))
	s := &server{a, t}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /static/style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		b, _ := assets.ReadFile("static/style.css")
		w.Write(b)
	})
	mux.HandleFunc("GET /", s.home)
	mux.HandleFunc("GET /signup", s.signupPage)
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /signup", s.signup)
	mux.HandleFunc("POST /login", s.login)
	mux.HandleFunc("POST /logout", s.logout)
	mux.HandleFunc("GET /events/{id}", s.eventPage)
	mux.HandleFunc("POST /events/{id}/holds", s.hold)
	mux.HandleFunc("GET /checkout/{id}", s.checkout)
	mux.HandleFunc("POST /checkout/{id}/confirm", s.confirm)
	mux.HandleFunc("GET /bookings", s.bookingsPage)
	mux.HandleFunc("POST /bookings/{id}/cancel", s.cancel)
	mux.HandleFunc("GET /organizer", s.organizerPage)
	mux.HandleFunc("POST /organizer/events", s.createEvent)
	mux.HandleFunc("GET /organizer/events/{id}", s.organizerEventPage)
	mux.HandleFunc("GET /api/me", s.me)
	mux.HandleFunc("POST /api/signup", s.signup)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("GET /api/events", s.eventsAPI)
	mux.HandleFunc("GET /api/events/{id}", s.eventAPI)
	mux.HandleFunc("GET /api/events/{id}/seats", s.seatsAPI)
	mux.HandleFunc("POST /api/events/{id}/holds", s.hold)
	mux.HandleFunc("POST /api/holds/{id}/confirm", s.confirm)
	mux.HandleFunc("GET /api/bookings", s.bookingsAPI)
	mux.HandleFunc("POST /api/bookings/{id}/cancel", s.cancel)
	mux.HandleFunc("POST /api/events", s.createEvent)
	mux.HandleFunc("GET /api/organizer/events/{id}", s.organizerEventAPI)
	return mux
}
func isAPI(r *http.Request) bool { return strings.HasPrefix(r.URL.Path, "/api/") }
func reply(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, r *http.Request, err error) {
	code := errInvalid
	var e codeError
	if errors.As(err, &e) {
		code = e
	}
	status := http.StatusBadRequest
	switch code {
	case errSeatTaken, errExpired, errStarted, errTooLate, "already_cancelled":
		status = http.StatusConflict
	case errNotFound:
		status = http.StatusNotFound
	case errForbidden:
		status = http.StatusForbidden
	case "unauthorized":
		status = http.StatusUnauthorized
	}
	if isAPI(r) {
		reply(w, status, map[string]string{"error": string(code)})
		return
	}
	target := "/"
	if r.Referer() != "" {
		u, parseErr := url.Parse(r.Referer())
		if parseErr == nil && u.Host == r.Host && strings.HasPrefix(u.Path, "/") && !strings.HasPrefix(u.Path, "//") {
			target = u.Path
		}
	}
	http.Redirect(w, r, target+"?error="+url.QueryEscape(string(code)), http.StatusSeeOther)
}
func (s *server) render(w http.ResponseWriter, r *http.Request, name string, v view) {
	v.User = s.user(r)
	if v.User != nil {
		v.CSRF = v.User.CSRF
	}
	v.Error = r.URL.Query().Get("error")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.pages.ExecuteTemplate(w, name, v); err != nil { /* connection may already have received the page */
		_ = err
	}
}
func (s *server) user(r *http.Request) *User {
	cookie, err := r.Cookie("seatly_session")
	if err != nil {
		return nil
	}
	var u User
	var expires int64
	err = s.app.DB.QueryRow("SELECT u.id,u.email,u.role,s.csrf_token,s.expires_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?", hashToken(cookie.Value)).Scan(&u.ID, &u.Email, &u.Role, &u.CSRF, &expires)
	if err != nil || expires <= s.app.Now().Unix() {
		return nil
	}
	return &u
}
func (s *server) auth(w http.ResponseWriter, r *http.Request, role string, mutate bool) *User {
	u := s.user(r)
	if u == nil {
		fail(w, r, codeError("unauthorized"))
		return nil
	}
	if role != "" && u.Role != role {
		fail(w, r, errForbidden)
		return nil
	}
	if mutate {
		token := r.Header.Get("X-CSRF-Token")
		if !isAPI(r) {
			r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
			token = r.FormValue("csrf_token")
		}
		if subtle.ConstantTimeCompare([]byte(token), []byte(u.CSRF)) != 1 {
			fail(w, r, errForbidden)
			return nil
		}
	}
	return u
}
func safeOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host && (u.Scheme == "http" || u.Scheme == "https")
}
func parse(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if isAPI(r) {
		d := json.NewDecoder(r.Body)
		d.DisallowUnknownFields()
		if err := d.Decode(dst); err != nil {
			return errInvalid
		}
		var extra any
		if d.Decode(&extra) != io.EOF {
			return errInvalid
		}
		return nil
	}
	if err := r.ParseForm(); err != nil {
		return errInvalid
	}
	return nil
}
func id(r *http.Request) (int64, error) {
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || n <= 0 {
		return 0, errInvalid
	}
	return n, nil
}
func (s *server) signupPage(w http.ResponseWriter, r *http.Request) { s.render(w, r, "signup", view{}) }
func (s *server) loginPage(w http.ResponseWriter, r *http.Request)  { s.render(w, r, "login", view{}) }
func (s *server) signup(w http.ResponseWriter, r *http.Request) {
	if !safeOrigin(r) {
		fail(w, r, errForbidden)
		return
	}
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := parse(w, r, &input); err != nil {
		fail(w, r, err)
		return
	}
	if !isAPI(r) {
		input.Email = r.FormValue("email")
		input.Password = r.FormValue("password")
	}
	input.Email = normalizeEmail(input.Email)
	if !strings.Contains(input.Email, "@") || len(input.Email) > 254 || len(input.Password) < 8 || len(input.Password) > 72 {
		fail(w, r, errInvalid)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(w, r, err)
		return
	}
	result, err := s.app.DB.Exec("INSERT INTO users(email,password_hash,role) VALUES(?,?,'CUSTOMER')", input.Email, string(hash))
	if err != nil {
		fail(w, r, codeError("email_taken"))
		return
	}
	uid, _ := result.LastInsertId()
	s.startSession(w, r, uid)
}
func (s *server) login(w http.ResponseWriter, r *http.Request) {
	if !safeOrigin(r) {
		fail(w, r, errForbidden)
		return
	}
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := parse(w, r, &input); err != nil {
		fail(w, r, err)
		return
	}
	if !isAPI(r) {
		input.Email = r.FormValue("email")
		input.Password = r.FormValue("password")
	}
	var uid int64
	var hash string
	err := s.app.DB.QueryRow("SELECT id,password_hash FROM users WHERE email=?", normalizeEmail(input.Email)).Scan(&uid, &hash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password)) != nil {
		fail(w, r, codeError("invalid_credentials"))
		return
	}
	s.startSession(w, r, uid)
}
func (s *server) startSession(w http.ResponseWriter, r *http.Request, uid int64) {
	token, csrf := randomToken(), randomToken()
	_, err := s.app.DB.Exec("INSERT INTO sessions(token_hash,user_id,csrf_token,expires_at) VALUES(?,?,?,?)", hashToken(token), uid, csrf, s.app.Now().Add(sessionDuration).Unix())
	if err != nil {
		fail(w, r, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "seatly_session", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil, MaxAge: int(sessionDuration.Seconds())})
	if isAPI(r) {
		reply(w, http.StatusOK, map[string]string{"csrf_token": csrf})
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if s.auth(w, r, "", true) == nil {
		return
	}
	cookie, _ := r.Cookie("seatly_session")
	_, _ = s.app.DB.Exec("DELETE FROM sessions WHERE token_hash=?", hashToken(cookie.Value))
	http.SetCookie(w, &http.Cookie{Name: "seatly_session", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil})
	if isAPI(r) {
		reply(w, http.StatusOK, map[string]bool{"logged_out": true})
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
func (s *server) me(w http.ResponseWriter, r *http.Request) {
	u := s.auth(w, r, "", false)
	if u == nil {
		return
	}
	reply(w, 200, map[string]any{"email": u.Email, "role": u.Role, "csrf_token": u.CSRF})
}
func (s *server) home(w http.ResponseWriter, r *http.Request) {
	events, err := s.app.Events(true)
	if err != nil {
		fail(w, r, err)
		return
	}
	s.render(w, r, "home", view{Events: events})
}
func (s *server) eventsAPI(w http.ResponseWriter, r *http.Request) {
	events, err := s.app.Events(true)
	if err != nil {
		fail(w, r, err)
		return
	}
	reply(w, 200, events)
}
func (s *server) eventAPI(w http.ResponseWriter, r *http.Request) {
	eid, err := id(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	e, err := s.app.Event(eid)
	if err != nil {
		fail(w, r, err)
		return
	}
	reply(w, 200, e)
}
func (s *server) seatsAPI(w http.ResponseWriter, r *http.Request) {
	eid, err := id(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	if _, err = s.app.Event(eid); err != nil {
		fail(w, r, err)
		return
	}
	seats, err := s.app.Seats(eid)
	if err != nil {
		fail(w, r, err)
		return
	}
	reply(w, 200, seats)
}
func (s *server) eventPage(w http.ResponseWriter, r *http.Request) {
	eid, err := id(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	e, err := s.app.Event(eid)
	if err != nil {
		fail(w, r, err)
		return
	}
	seats, err := s.app.Seats(eid)
	if err != nil {
		fail(w, r, err)
		return
	}
	s.render(w, r, "event", view{Event: e, Seats: seats})
}
func (s *server) hold(w http.ResponseWriter, r *http.Request) {
	u := s.auth(w, r, "CUSTOMER", true)
	if u == nil {
		return
	}
	eid, err := id(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	var input struct {
		Seats []string `json:"seats"`
	}
	if err = parse(w, r, &input); err != nil {
		fail(w, r, err)
		return
	}
	if !isAPI(r) {
		input.Seats = r.Form["seats"]
	}
	holdID, err := s.app.Hold(u.ID, eid, input.Seats)
	if err != nil {
		fail(w, r, err)
		return
	}
	if isAPI(r) {
		reply(w, http.StatusCreated, map[string]any{"hold_id": holdID, "expires_in_seconds": 600})
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/checkout/%d", holdID), http.StatusSeeOther)
}
func (s *server) checkout(w http.ResponseWriter, r *http.Request) {
	u := s.auth(w, r, "CUSTOMER", false)
	if u == nil {
		return
	}
	holdID, err := id(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	var eventID, expires int64
	err = s.app.DB.QueryRow("SELECT event_id,expires_at FROM holds WHERE id=? AND user_id=?", holdID, u.ID).Scan(&eventID, &expires)
	if err != nil || expires <= s.app.Now().Unix() {
		fail(w, r, errExpired)
		return
	}
	e, err := s.app.Event(eventID)
	if err != nil {
		fail(w, r, err)
		return
	}
	var names string
	var tickets int64
	err = s.app.DB.QueryRow(`SELECT COALESCE(group_concat(s.row_label || s.seat_number, ', '), ''), COALESCE(sum(s.price_paise), 0)
		FROM seat_claims c JOIN seats s ON s.id=c.seat_id WHERE c.hold_id=?`, holdID).Scan(&names, &tickets)
	if err != nil {
		fail(w, r, err)
		return
	}
	s.render(w, r, "checkout", view{Event: e, HoldID: holdID, HoldSeats: names, TicketPaise: tickets, FeePaise: Fee(tickets), TotalPaise: tickets + Fee(tickets)})
}
func (s *server) confirm(w http.ResponseWriter, r *http.Request) {
	u := s.auth(w, r, "CUSTOMER", true)
	if u == nil {
		return
	}
	hid, err := id(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	booking, err := s.app.Confirm(u.ID, hid)
	if err != nil {
		fail(w, r, err)
		return
	}
	if isAPI(r) {
		reply(w, http.StatusCreated, booking)
		return
	}
	http.Redirect(w, r, "/bookings", http.StatusSeeOther)
}
func (s *server) cancel(w http.ResponseWriter, r *http.Request) {
	u := s.auth(w, r, "CUSTOMER", true)
	if u == nil {
		return
	}
	bid, err := id(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	refund, err := s.app.Cancel(u.ID, bid)
	if err != nil {
		fail(w, r, err)
		return
	}
	if isAPI(r) {
		reply(w, 200, map[string]int64{"refund_paise": refund})
		return
	}
	http.Redirect(w, r, "/bookings", http.StatusSeeOther)
}
func (s *server) bookingsPage(w http.ResponseWriter, r *http.Request) {
	u := s.auth(w, r, "CUSTOMER", false)
	if u == nil {
		return
	}
	bookings, err := s.app.Bookings(u.ID, false, 0)
	if err != nil {
		fail(w, r, err)
		return
	}
	s.render(w, r, "bookings", view{Bookings: bookings})
}
func (s *server) bookingsAPI(w http.ResponseWriter, r *http.Request) {
	u := s.auth(w, r, "CUSTOMER", false)
	if u == nil {
		return
	}
	bookings, err := s.app.Bookings(u.ID, false, 0)
	if err != nil {
		fail(w, r, err)
		return
	}
	reply(w, 200, bookings)
}
func (s *server) createEvent(w http.ResponseWriter, r *http.Request) {
	u := s.auth(w, r, "ORGANIZER", true)
	if u == nil {
		return
	}
	var input struct {
		Title         string `json:"title"`
		Venue         string `json:"venue"`
		StartsAt      string `json:"starts_at"`
		PremiumPaise  int64  `json:"premium_paise"`
		StandardPaise int64  `json:"standard_paise"`
		EconomyPaise  int64  `json:"economy_paise"`
	}
	if err := parse(w, r, &input); err != nil {
		fail(w, r, err)
		return
	}
	if !isAPI(r) {
		input.Title = r.FormValue("title")
		input.Venue = r.FormValue("venue")
		input.StartsAt = r.FormValue("starts_at")
		var err error
		input.PremiumPaise, err = strconv.ParseInt(r.FormValue("premium_paise"), 10, 64)
		if err != nil {
			fail(w, r, errInvalid)
			return
		}
		input.StandardPaise, err = strconv.ParseInt(r.FormValue("standard_paise"), 10, 64)
		if err != nil {
			fail(w, r, errInvalid)
			return
		}
		input.EconomyPaise, err = strconv.ParseInt(r.FormValue("economy_paise"), 10, 64)
		if err != nil {
			fail(w, r, errInvalid)
			return
		}
	}
	var start time.Time
	var err error
	if isAPI(r) {
		start, err = time.Parse(time.RFC3339, input.StartsAt)
	} else {
		start, err = time.ParseInLocation("2006-01-02T15:04", input.StartsAt, time.FixedZone("IST", 19800))
	}
	if err != nil {
		fail(w, r, errInvalid)
		return
	}
	eid, err := s.app.CreateEvent(u.ID, input.Title, input.Venue, start, [3]int64{input.PremiumPaise, input.StandardPaise, input.EconomyPaise})
	if err != nil {
		fail(w, r, err)
		return
	}
	if isAPI(r) {
		reply(w, http.StatusCreated, map[string]int64{"id": eid})
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/organizer/events/%d", eid), http.StatusSeeOther)
}
func (s *server) organizerPage(w http.ResponseWriter, r *http.Request) {
	u := s.auth(w, r, "ORGANIZER", false)
	if u == nil {
		return
	}
	events, err := s.app.OwnedEvents(u.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	s.render(w, r, "organizer", view{Events: events})
}
func (s *server) organizerEventPage(w http.ResponseWriter, r *http.Request) {
	u := s.auth(w, r, "ORGANIZER", false)
	if u == nil {
		return
	}
	eid, err := id(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	m, err := s.app.OrganizerMetrics(u.ID, eid)
	if err != nil {
		fail(w, r, err)
		return
	}
	e, err := s.app.Event(eid)
	if err != nil {
		fail(w, r, err)
		return
	}
	bookings, err := s.app.Bookings(u.ID, true, eid)
	if err != nil {
		fail(w, r, err)
		return
	}
	s.render(w, r, "organizer_event", view{Event: e, Bookings: bookings, Metrics: m})
}
func (s *server) organizerEventAPI(w http.ResponseWriter, r *http.Request) {
	u := s.auth(w, r, "ORGANIZER", false)
	if u == nil {
		return
	}
	eid, err := id(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	m, err := s.app.OrganizerMetrics(u.ID, eid)
	if err != nil {
		fail(w, r, err)
		return
	}
	bookings, err := s.app.Bookings(u.ID, true, eid)
	if err != nil {
		fail(w, r, err)
		return
	}
	reply(w, 200, map[string]any{"metrics": m, "bookings": bookings})
}
