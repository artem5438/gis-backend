package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"gis-backend/applications"
	"gis-backend/assistant"
	"gis-backend/auth"
	"gis-backend/config"
	"gis-backend/db"
	"gis-backend/parcels"

	_ "gis-backend/docs"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger"
)

// @title           ГИС Норильска
// @version         1
// @description     Запросы сервера. Вход открывает cookie session_id на сутки. Дальнейшие запросы ходят с этой cookie.
// @host            localhost:8080
// @BasePath        /

func main() {
	config.Load()
	db.Connect()
	db.ConnectRedis()
	db.Migrate()
	if err := parcels.RefreshWaterSites(); err != nil {
		log.Printf("water sites refresh: %v", err)
	}
	if err := parcels.RefreshPowerSites(); err != nil {
		log.Printf("power sites refresh: %v", err)
	}

	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Logger)
	router.Use(middleware.Recoverer)
	router.Use(corsMiddleware)

	router.Get("/swagger/*", httpSwagger.Handler(
		httpSwagger.URL("http://localhost:8080/swagger/doc.json"),
	))

	router.Get("/api/health", health)
	router.Post("/api/auth/register", auth.Register)
	router.Post("/api/auth/login", auth.Login)
	router.Post("/api/auth/logout", auth.Logout)
	router.Get("/api/auth/me", auth.Me)
	router.Post("/api/auth/source", auth.SaveSource)
	router.Post("/api/applications", applications.Create)
	router.Get("/api/applications/mine", applications.Mine)
	router.Get("/api/applications", applications.Queue)
	router.Post("/api/applications/{id}/decision", applications.Decide)
	router.Get("/api/parcels", parcels.Layer)
	router.Get("/api/analytics", parcels.Analytics)
	router.Get("/api/analytics/water", parcels.WaterNetworks)
	router.Get("/api/analytics/power", parcels.PowerNetworks)
	router.Post("/api/parcels/at-point", parcels.AtPoint)
	router.Post("/api/parcels/stored", parcels.StoredAtPoint)
	router.Get("/api/parcels/address", parcels.AddressSearch)
	router.Get("/api/parcels/outline", parcels.Outline)
	router.Get("/api/parcels/water", parcels.WaterLayer)
	router.Get("/api/parcels/power", parcels.PowerLayer)
	router.Get("/api/parcels/{id}/quarter", parcels.Quarter)
	router.Get("/api/reports/draft", parcels.ReportDraft)
	router.Post("/api/reports", parcels.ReportSave)
	router.Get("/api/reports", parcels.ReportList)
	router.Get("/api/reports/{id}", parcels.ReportOne)
	router.Get("/api/reports/{id}/file", parcels.ReportFile)
	router.Get("/api/catalog/walk", parcels.WalkStatus)
	router.Post("/api/catalog/walk", parcels.StartWalk)
	router.Post("/api/assistant/documents", assistant.Upload)
	router.Get("/api/assistant/documents", assistant.Documents)
	router.Get("/api/assistant/documents/{id}/file", assistant.File)
	router.Patch("/api/assistant/documents/{id}", assistant.Rename)
	router.Delete("/api/assistant/documents/{id}", assistant.Delete)
	router.Post("/api/assistant/ask", assistant.Ask)

	parcels.StartWalker()

	addr := config.HTTPAddr()
	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, router); err != nil {
		log.Fatal(err)
	}
}

type healthResponse struct {
	Status string `json:"status"`
}

// Health проверяет, что сервер отвечает.
// @Summary      Проверка сервера
// @Tags         сервер
// @Produce      json
// @Success      200  {object}  healthResponse
// @Router       /api/health [get]
func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(healthResponse{Status: "ok"})
}

func corsMiddleware(next http.Handler) http.Handler {
	allowed := config.CORSOrigins()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		chosen := allowed[0]
		for _, item := range allowed {
			if strings.EqualFold(item, origin) {
				chosen = origin
				break
			}
		}
		w.Header().Set("Access-Control-Allow-Origin", chosen)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Expose-Headers", "X-Document-Extension")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
