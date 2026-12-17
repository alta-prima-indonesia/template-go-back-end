// Package user is the example module on the User model of the Prisma schema
// in db/prisma (the same schema as template-typescript-back-end). It shows
// the module layout (handler → service → repository), go-jet queries,
// dynamic filters and a nested relation. Replace or extend it in a real project.
package user

import (
	"database/sql"

	"github.com/labstack/echo/v5"

	"github.com/alta-prima-indonesia/template-go-back-end/internal/database/dbtype"
	"github.com/alta-prima-indonesia/template-go-back-end/internal/httpx"
)

// Handler binds requests, calls the service and writes envelopes. No SQL and
// no business rules here.
type Handler struct {
	svc *Service
}

// NewHandler wires the module on db.
func NewHandler(db *sql.DB) *Handler {
	return &Handler{svc: NewService(NewRepository(db))}
}

// Register mounts the routes on g (the API-key-protected /v1 group).
func (h *Handler) Register(g *echo.Group) {
	g.GET("/users", h.List)
	g.POST("/users", h.Create)
	g.GET("/users/:id", h.Get)
	g.PATCH("/users/:id", h.Update)
}

type idParam struct {
	ID string `param:"id" validate:"required,uuid"`
}

type createRequest struct {
	Email string `json:"email" validate:"required,email,max=255"`
	Name  string `json:"name"  validate:"required,max=100"`
}

// Create handles POST /v1/users.
func (h *Handler) Create(c *echo.Context) error {
	req, err := httpx.Bind[createRequest](c)
	if err != nil {
		return err
	}
	out, err := h.svc.Create(c.Request().Context(), req.Name, req.Email)
	if err != nil {
		return err
	}
	return httpx.Created(c, out, "User created")
}

// Get handles GET /v1/users/:id (with its credential status).
func (h *Handler) Get(c *echo.Context) error {
	req, err := httpx.Bind[idParam](c)
	if err != nil {
		return err
	}
	out, err := h.svc.Get(c.Request().Context(), dbtype.MustParse(req.ID))
	if err != nil {
		return err
	}
	return httpx.OK(c, out, "User")
}

// updateRequest declares ID itself: Echo does not bind path params into
// embedded structs.
type updateRequest struct {
	ID    string  `param:"id"   validate:"required,uuid"`
	Email *string `json:"email" validate:"omitempty,email,max=255"`
	Name  *string `json:"name"  validate:"omitempty,min=1,max=100"`
}

// Update handles PATCH /v1/users/:id; omitted fields stay unchanged.
func (h *Handler) Update(c *echo.Context) error {
	req, err := httpx.Bind[updateRequest](c)
	if err != nil {
		return err
	}
	out, err := h.svc.Update(c.Request().Context(), dbtype.MustParse(req.ID), Changes{Name: req.Name, Email: req.Email})
	if err != nil {
		return err
	}
	return httpx.OK(c, out, "User updated")
}

type listRequest struct {
	httpx.PageQuery

	Suspended string `query:"suspended" validate:"omitempty,oneof=true false"`
	Q         string `query:"q"         validate:"max=100"`
	Sort      string `query:"sort"      validate:"omitempty,oneof=name -name email -email createdAt -createdAt"`
}

// List handles GET /v1/users with optional filters, sort and paging:
// ?q=&suspended=true&sort=-createdAt&page=1&pageSize=20.
func (h *Handler) List(c *echo.Context) error {
	req, err := httpx.Bind[listRequest](c)
	if err != nil {
		return err
	}
	req.Normalize()

	f := Filter{Search: req.Q, Sort: req.Sort}
	if req.Suspended != "" {
		suspended := req.Suspended == "true"
		f.Suspended = &suspended
	}
	items, meta, err := h.svc.List(c.Request().Context(), req.PageQuery, f)
	if err != nil {
		return err
	}
	return httpx.OKPage(c, items, meta, "Users")
}
