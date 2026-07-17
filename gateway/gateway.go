package gateway

import (
	"net/http"
	"strings"
	"sync"
)

type Route struct {
	Path          string `json:"path"`
	Method        string `json:"method"`
	RequireHeader string `json:"require_header"`
	BackendURL    string `json:"backend_url"`
}

type Router struct {
	mu sync.RWMutex
	routes []Route
}

func (r *Router) RouteRequest(req *http.Request) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, route := range r.routes {
		if !strings.HasPrefix(req.URL.Path, route.Path) {
			continue
		}
		if route.Method != "" && req.Method != route.Method {
			continue
		}
		if route.RequireHeader != "" && req.Header.Get(route.RequireHeader) == "" {
			continue
		}
		return route.BackendURL, true
	}
	return "", false
}

func (r* Router) AddRoute(route Route) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.routes = append(r.routes, route)
}

func (r *Router) UpdateRoutes(newRoutes []Route) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.routes = newRoutes
}

