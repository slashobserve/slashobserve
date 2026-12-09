package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

const (
	MaxPageLimit  = 250
	MaxPageOffset = 100_000
)

type PageRequest struct {
	Limit  int
	Offset int
	Cursor string
}

func PageParams(c *gin.Context, fallback int) (PageRequest, bool) {
	return PageParamsUpTo(c, fallback, MaxPageLimit)
}

func PageParamsUpTo(c *gin.Context, fallback, ceiling int) (PageRequest, bool) {
	limit, ok := LimitParam(c, fallback, ceiling)
	if !ok {
		return PageRequest{}, false
	}
	offset, ok := OffsetParam(c, MaxPageOffset)
	if !ok {
		return PageRequest{}, false
	}
	_, hasCursor := c.GetQuery("cursor")
	_, hasOffset := c.GetQuery("offset")
	if hasCursor && hasOffset {
		AbortError(c, http.StatusBadRequest, "invalid_request", "use cursor or offset, not both")
		return PageRequest{}, false
	}
	return PageRequest{Limit: limit, Offset: offset, Cursor: c.Query("cursor")}, true
}

type Page struct {
	NextCursor *string `json:"next_cursor"`
	TotalCount int     `json:"total_count"`
}

func NewPage(nextCursor string, totalCount int) Page {
	return Page{NextCursor: OptionalString(nextCursor), TotalCount: totalCount}
}
