package http

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"

	"todo-service/internal/auth"
	appMiddleware "todo-service/internal/middleware"
	"todo-service/internal/todo/service"
)

func NewRouter(service *service.Service, tokens *auth.TokenManager, logger zerolog.Logger) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.Recoverer)
	r.Use(appMiddleware.CORSFromEnv())
	r.Use(appMiddleware.RequestContext)
	r.Use(appMiddleware.RequestLogger(logger))

	handler := NewHandler(service)

	type endpoint struct {
		Method string `json:"method"`
		Path   string `json:"path"`
		Auth   string `json:"auth,omitempty"`
		Scope  string `json:"scope,omitempty"`
	}

	endpoints := []endpoint{
		{Method: "GET", Path: "/healthz"},
		{Method: "POST", Path: "/v1/todos/items", Auth: "bearer", Scope: "todo:item:create"},
		{Method: "GET", Path: "/v1/todos/items", Auth: "bearer", Scope: "todo:item:read"},
		{Method: "PATCH", Path: "/v1/todos/items/{itemID}", Auth: "bearer", Scope: "todo:item:update"},
		{Method: "POST", Path: "/v1/todos/items/{itemID}/complete", Auth: "bearer", Scope: "todo:item:update"},
		{Method: "POST", Path: "/v1/todos/items/{itemID}/reopen", Auth: "bearer", Scope: "todo:item:update"},
		{Method: "DELETE", Path: "/v1/todos/items/{itemID}", Auth: "bearer", Scope: "todo:item:delete"},
		{Method: "GET", Path: "/v1/todos/heatmap", Auth: "bearer", Scope: "todo:heatmap:read"},
		{Method: "GET", Path: "/v1/todos/summary", Auth: "bearer", Scope: "todo:item:read"},
	}

	writeIndex := func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"service":   "todo-service",
			"version":   "v1",
			"endpoints": endpoints,
		})
	}

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		writeIndex(w)
	})
	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	r.Route("/v1", func(v1 chi.Router) {
		v1.Get("/", func(w http.ResponseWriter, r *http.Request) {
			writeIndex(w)
		})

		v1.Group(func(protected chi.Router) {
			protected.Use(appMiddleware.RequireAuth(tokens, logger))

			protected.With(appMiddleware.RequireScope("todo:item:create")).Post("/todos/items", handler.CreateItem)
			protected.With(appMiddleware.RequireScope("todo:item:read")).Get("/todos/items", handler.ListItems)
			protected.With(appMiddleware.RequireScope("todo:item:update")).Patch("/todos/items/{itemID}", handler.UpdateItem)
			protected.With(appMiddleware.RequireScope("todo:item:update")).Post("/todos/items/{itemID}/complete", handler.CompleteItem)
			protected.With(appMiddleware.RequireScope("todo:item:update")).Post("/todos/items/{itemID}/reopen", handler.ReopenItem)
			protected.With(appMiddleware.RequireScope("todo:item:delete")).Delete("/todos/items/{itemID}", handler.DeleteItem)
			protected.With(appMiddleware.RequireScope("todo:heatmap:read")).Get("/todos/heatmap", handler.Heatmap)
			protected.With(appMiddleware.RequireScope("todo:item:read")).Get("/todos/summary", handler.Summary)
		})
	})

	return r
}
