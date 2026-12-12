package seatly

import (
	"crypto/subtle"
	"embed"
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
)

//go:embed web/*
var web embed.FS

var ist = time.FixedZone("IST", 5*3600+30*60)
var pages = template.Must(template.New("pages").Funcs(template.FuncMap{
	"money":     money,
	"when":      func(n int64) string { return time.Unix(n, 0).In(ist).Format("02 Jan 2006, 03:04 PM IST") },
	"seatname":  func(s Seat) string { return fmt.Sprintf("%s%d", s.Row, s.Number) },
	"datevalue": func(n int64) string { return time.Unix(n, 0).UTC().Format("2006-01-02T15:04") },
}).ParseFS(web, "web/*.html"))

func money(n int64) string {
	digits := strconv.FormatInt(n/100, 10)
	var grouped strings.Builder
	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(digit)
	}
	return fmt.Sprintf("₹%s.%02d", grouped.String(), n%100)
}

type view struct {
	User     User
	CSRF     string
	Events   []Event
	Event    Event
	Seats    []Seat
	Bookings []Booking
	Booking  Booking
	Report   EventReport
	Error    string
	Now      int64
}

func (a *App) current(r *http.Request) (User, string, error) {
	c, err := r.Cookie("seatly_session")
	if err != nil {
		return User{}, "", ErrForbidden
	}
	return a.Session(c.Value)
}
func (a *App) base(r *http.Request) view {
	u, csrf, _ := a.current(r)
	return view{User: u, CSRF: csrf, Now: a.Now().Unix()}
}
func (a *App) render(w http.ResponseWriter, name string, v view, status int) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := pages.ExecuteTemplate(w, name, v); err != nil { // Template failures are logged by the server, never exposed to visitors.
		fmt.Printf("template %s: %v\n", name, err)
	}
}
func code(err error) string {
	switch {
	case errors.Is(err, ErrTaken):
		return "seat_taken"
	case errors.Is(err, ErrInvalid):
		return "invalid_request"
	case errors.Is(err, ErrNotFound):
		return "not_found"
	case errors.Is(err, ErrForbidden):
		return "forbidden"
	case errors.Is(err, ErrExpired):
		return "hold_expired"
	case errors.Is(err, ErrStarted):
		return "event_started"
	case errors.Is(err, ErrTooLate):
		return "too_late_to_cancel"
	default:
		if err != nil && err.Error() == "invalid_credentials" {
			return "invalid_credentials"
		}
		return "internal_error"
	}
}
func status(err error) int {
	switch code(err) {
	case "invalid_request":
		return 400
	case "invalid_credentials":
		return 401
	case "forbidden":
		return 403
	case "not_found":
		return 404
	case "seat_taken", "hold_expired", "event_started", "too_late_to_cancel":
		return 409
	default:
		return 500
	}
}
func apiError(w http.ResponseWriter, err error) {
	writeJSON(w, status(err), map[string]string{"error": code(err)})
}
func writeJSON(w http.ResponseWriter, s int, x any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(s)
	_ = json.NewEncoder(w).Encode(x)
}
func parseJSON(r *http.Request, out any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(out); err != nil {
		return ErrInvalid
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return ErrInvalid
	}
	return nil
}
func id(r *http.Request) (int64, error) {
	n, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || n <= 0 {
		return 0, ErrInvalid
	}
	return n, nil
}
func formID(r *http.Request) (int64, error) { return id(r) }
func (a *App) gate(w http.ResponseWriter, r *http.Request, role string, write bool) (User, bool) {
	u, csrf, err := a.current(r)
	if err != nil {
		apiError(w, ErrForbidden)
		return u, false
	}
	if role != "" && u.Role != role {
		apiError(w, ErrForbidden)
		return u, false
	}
	if write && subtle.ConstantTimeCompare([]byte(csrf), []byte(r.Header.Get("X-CSRF-Token"))) != 1 {
		apiError(w, ErrForbidden)
		return u, false
	}
	return u, true
}
func (a *App) formGate(w http.ResponseWriter, r *http.Request, role string) (User, bool) {
	u, csrf, err := a.current(r)
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return u, false
	}
	if (role != "" && u.Role != role) || subtle.ConstantTimeCompare([]byte(csrf), []byte(r.FormValue("csrf"))) != 1 {
		a.render(w, "message", view{Error: "Access denied or session expired."}, http.StatusForbidden)
		return u, false
	}
	return u, true
}
func (a *App) cookie(w http.ResponseWriter, r *http.Request, t string, age int) {
	http.SetCookie(w, &http.Cookie{Name: "seatly_session", Value: t, Path: "/", MaxAge: age, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil})
}
func (a *App) Router() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /static/style.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		data, _ := web.ReadFile("web/style.css")
		_, _ = w.Write(data)
	})
	m.HandleFunc("GET /static/seats.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		data, _ := web.ReadFile("web/seats.js")
		_, _ = w.Write(data)
	})
	m.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		v := a.base(r)
		v.Events, _ = a.Events(true)
		a.render(w, "home", v, 200)
	})
	m.HandleFunc("GET /signup", func(w http.ResponseWriter, r *http.Request) { a.render(w, "signup", a.base(r), 200) })
	m.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) { a.render(w, "login", a.base(r), 200) })
	m.HandleFunc("POST /signup", func(w http.ResponseWriter, r *http.Request) {
		if err := a.Register(r.FormValue("email"), r.FormValue("password")); err != nil {
			a.render(w, "signup", view{Error: "Use a valid email and password of 8–72 characters."}, 400)
			return
		}
		http.Redirect(w, r, "/login", 303)
	})
	m.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		_, t, _, err := a.Login(r.FormValue("email"), r.FormValue("password"))
		if err != nil {
			a.render(w, "login", view{Error: "Incorrect email or password."}, 401)
			return
		}
		a.cookie(w, r, t, int(sessionDuration.Seconds()))
		http.Redirect(w, r, "/", 303)
	})
	m.HandleFunc("POST /logout", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := a.formGate(w, r, ""); ok {
			c, _ := r.Cookie("seatly_session")
			a.Logout(c.Value)
			a.cookie(w, r, "", -1)
			http.Redirect(w, r, "/", 303)
		}
	})
	m.HandleFunc("GET /events/{id}", func(w http.ResponseWriter, r *http.Request) {
		n, err := id(r)
		if err != nil {
			a.render(w, "message", view{Error: "Event not found."}, 404)
			return
		}
		e, err := a.Event(n)
		if err != nil {
			a.render(w, "message", view{Error: "Event not found."}, 404)
			return
		}
		seats, err := a.Seats(n)
		if err != nil {
			a.render(w, "message", view{Error: "Seats unavailable."}, 500)
			return
		}
		v := a.base(r)
		v.Event = e
		v.Seats = seats
		a.render(w, "event", v, 200)
	})
	m.HandleFunc("GET /my-bookings", func(w http.ResponseWriter, r *http.Request) {
		u, _, err := a.current(r)
		if err != nil {
			http.Redirect(w, r, "/login", 303)
			return
		}
		if u.Role != "CUSTOMER" {
			a.render(w, "message", view{Error: "Customer account required."}, 403)
			return
		}
		v := a.base(r)
		v.Bookings, err = a.Bookings(u)
		if err != nil {
			a.render(w, "message", view{Error: "Unable to load bookings."}, 500)
			return
		}
		a.render(w, "bookings", v, 200)
	})
	m.HandleFunc("GET /organizer", func(w http.ResponseWriter, r *http.Request) {
		u, _, err := a.current(r)
		if err != nil || u.Role != "ORGANIZER" {
			a.render(w, "message", view{Error: "Organizer account required."}, 403)
			return
		}
		v := a.base(r)
		all, _ := a.Events(false)
		for _, e := range all {
			if e.OrganizerID == u.ID {
				v.Events = append(v.Events, e)
			}
		}
		a.render(w, "organizer", v, 200)
	})
	m.HandleFunc("GET /organizer/events/{id}", func(w http.ResponseWriter, r *http.Request) {
		u, _, err := a.current(r)
		if err != nil {
			a.render(w, "message", view{Error: "Access denied."}, 403)
			return
		}
		n, err := id(r)
		if err != nil {
			a.render(w, "message", view{Error: "Event not found."}, 404)
			return
		}
		rep, err := a.Report(u, n)
		if err != nil {
			a.render(w, "message", view{Error: "Access denied or event not found."}, status(err))
			return
		}
		v := a.base(r)
		v.Report = rep
		a.render(w, "report", v, 200)
	})
	m.HandleFunc("POST /events", func(w http.ResponseWriter, r *http.Request) {
		u, ok := a.formGate(w, r, "ORGANIZER")
		if !ok {
			return
		}
		e, err := eventForm(r)
		if err == nil {
			var eid int64
			eid, err = a.CreateEvent(u, e)
			if err == nil {
				http.Redirect(w, r, fmt.Sprintf("/organizer/events/%d", eid), 303)
				return
			}
		}
		v := a.base(r)
		v.Error = "Check the title, venue, future UTC date, and positive prices in paise."
		a.render(w, "organizer", v, 400)
	})
	m.HandleFunc("POST /events/{id}/holds", func(w http.ResponseWriter, r *http.Request) {
		u, ok := a.formGate(w, r, "CUSTOMER")
		if !ok {
			return
		}
		n, err := formID(r)
		if err != nil {
			a.formError(w, err)
			return
		}
		seats, err := formSeats(r.Form["seats"])
		if err != nil {
			a.formError(w, err)
			return
		}
		b, err := a.Hold(u, n, seats)
		if err != nil {
			a.formError(w, err)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/my-bookings#booking-%d", b.ID), 303)
	})
	m.HandleFunc("POST /bookings/{id}/confirm", func(w http.ResponseWriter, r *http.Request) { a.formTransition(w, r, true) })
	m.HandleFunc("POST /bookings/{id}/cancel", func(w http.ResponseWriter, r *http.Request) { a.formTransition(w, r, false) })
	m.HandleFunc("POST /api/signup", func(w http.ResponseWriter, r *http.Request) {
		var x struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := parseJSON(r, &x); err != nil {
			apiError(w, err)
			return
		}
		if err := a.Register(x.Email, x.Password); err != nil {
			apiError(w, err)
			return
		}
		writeJSON(w, 201, map[string]string{"status": "created"})
	})
	m.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		var x struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := parseJSON(r, &x); err != nil {
			apiError(w, err)
			return
		}
		u, t, csrf, err := a.Login(x.Email, x.Password)
		if err != nil {
			apiError(w, err)
			return
		}
		a.cookie(w, r, t, int(sessionDuration.Seconds()))
		writeJSON(w, 200, map[string]any{"user": u, "csrf_token": csrf})
	})
	m.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		_, ok := a.gate(w, r, "", true)
		if !ok {
			return
		}
		c, _ := r.Cookie("seatly_session")
		a.Logout(c.Value)
		a.cookie(w, r, "", -1)
		writeJSON(w, 200, map[string]string{"status": "logged_out"})
	})
	m.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		events, err := a.Events(true)
		if err != nil {
			apiError(w, err)
			return
		}
		writeJSON(w, 200, events)
	})
	m.HandleFunc("POST /api/events", func(w http.ResponseWriter, r *http.Request) {
		u, ok := a.gate(w, r, "ORGANIZER", true)
		if !ok {
			return
		}
		var e Event
		if err := parseJSON(r, &e); err != nil {
			apiError(w, err)
			return
		}
		n, err := a.CreateEvent(u, e)
		if err != nil {
			apiError(w, err)
			return
		}
		e, err = a.Event(n)
		if err != nil {
			apiError(w, err)
			return
		}
		writeJSON(w, 201, e)
	})
	m.HandleFunc("GET /api/events/{id}/seats", func(w http.ResponseWriter, r *http.Request) {
		n, err := id(r)
		if err != nil {
			apiError(w, err)
			return
		}
		seats, err := a.Seats(n)
		if err != nil {
			apiError(w, err)
			return
		}
		writeJSON(w, 200, seats)
	})
	m.HandleFunc("POST /api/events/{id}/holds", func(w http.ResponseWriter, r *http.Request) {
		u, ok := a.gate(w, r, "CUSTOMER", true)
		if !ok {
			return
		}
		n, err := id(r)
		if err != nil {
			apiError(w, err)
			return
		}
		var x struct {
			Seats []Seat `json:"seats"`
		}
		if err = parseJSON(r, &x); err != nil {
			apiError(w, err)
			return
		}
		b, err := a.Hold(u, n, x.Seats)
		if err != nil {
			apiError(w, err)
			return
		}
		writeJSON(w, 201, b)
	})
	m.HandleFunc("GET /api/bookings", func(w http.ResponseWriter, r *http.Request) {
		u, ok := a.gate(w, r, "CUSTOMER", false)
		if !ok {
			return
		}
		bs, err := a.Bookings(u)
		if err != nil {
			apiError(w, err)
			return
		}
		writeJSON(w, 200, bs)
	})
	m.HandleFunc("POST /api/bookings/{id}/confirm", func(w http.ResponseWriter, r *http.Request) { a.apiTransition(w, r, true) })
	m.HandleFunc("POST /api/bookings/{id}/cancel", func(w http.ResponseWriter, r *http.Request) { a.apiTransition(w, r, false) })
	m.HandleFunc("GET /api/organizer/events/{id}/report", func(w http.ResponseWriter, r *http.Request) {
		u, ok := a.gate(w, r, "ORGANIZER", false)
		if !ok {
			return
		}
		n, err := id(r)
		if err != nil {
			apiError(w, err)
			return
		}
		rep, err := a.Report(u, n)
		if err != nil {
			apiError(w, err)
			return
		}
		writeJSON(w, 200, rep)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.Header.Get("Origin") != "" {
			origin, err := url.Parse(r.Header.Get("Origin"))
			if err != nil || origin.Host != r.Host || (origin.Scheme != "http" && origin.Scheme != "https") {
				if strings.HasPrefix(r.URL.Path, "/api/") {
					apiError(w, ErrForbidden)
				} else {
					a.render(w, "message", view{Error: "Cross-site request denied."}, http.StatusForbidden)
				}
				return
			}
		}
		m.ServeHTTP(w, r)
	})
}
func (a *App) formError(w http.ResponseWriter, err error) {
	message := strings.ReplaceAll(code(err), "_", " ")
	a.render(w, "message", view{Error: message + ". Please go back and try again."}, status(err))
}
func (a *App) formTransition(w http.ResponseWriter, r *http.Request, confirm bool) {
	u, ok := a.formGate(w, r, "CUSTOMER")
	if !ok {
		return
	}
	n, err := id(r)
	if err != nil {
		a.formError(w, err)
		return
	}
	if confirm {
		_, err = a.Confirm(u, n)
	} else {
		_, err = a.Cancel(u, n)
	}
	if err != nil {
		a.formError(w, err)
		return
	}
	http.Redirect(w, r, "/my-bookings", 303)
}
func (a *App) apiTransition(w http.ResponseWriter, r *http.Request, confirm bool) {
	u, ok := a.gate(w, r, "CUSTOMER", true)
	if !ok {
		return
	}
	n, err := id(r)
	if err != nil {
		apiError(w, err)
		return
	}
	var b Booking
	if confirm {
		b, err = a.Confirm(u, n)
	} else {
		b, err = a.Cancel(u, n)
	}
	if err != nil {
		apiError(w, err)
		return
	}
	writeJSON(w, 200, b)
}
func eventForm(r *http.Request) (Event, error) {
	var e Event
	e.Title = r.FormValue("title")
	e.Venue = r.FormValue("venue")
	t, err := time.Parse("2006-01-02T15:04", r.FormValue("start_at"))
	if err != nil {
		return e, ErrInvalid
	}
	e.StartAt = t.Unix()
	e.Premium, err = strconv.ParseInt(r.FormValue("premium_paise"), 10, 64)
	if err != nil {
		return e, ErrInvalid
	}
	e.Standard, err = strconv.ParseInt(r.FormValue("standard_paise"), 10, 64)
	if err != nil {
		return e, ErrInvalid
	}
	e.Economy, err = strconv.ParseInt(r.FormValue("economy_paise"), 10, 64)
	if err != nil {
		return e, ErrInvalid
	}
	return e, nil
}
func formSeats(raw []string) ([]Seat, error) {
	out := []Seat{}
	for _, value := range raw {
		if len(value) < 2 {
			return nil, ErrInvalid
		}
		n, err := strconv.Atoi(value[1:])
		if err != nil {
			return nil, ErrInvalid
		}
		out = append(out, Seat{Row: value[:1], Number: n})
	}
	return out, nil
}
