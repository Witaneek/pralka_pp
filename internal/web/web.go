// Package web udostępnia interfejs graficzny (Web GUI) oraz REST API systemu
// Pralka++: rejestrację/logowanie z sesjami, podgląd urządzeń i dostępności,
// tworzenie/anulowanie rezerwacji oraz panel administratora. Korzysta z tego
// samego, współdzielonego magazynu co serwer TCP.
package web

import (
	"embed"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"sync"

	"pralka/internal/domain"
	"pralka/internal/store"
)

//go:embed static
var staticFS embed.FS

const cookieName = "pralka_session"

// Server obsługuje żądania HTTP interfejsu webowego i REST API.
type Server struct {
	store    *store.Store
	sessions *sessionStore
	logger   *log.Logger
	static   fs.FS
}

// New tworzy serwer webowy korzystający ze wspólnego magazynu.
func New(st *store.Store, logger *log.Logger) *Server {
	if logger == nil {
		logger = log.Default()
	}
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		panic(err) // katalog static jest osadzany w binarce — błąd oznacza problem kompilacji
	}
	return &Server{
		store:    st,
		sessions: newSessionStore(),
		logger:   logger,
		static:   sub,
	}
}

// Handler buduje router HTTP z wszystkimi trasami API oraz serwowaniem plików
// statycznych interfejsu.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// --- Uwierzytelnianie ---
	mux.HandleFunc("POST /api/register", s.handleRegister)
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
	mux.HandleFunc("GET /api/me", s.auth(s.handleMe))

	// --- Zasoby dostępne dla zalogowanych ---
	mux.HandleFunc("GET /api/devices", s.auth(s.handleDevices))
	mux.HandleFunc("GET /api/programs", s.auth(s.handlePrograms))
	mux.HandleFunc("GET /api/schedule", s.auth(s.handleSchedule))
	mux.HandleFunc("GET /api/reservations", s.auth(s.handleMyReservations))
	mux.HandleFunc("POST /api/reservations", s.auth(s.handleCreateReservation))
	mux.HandleFunc("DELETE /api/reservations/{id}", s.auth(s.handleCancelReservation))

	// --- Panel administratora ---
	mux.HandleFunc("GET /api/admin/users", s.admin(s.handleAdminUsers))
	mux.HandleFunc("PATCH /api/admin/users/{id}", s.admin(s.handleUpdateUserRole))
	mux.HandleFunc("GET /api/admin/reservations", s.admin(s.handleAdminReservations))
	mux.HandleFunc("POST /api/admin/devices", s.admin(s.handleAddDevice))
	mux.HandleFunc("PATCH /api/admin/devices/{id}", s.admin(s.handleUpdateDevice))

	// --- Interfejs graficzny (pliki statyczne) ---
	mux.Handle("GET /", http.FileServerFS(s.static))

	return s.withLogging(mux)
}

// withLogging loguje każde żądanie HTTP.
func (s *Server) withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.logger.Printf("[HTTP] %s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------------------
// Sesje
// ---------------------------------------------------------------------------

type sessionStore struct {
	mu sync.RWMutex
	m  map[string]int // token -> userID
}

func newSessionStore() *sessionStore { return &sessionStore{m: make(map[string]int)} }

func (ss *sessionStore) set(token string, userID int) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.m[token] = userID
}

func (ss *sessionStore) get(token string) (int, bool) {
	ss.mu.RLock()
	defer ss.mu.RUnlock()
	id, ok := ss.m[token]
	return id, ok
}

func (ss *sessionStore) delete(token string) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	delete(ss.m, token)
}

// ---------------------------------------------------------------------------
// Uwierzytelnianie żądań
// ---------------------------------------------------------------------------

// authedHandler to handler mający dostęp do zalogowanego użytkownika.
type authedHandler func(w http.ResponseWriter, r *http.Request, user domain.User)

// userFromRequest odczytuje zalogowanego użytkownika z ciasteczka sesji.
func (s *Server) userFromRequest(r *http.Request) (domain.User, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return domain.User{}, false
	}
	userID, ok := s.sessions.get(c.Value)
	if !ok {
		return domain.User{}, false
	}
	return s.store.GetUser(userID)
}

// auth wymaga zalogowanego użytkownika.
func (s *Server) auth(h authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := s.userFromRequest(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "wymagane logowanie")
			return
		}
		h(w, r, u)
	}
}

// admin wymaga zalogowanego administratora.
func (s *Server) admin(h authedHandler) http.HandlerFunc {
	return s.auth(func(w http.ResponseWriter, r *http.Request, u domain.User) {
		if !u.IsAdmin() {
			writeErr(w, http.StatusForbidden, "wymagane uprawnienia administratora")
			return
		}
		h(w, r, u)
	})
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   24 * 60 * 60,
	})
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
}

// ---------------------------------------------------------------------------
// Pomocnicze funkcje JSON
// ---------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(r *http.Request, dst any) error {
	return json.NewDecoder(r.Body).Decode(dst)
}
