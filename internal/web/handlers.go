package web

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"pralka/internal/auth"
	"pralka/internal/domain"
	"pralka/internal/store"
)

// ---------------------------------------------------------------------------
// Widoki (DTO) zwracane do interfejsu
// ---------------------------------------------------------------------------

type userView struct {
	UserID int    `json:"userId"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Role   string `json:"role"`
}

func toUserView(u domain.User) userView {
	return userView{UserID: u.UserID, Name: u.Name, Email: u.Email, Role: string(u.Role)}
}

type reservationView struct {
	ReservationID int    `json:"reservationId"`
	UserID        int    `json:"userId"`
	UserName      string `json:"userName,omitempty"`
	DeviceID      int    `json:"deviceId"`
	DeviceType    string `json:"deviceType"`
	ProgramID     int    `json:"programId"`
	ProgramName   string `json:"programName,omitempty"`
	From          string `json:"from"`
	To            string `json:"to"`
	Status        string `json:"status"`
}

func (s *Server) toReservationView(r domain.Reservation, includeUser bool) reservationView {
	v := reservationView{
		ReservationID: r.ReservationID,
		UserID:        r.UserID,
		DeviceID:      r.DeviceID,
		ProgramID:     r.ProgramID,
		From:          r.DateFrom.Format(time.RFC3339),
		To:            r.DateTo.Format(time.RFC3339),
		Status:        r.Status,
	}
	if d, ok := s.store.Get("device", r.DeviceID); ok {
		v.DeviceType = d.(domain.Device).Type
	}
	if r.ProgramID != 0 {
		if p, ok := s.store.Get("program", r.ProgramID); ok {
			v.ProgramName = p.(domain.Program).Name
		}
	}
	if includeUser {
		if u, ok := s.store.GetUser(r.UserID); ok {
			v.UserName = u.Name
		}
	}
	return v
}

// ---------------------------------------------------------------------------
// Uwierzytelnianie
// ---------------------------------------------------------------------------

type registerReq struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "nieprawidłowe dane wejściowe")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Name == "" || !strings.Contains(req.Email, "@") || len(req.Password) < 6 {
		writeErr(w, http.StatusBadRequest, "podaj imię, poprawny e-mail oraz hasło (min. 6 znaków)")
		return
	}

	u, err := s.store.Register(req.Name, req.Email, req.Password)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrEmailTaken) {
			status = http.StatusConflict
		}
		writeErr(w, status, err.Error())
		return
	}
	s.startSession(w, u.UserID)
	writeJSON(w, http.StatusCreated, toUserView(u))
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "nieprawidłowe dane wejściowe")
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	u, err := s.store.Authenticate(req.Email, req.Password)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, store.ErrInvalidLogin.Error())
		return
	}
	s.startSession(w, u.UserID)
	writeJSON(w, http.StatusOK, toUserView(u))
}

func (s *Server) startSession(w http.ResponseWriter, userID int) {
	token, err := auth.NewToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "nie udało się utworzyć sesji")
		return
	}
	s.sessions.set(token, userID)
	s.setSessionCookie(w, token)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.sessions.delete(c.Value)
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request, u domain.User) {
	writeJSON(w, http.StatusOK, toUserView(u))
}

// ---------------------------------------------------------------------------
// Urządzenia, programy, dostępność
// ---------------------------------------------------------------------------

// deviceView rozszerza urządzenie o policzony w czasie rzeczywistym status
// zajętości (czy w tej chwili trwa na nim aktywna rezerwacja).
type deviceView struct {
	DeviceID  int    `json:"DeviceID"`
	Type      string `json:"Type"`
	Status    string `json:"Status"`              // status serwisowy: available | unavailable
	Busy      bool   `json:"busy"`                // czy zajęte w tej chwili
	BusyUntil string `json:"busyUntil,omitempty"` // do kiedy (RFC3339), gdy zajęte
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request, _ domain.User) {
	busy := s.store.DeviceBusyMap(time.Now())
	devices := s.store.Devices()
	views := make([]deviceView, 0, len(devices))
	for _, d := range devices {
		v := deviceView{DeviceID: d.DeviceID, Type: d.Type, Status: d.Status}
		if until, ok := busy[d.DeviceID]; ok {
			v.Busy = true
			v.BusyUntil = until.Format(time.RFC3339)
		}
		views = append(views, v)
	}
	writeJSON(w, http.StatusOK, views)
}

func (s *Server) handlePrograms(w http.ResponseWriter, r *http.Request, _ domain.User) {
	writeJSON(w, http.StatusOK, s.store.Programs())
}

// handleSchedule zwraca wszystkie aktywne rezerwacje (podgląd dostępności
// urządzeń w czasie rzeczywistym).
func (s *Server) handleSchedule(w http.ResponseWriter, r *http.Request, _ domain.User) {
	active := s.store.ActiveReservations()
	views := make([]reservationView, 0, len(active))
	for _, res := range active {
		views = append(views, s.toReservationView(res, false))
	}
	writeJSON(w, http.StatusOK, views)
}

// ---------------------------------------------------------------------------
// Rezerwacje
// ---------------------------------------------------------------------------

func (s *Server) handleMyReservations(w http.ResponseWriter, r *http.Request, u domain.User) {
	mine := s.store.ReservationsByUser(u.UserID)
	views := make([]reservationView, 0, len(mine))
	for _, res := range mine {
		views = append(views, s.toReservationView(res, false))
	}
	writeJSON(w, http.StatusOK, views)
}

type createReservationReq struct {
	DeviceID  int    `json:"deviceId"`
	ProgramID int    `json:"programId"`
	From      string `json:"from"`
	To        string `json:"to"`
}

func (s *Server) handleCreateReservation(w http.ResponseWriter, r *http.Request, u domain.User) {
	var req createReservationReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "nieprawidłowe dane wejściowe")
		return
	}
	from, err := parseTime(req.From)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	to, err := parseTime(req.To)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	res, err := s.store.CreateReservation(u.UserID, req.DeviceID, req.ProgramID, from, to)
	if err != nil {
		writeErr(w, reservationErrStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, s.toReservationView(res, false))
}

func (s *Server) handleCancelReservation(w http.ResponseWriter, r *http.Request, u domain.User) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "nieprawidłowy identyfikator rezerwacji")
		return
	}
	if err := s.store.CancelReservation(id, u); err != nil {
		writeErr(w, reservationErrStatus(err), err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// reservationErrStatus mapuje błędy biznesowe na kody HTTP.
func reservationErrStatus(err error) int {
	switch {
	case errors.Is(err, store.ErrTimeConflict),
		errors.Is(err, store.ErrDailyLimit),
		errors.Is(err, store.ErrDeviceUnavail):
		return http.StatusConflict
	case errors.Is(err, store.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, store.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, store.ErrInvalidRange), errors.Is(err, store.ErrProgramMismatch):
		return http.StatusBadRequest
	default:
		return http.StatusBadRequest
	}
}

// ---------------------------------------------------------------------------
// Panel administratora
// ---------------------------------------------------------------------------

func (s *Server) handleAdminUsers(w http.ResponseWriter, r *http.Request, _ domain.User) {
	users := s.store.Users()
	views := make([]userView, 0, len(users))
	for _, u := range users {
		views = append(views, toUserView(u))
	}
	writeJSON(w, http.StatusOK, views)
}

type updateUserRoleReq struct {
	Role string `json:"role"`
}

// handleUpdateUserRole pozwala administratorowi zmienić rolę użytkownika
// (np. mianować kolejnego administratora).
func (s *Server) handleUpdateUserRole(w http.ResponseWriter, r *http.Request, admin domain.User) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "nieprawidłowy identyfikator użytkownika")
		return
	}
	var req updateUserRoleReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "nieprawidłowe dane wejściowe")
		return
	}
	u, err := s.store.SetUserRole(id, domain.Role(req.Role), admin)
	if err != nil {
		var status int
		switch {
		case errors.Is(err, store.ErrNotFound):
			status = http.StatusNotFound
		case errors.Is(err, store.ErrForbidden):
			status = http.StatusForbidden
		case errors.Is(err, store.ErrLastAdmin):
			status = http.StatusConflict
		default:
			status = http.StatusBadRequest
		}
		writeErr(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, toUserView(u))
}

func (s *Server) handleAdminReservations(w http.ResponseWriter, r *http.Request, _ domain.User) {
	all := s.store.AllReservations()
	views := make([]reservationView, 0, len(all))
	for _, res := range all {
		views = append(views, s.toReservationView(res, true))
	}
	writeJSON(w, http.StatusOK, views)
}

type addDeviceReq struct {
	Type   string `json:"type"`
	Status string `json:"status"`
}

func (s *Server) handleAddDevice(w http.ResponseWriter, r *http.Request, _ domain.User) {
	var req addDeviceReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "nieprawidłowe dane wejściowe")
		return
	}
	if req.Status == "" {
		req.Status = domain.StatusAvailable
	}
	d, err := s.store.AddDevice(req.Type, req.Status)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

type updateDeviceReq struct {
	Status string `json:"status"`
}

func (s *Server) handleUpdateDevice(w http.ResponseWriter, r *http.Request, _ domain.User) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "nieprawidłowy identyfikator urządzenia")
		return
	}
	var req updateDeviceReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "nieprawidłowe dane wejściowe")
		return
	}
	d, err := s.store.UpdateDeviceStatus(id, req.Status)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeErr(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// ---------------------------------------------------------------------------
// Pomocnicze
// ---------------------------------------------------------------------------

// parseTime akceptuje kilka formatów daty/godziny (m.in. format pola
// <input type="datetime-local"> oraz RFC3339), interpretując je w strefie
// lokalnej.
func parseTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04",
	}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("nieprawidłowy format daty: %q", s)
}
