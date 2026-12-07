package user

import (
	"context"
	"strings"
	"time"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/database"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/dbtype"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/jet/model"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/httpx"
)

// store is what the service needs from persistence. It is declared here, by
// the consumer, so tests can pass a fake and the service never sees go-jet.
type store interface {
	Create(ctx context.Context, u model.User) (model.User, error)
	Get(ctx context.Context, id dbtype.UUID) (Detail, error)
	Update(ctx context.Context, id dbtype.UUID, patch Patch) (model.User, error)
	List(ctx context.Context, f Filter) ([]model.User, int64, error)
}

// Service holds the user business rules, including the Prisma Client
// behavior the database does not have: UUIDv7 ids and updatedAt. On create,
// createdAt and updatedAt get the same instant, as they would in Prisma.
type Service struct {
	store store
	now   func() time.Time
	newID func() dbtype.UUID
}

// NewService returns a Service on s.
func NewService(s store) *Service {
	return &Service{store: s, now: time.Now, newID: dbtype.NewV7}
}

// errEmailTaken is the 409 for the User_email_key unique index.
func errEmailTaken(cause error) error {
	return httpx.Conflict("Email already registered").WithCause(cause)
}

// Create creates a user. Email is stored lowercase, so the unique index is
// effectively case-insensitive (the same rule as template-typescript-back-end).
func (s *Service) Create(ctx context.Context, name, email string) (model.User, error) {
	id := s.newID()
	now := s.now()
	u, err := s.store.Create(ctx, model.User{
		ID:        id,
		Email:     strings.ToLower(email),
		Name:      name,
		CreatedAt: now,
		UpdatedAt: now,
	})
	if _, dup := database.UniqueViolation(err); dup {
		return model.User{}, errEmailTaken(err)
	}
	return u, err
}

// Get returns a user with its credential status.
func (s *Service) Get(ctx context.Context, id dbtype.UUID) (Detail, error) {
	d, err := s.store.Get(ctx, id)
	if database.IsNotFound(err) {
		return Detail{}, httpx.NotFound("User not found").WithCause(err)
	}
	return d, err
}

// Changes is the input of Update; nil fields stay unchanged.
type Changes struct {
	Name  *string
	Email *string
}

// Update applies the changes.
func (s *Service) Update(ctx context.Context, id dbtype.UUID, ch Changes) (model.User, error) {
	patch := Patch(ch)
	if ch.Email != nil {
		lower := strings.ToLower(*ch.Email)
		patch.Email = &lower
	}
	u, err := s.store.Update(ctx, id, patch)
	if database.IsNotFound(err) {
		return model.User{}, httpx.NotFound("User not found").WithCause(err)
	}
	if _, dup := database.UniqueViolation(err); dup {
		return model.User{}, errEmailTaken(err)
	}
	return u, err
}

// List returns one page and its pagination meta.
func (s *Service) List(ctx context.Context, page httpx.PageQuery, f Filter) ([]model.User, httpx.PageMeta, error) {
	f.Limit = int64(page.PageSize)
	f.Offset = int64(page.Offset())
	items, total, err := s.store.List(ctx, f)
	if err != nil {
		return nil, httpx.PageMeta{}, err
	}
	return items, httpx.NewPageMeta(page, total), nil
}
