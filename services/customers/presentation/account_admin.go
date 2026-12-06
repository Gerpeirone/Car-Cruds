package presentation

import (
	"github.com/Gerpeirone/Car-Cruds/internal/platform"
	"github.com/Gerpeirone/Car-Cruds/services/customers/business"
	"net/http"
	"strconv"
	"strings"
)

type AccountAdminHandler struct{ Service business.AccountAdmin }

func (h *AccountAdminHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !platform.RequireRole(w, r, "admin") {
		return
	}
	switch {
	case r.Method == "GET" && r.URL.Path == "/v1/admin/accounts":
		r.Pattern = "GET /v1/admin/accounts"
		page := 1
		if raw := r.URL.Query().Get("page"); raw != "" {
			var err error
			page, err = strconv.Atoi(raw)
			if err != nil {
				page = 0
			}
		}
		items, err := h.Service.List(r.Context(), page)
		if err != nil {
			respondError(w, err)
			return
		}
		platform.WriteJSON(w, 200, map[string]any{"items": items, "page": page, "pageSize": 50})
	case r.Method == "PUT" && strings.HasPrefix(r.URL.Path, "/v1/admin/accounts/"):
		r.Pattern = "PUT /v1/admin/accounts/{id}"
		var input struct {
			Role     string `json:"role"`
			Expected string `json:"expectedRole"`
		}
		if err := platform.Decode(w, r, &input); err != nil {
			platform.Error(w, 400, "INVALID_INPUT", "Datos inválidos.")
			return
		}
		a, err := h.Service.ChangeRole(r.Context(), strings.TrimPrefix(r.URL.Path, "/v1/admin/accounts/"), input.Expected, input.Role)
		if err != nil {
			respondError(w, err)
			return
		}
		platform.WriteJSON(w, 200, a)
	default:
		platform.Error(w, 404, "NOT_FOUND", "Ruta inexistente.")
	}
}
