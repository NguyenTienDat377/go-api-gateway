package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"

	"github.com/NguyenTienDat377/go-api-gateway.git/gateway"
	"github.com/NguyenTienDat377/go-api-gateway.git/limiter"
	"github.com/joho/godotenv"
	_ "modernc.org/sqlite"
)

type Config struct {
	DBPath      string
	Port        string
	LimiterType string
}

func LoadConfig() *Config {
	_ = godotenv.Load()

	return &Config{
		Port:        getEnv("PORT", "8000"),
		DBPath:      getEnv("DB_PATH", "./gateway.db"),
		LimiterType: getEnv("LIMITER_TYPE", "token_bucket"),
	}
}

func NewRateLimiter(limiterType string) limiter.Limiter {
	switch limiterType {
	case "fixed_window":
		// 100 requests per minute, per client
		return limiter.NewFixedWindowLimiterAPI(100)
	default:
		// Burst of 3 tokens, refilling at 0.5 tokens/sec (~30 req/min sustained)
		return limiter.NewTokenBucketLimiter(3.0, 0.5)
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func LoadRouteFromDB(db *sql.DB, router *gateway.Router) {
	rows, err := db.Query("SELECT path, method, require_header, backend_url FROM routes")
	if err != nil {
		log.Fatalf("Failed to query DB: %v", err)
	}

	defer rows.Close()

	for rows.Next() {
		var rt gateway.Route
		err := rows.Scan(&rt.Path, &rt.Method, &rt.RequireHeader, &rt.BackendURL)
		if err != nil {
			log.Fatalf("Error scanning row: %v", err)
			continue
		}

		router.AddRoute(rt)
	}
}

/*
func LoadRoutesFromDB(db *sql.DB, router *gateway.Router) {
    rows, err := db.Query("SELECT path, method, require_header, backend_url FROM routes")
    if err != nil {
        log.Fatalf("Failed to query DB: %v", err)
    }
    defer rows.Close()

    for rows.Next() {
        var rt gateway.Route
        // Scan row data directly into the struct fields
        err := rows.Scan(&rt.Path, &rt.Method, &rt.RequireHeader, &rt.BackendURL)
        if err != nil {
            log.Printf("Error scanning row: %v", err)
            continue
        }
        
        // Safely push it into your thread-safe router engine!
        router.AddRoute(rt)
    }
}
*/

func main() {
	fmt.Println("Initializing Go API Gateway...")

	// 1. Load Configurations
	config := LoadConfig()

	// 2. Initialize the Rate Limiter (token_bucket by default, fixed_window via LIMITER_TYPE env var)
	rateLimiter := NewRateLimiter(config.LimiterType)

	// 3. Open the DB and load routes from it
	db, err := sql.Open("sqlite", config.DBPath)
	if err != nil {
		log.Fatalf("Failed to open DB: %v", err)
	}
	defer db.Close()

	router := &gateway.Router{}
	LoadRouteFromDB(db, router)

	// 4. Admin Endpoint: add a new route via POST instead of touching sqlite3 by hand
	addRouteHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}

		var rt gateway.Route
		if err := json.NewDecoder(r.Body).Decode(&rt); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte("Invalid JSON body.\n"))
			return
		}

		if rt.Path == "" || rt.BackendURL == "" {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte("\"path\" and \"backend_url\" are required.\n"))
			return
		}

		_, err := db.Exec(
			"INSERT INTO routes (path, method, require_header, backend_url) VALUES (?, ?, ?, ?)",
			rt.Path, rt.Method, rt.RequireHeader, rt.BackendURL,
		)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte("Failed to save route.\n"))
			return
		}

		router.AddRoute(rt)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(rt)
	})

	// 5. Create the Core Entry Handler Function
	gatewayHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Rate Limit Check
		apiKey := r.Header.Get("X-API-Key")
		if apiKey == "" {
			if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
				apiKey = host
			} else {
				apiKey = r.RemoteAddr
			}
		}

		if !rateLimiter.Allow(apiKey) {
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte("Rate limit exceeded. Try again in a moment.\n"))
			return
		}

		// Routing Lookup Check
		backendURL, found := router.RouteRequest(r)
		if !found {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte("Route not found in gateway registry.\n"))
			return
		}

		// Success match! (For now, we print where we would proxy the request)
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "Proxy Success! Forwarding request to target backend: %s\n", backendURL)
	})

	// 6. Wire up the routes and start the Engine!
	mux := http.NewServeMux()
	mux.Handle("/admin/routes", addRouteHandler)
	mux.Handle("/", gatewayHandler)

	fmt.Printf("🚀 Gateway is online and listening on port %s!\n", config.Port)
	log.Fatal(http.ListenAndServe(":"+config.Port, mux))
}