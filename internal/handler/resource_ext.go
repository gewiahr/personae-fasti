package handler

import e "personae-fasti/internal/pkg/errorutils"

func resourceExt(pathExt, bodyExt string) (string, error) {
	if pathExt == "" && bodyExt == "" {
		return "", e.NewValidationError("Укажите идентификатор объекта")
	}
	if pathExt == "" {
		return bodyExt, nil
	}
	if bodyExt != "" && bodyExt != pathExt {
		return "", e.NewValidationError("Идентификатор объекта в теле запроса не совпадает с адресом")
	}
	return pathExt, nil
}
