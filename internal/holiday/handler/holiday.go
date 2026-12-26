package handler

import (
	"net/http"

	"github.com/kzw200015/gokit/httpx/request"
	"github.com/kzw200015/gokit/httpx/response"
)

// IsHoliday GET /api/holiday/is-holiday
func (h *Handler) IsHoliday(w http.ResponseWriter, r *http.Request) error {
	detail, err := h.svc.Query(r.Context(), request.QueryString(r, "date"))
	if err != nil {
		return err
	}
	return response.OK(w, detail.IsOffDay)
}

// Detail GET /api/holiday/detail
func (h *Handler) Detail(w http.ResponseWriter, r *http.Request) error {
	detail, err := h.svc.Query(r.Context(), request.QueryString(r, "date"))
	if err != nil {
		return err
	}
	return response.OK(w, detail)
}
