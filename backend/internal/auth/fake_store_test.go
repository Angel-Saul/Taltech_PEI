package auth

import (
	"context"
	"strings"
	"sync"
	"time"

	"sei-api/internal/apperr"
	"sei-api/internal/audit"
)

// fakeHasher evita el costo de bcrypt en las pruebas unitarias.
type fakeHasher struct{}

func (fakeHasher) Hash(p string) (string, error) { return "h:" + p, nil }
func (fakeHasher) Compare(h, p string) error {
	if h == "h:"+p {
		return nil
	}
	return ErrPasswordMismatch
}

// fakeStore es un almacén en memoria que imita las transacciones:
// si fn devuelve error, se restaura el estado previo (rollback).
type fakeStore struct {
	mu      sync.Mutex
	users   map[int64]*User
	grants  map[int64]Grants // por usuario
	tokens  map[string]*RefreshToken
	nextTok int64
	audits  []audit.Event
}

func newFakeStore() *fakeStore {
	return &fakeStore{users: map[int64]*User{}, grants: map[int64]Grants{}, tokens: map[string]*RefreshToken{}}
}

func (s *fakeStore) addUser(u User, g Grants) {
	cp := u
	s.users[u.ID] = &cp
	s.grants[u.ID] = g
}

type snapshot struct {
	users  map[int64]User
	tokens map[string]RefreshToken
	audits int
	next   int64
}

func (s *fakeStore) snap() snapshot {
	sn := snapshot{users: map[int64]User{}, tokens: map[string]RefreshToken{}, audits: len(s.audits), next: s.nextTok}
	for k, v := range s.users {
		sn.users[k] = *v
	}
	for k, v := range s.tokens {
		sn.tokens[k] = *v
	}
	return sn
}

func (s *fakeStore) restore(sn snapshot) {
	s.users = map[int64]*User{}
	for k, v := range sn.users {
		cp := v
		s.users[k] = &cp
	}
	s.tokens = map[string]*RefreshToken{}
	for k, v := range sn.tokens {
		cp := v
		s.tokens[k] = &cp
	}
	s.audits = s.audits[:sn.audits]
	s.nextTok = sn.next
}

func (s *fakeStore) InTx(ctx context.Context, fn func(TxStore) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sn := s.snap()
	if err := fn(s); err != nil {
		s.restore(sn)
		return err
	}
	return nil
}

func (s *fakeStore) actions() []string {
	out := make([]string, len(s.audits))
	for i, a := range s.audits {
		out[i] = a.Action
	}
	return out
}

func (s *fakeStore) activeTokens(userID int64) int {
	n := 0
	for _, t := range s.tokens {
		if t.UserID == userID && !t.Revoked {
			n++
		}
	}
	return n
}

// --- TxStore ---

func (s *fakeStore) UserByEmail(_ context.Context, email string) (*User, error) {
	for _, u := range s.users {
		if strings.EqualFold(u.Email, email) {
			cp := *u
			return &cp, nil
		}
	}
	return nil, apperr.NotFound("El usuario no existe.")
}

func (s *fakeStore) UserByID(_ context.Context, id int64) (*User, error) {
	u, ok := s.users[id]
	if !ok {
		return nil, apperr.NotFound("El usuario no existe.")
	}
	cp := *u
	return &cp, nil
}

func (s *fakeStore) UserByIDForUpdate(ctx context.Context, id int64) (*User, error) {
	return s.UserByID(ctx, id)
}

func (s *fakeStore) Grants(_ context.Context, userID int64, _ int) (Grants, error) {
	return s.grants[userID], nil
}

func (s *fakeStore) SetLoginFailure(_ context.Context, id int64, attempts int, lockedUntil *time.Time) error {
	s.users[id].FailedAttempts = attempts
	s.users[id].LockedUntil = lockedUntil
	return nil
}

func (s *fakeStore) SetLoginSuccess(_ context.Context, id int64, at time.Time) error {
	u := s.users[id]
	u.FailedAttempts, u.LockedUntil, u.LastAccess = 0, nil, &at
	return nil
}

func (s *fakeStore) InsertRefreshToken(_ context.Context, userID int64, hash string, exp time.Time) error {
	s.nextTok++
	s.tokens[hash] = &RefreshToken{ID: s.nextTok, UserID: userID, ExpiresAt: exp}
	return nil
}

func (s *fakeStore) RefreshTokenForUpdate(_ context.Context, hash string) (*RefreshToken, error) {
	t, ok := s.tokens[hash]
	if !ok {
		return nil, apperr.NotFound("El token no existe.")
	}
	cp := *t
	return &cp, nil
}

func (s *fakeStore) RevokeRefreshToken(_ context.Context, id int64) error {
	for _, t := range s.tokens {
		if t.ID == id {
			t.Revoked = true
		}
	}
	return nil
}

func (s *fakeStore) RevokeAllRefreshTokens(_ context.Context, userID int64) (int64, error) {
	var n int64
	for _, t := range s.tokens {
		if t.UserID == userID && !t.Revoked {
			t.Revoked = true
			n++
		}
	}
	return n, nil
}

func (s *fakeStore) UpdatePassword(_ context.Context, id int64, hash string) error {
	s.users[id].PasswordHash = hash
	s.users[id].MustChangePass = false
	return nil
}

func (s *fakeStore) UpdateProfile(_ context.Context, id int64, p ProfileUpdate) error {
	u := s.users[id]
	if p.Nombre != nil {
		u.Nombre = *p.Nombre
	}
	if p.Apellido != nil {
		u.Apellido = *p.Apellido
	}
	if p.FotoURL != nil {
		u.FotoURL = *p.FotoURL
	}
	return nil
}

func (s *fakeStore) Audit(_ context.Context, e audit.Event) error {
	s.audits = append(s.audits, e)
	return nil
}
