package httpx

// Pagination defaults. The page bound on PageQuery keeps OFFSET far below
// anything the database would reject, so an absurd page is a 400, not a 500.
const (
	defaultPage     = 1
	defaultPageSize = 20
)

// PageQuery is the ?page=&pageSize= input of list endpoints. Embed it in a
// request struct and call Normalize after Bind.
type PageQuery struct {
	Page     int `query:"page"     validate:"omitempty,min=1,max=1000000"`
	PageSize int `query:"pageSize" validate:"omitempty,oneof=20 50 100"`
}

// Normalize fills defaults for omitted values.
func (q *PageQuery) Normalize() {
	if q.Page == 0 {
		q.Page = defaultPage
	}
	if q.PageSize == 0 {
		q.PageSize = defaultPageSize
	}
}

// Offset is the SQL OFFSET for this page.
func (q *PageQuery) Offset() int { return (q.Page - 1) * q.PageSize }

// PageMeta is the envelope meta of a paginated list.
type PageMeta struct {
	Page       int   `json:"page"`
	PageSize   int   `json:"pageSize"`
	Total      int64 `json:"total"`
	TotalPages int64 `json:"totalPages"`
}

// NewPageMeta computes meta; TotalPages is 0 for an empty list.
func NewPageMeta(q PageQuery, total int64) PageMeta {
	size := int64(q.PageSize)
	pages := int64(0)
	if size > 0 {
		pages = (total + size - 1) / size
	}
	return PageMeta{Page: q.Page, PageSize: q.PageSize, Total: total, TotalPages: pages}
}
