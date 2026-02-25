package http

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"todo-service/internal/middleware"
	"todo-service/internal/todo/service"
	"todo-service/internal/todo/store"
)

type Handler struct {
	service *service.Service
}

func NewHandler(service *service.Service) *Handler {
	return &Handler{service: service}
}

type createItemRequest struct {
	Title    string `json:"title"`
	Note     string `json:"note"`
	Priority int    `json:"priority"`
	StartAt  string `json:"startAt"`
	DueAt    string `json:"dueAt"`
}

func (h *Handler) CreateItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "invalid token context")
		return
	}

	var req createItemRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	startAt, err := parseNullableRFC3339(req.StartAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid startAt")
		return
	}
	dueAt, err := parseNullableRFC3339(req.DueAt)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid dueAt")
		return
	}

	item, err := h.service.CreateItem(r.Context(), userID, service.CreateItemInput{
		Title:    req.Title,
		Note:     req.Note,
		Priority: req.Priority,
		StartAt:  startAt,
		DueAt:    dueAt,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, item)
}

func (h *Handler) UpdateItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "invalid token context")
		return
	}
	itemID := strings.TrimSpace(chi.URLParam(r, "itemID"))
	if itemID == "" {
		writeError(w, http.StatusBadRequest, "missing itemID")
		return
	}

	var payload map[string]json.RawMessage
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	var input service.UpdateItemInput
	for key, raw := range payload {
		switch key {
		case "title":
			var text string
			if err := json.Unmarshal(raw, &text); err != nil {
				writeError(w, http.StatusBadRequest, "invalid title")
				return
			}
			input.Title = &text
		case "note":
			var text string
			if err := json.Unmarshal(raw, &text); err != nil {
				writeError(w, http.StatusBadRequest, "invalid note")
				return
			}
			input.Note = &text
		case "priority":
			var value int
			if err := json.Unmarshal(raw, &value); err != nil {
				writeError(w, http.StatusBadRequest, "invalid priority")
				return
			}
			input.Priority = &value
		case "startAt":
			value, err := parseOptionalTimeRaw(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid startAt")
				return
			}
			input.StartAt = value
		case "dueAt":
			value, err := parseOptionalTimeRaw(raw)
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid dueAt")
				return
			}
			input.DueAt = value
		default:
			writeError(w, http.StatusBadRequest, "unknown field: "+key)
			return
		}
	}

	item, err := h.service.UpdateItem(r.Context(), userID, itemID, input)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "item not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) CompleteItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "invalid token context")
		return
	}
	itemID := strings.TrimSpace(chi.URLParam(r, "itemID"))
	if itemID == "" {
		writeError(w, http.StatusBadRequest, "missing itemID")
		return
	}

	item, err := h.service.CompleteItem(r.Context(), userID, itemID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "item not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) ReopenItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "invalid token context")
		return
	}
	itemID := strings.TrimSpace(chi.URLParam(r, "itemID"))
	if itemID == "" {
		writeError(w, http.StatusBadRequest, "missing itemID")
		return
	}

	item, err := h.service.ReopenItem(r.Context(), userID, itemID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "item not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) DeleteItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "invalid token context")
		return
	}
	itemID := strings.TrimSpace(chi.URLParam(r, "itemID"))
	if itemID == "" {
		writeError(w, http.StatusBadRequest, "missing itemID")
		return
	}

	if err := h.service.DeleteItem(r.Context(), userID, itemID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "item not found")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ListItems(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "invalid token context")
		return
	}

	days := queryInt(r, "days", 7)
	limit := queryInt(r, "limit", 100)
	offset := queryInt(r, "offset", 0)

	items, err := h.service.ListItems(r.Context(), userID, service.ListItemsInput{
		Status: r.URL.Query().Get("status"),
		Days:   days,
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"count": len(items),
	})
}

func (h *Handler) Heatmap(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "invalid token context")
		return
	}

	heatmap, err := h.service.Heatmap(r.Context(), userID, r.URL.Query().Get("month"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, heatmap)
}

func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "invalid token context")
		return
	}

	summary, err := h.service.Summary(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func queryInt(r *http.Request, key string, fallback int) int {
	value := strings.TrimSpace(r.URL.Query().Get(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func parseNullableRFC3339(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return nil, err
	}
	parsed = parsed.UTC()
	return &parsed, nil
}

func parseOptionalTimeRaw(raw json.RawMessage) (**time.Time, error) {
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		var empty *time.Time
		return &empty, nil
	}

	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return nil, err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		var empty *time.Time
		return &empty, nil
	}

	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return nil, err
	}
	parsed = parsed.UTC()
	value := &parsed
	return &value, nil
}

func decodeJSON(r *http.Request, payload any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(payload)
}
