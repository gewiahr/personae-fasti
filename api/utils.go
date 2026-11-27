package api

import (
	"encoding/json"
	"io"
	"net/http"

	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/pkg/httputils"
)

func readBody[Body any](w http.ResponseWriter, r *http.Request) (Body, *e.ApiError) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		var zero Body
		var err = e.NewApiError(http.StatusRequestEntityTooLarge, "request body too large")
		return zero, &err
	}
	defer r.Body.Close()

	var body Body
	if len(bodyBytes) > 0 {
		if err := json.Unmarshal(bodyBytes, &body); err != nil {
			var zero Body
			var err = e.NewApiError(http.StatusBadRequest, "invalid JSON")
			return zero, &err
		}
		if gameExt := r.PathValue("gameExt"); gameExt != "" {
			var scope struct {
				GameExt *string `json:"gameExt"`
			}
			if err := json.Unmarshal(bodyBytes, &scope); err != nil || scope.GameExt != nil && *scope.GameExt != gameExt {
				var zero Body
				apiErr := e.NewApiError(http.StatusBadRequest, "gameExt must match the request path")
				return zero, &apiErr
			}
		}
	}
	return body, nil
}

func extractBearer(r *http.Request) string {
	return httputils.AuthorizationToken(r)
}
