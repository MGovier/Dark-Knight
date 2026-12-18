package main

import (
	"darkknight/internal/agent"
	"darkknight/internal/api"
	"darkknight/internal/geo"
	"darkknight/internal/hub"
	"darkknight/internal/ws"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

// minOriginSecretLen rules out secrets short enough to guess
// (`openssl rand -hex 32` gives 64 characters).
const minOriginSecretLen = 32

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	// AI knights are played by Claude when a key is set, otherwise by the
	// rule-based brain.
	var brain agent.Brain
	aiLimit := envInt("AI_DAILY_LIMIT", 5000)
	if key := os.Getenv("ANTHROPIC_API_KEY"); key != "" {
		model := os.Getenv("AI_MODEL")
		if model == "" {
			model = agent.DefaultModel
		}
		effort := os.Getenv("AI_EFFORT")
		if effort == "" {
			effort = "low"
		}
		brain = agent.NewClaude(key, model, effort, aiLimit)
		log.Printf("AI knights use %s (effort %s); call limit %d per 24h (0 = unlimited)", model, effort, aiLimit)
	} else {
		log.Printf("No ANTHROPIC_API_KEY set — AI knights use the rule-based brain")
	}

	// Cloudflare proxy ranges: requests from these may set CF-Connecting-IP.
	ipResolver := &api.IPResolver{}
	if files := os.Getenv("CLOUDFLARE_IP_FILES"); files != "" {
		cf, err := geo.LoadFiles(strings.Split(files, ",")...)
		if err != nil {
			log.Fatalf("loading CLOUDFLARE_IP_FILES: %v", err)
		}
		ipResolver.Cloudflare = cf
		log.Printf("Trusting CF-Connecting-IP from %d Cloudflare ranges", cf.Len())
	}

	var allowedCountries []string
	if v := os.Getenv("ALLOWED_COUNTRIES"); v != "" {
		for _, c := range strings.Split(v, ",") {
			if c = strings.TrimSpace(c); c != "" {
				allowedCountries = append(allowedCountries, strings.ToUpper(c))
			}
		}
		if ipResolver.Cloudflare == nil {
			log.Fatal("ALLOWED_COUNTRIES needs CLOUDFLARE_IP_FILES to be set, as countries come from Cloudflare")
		}
		log.Printf("Game creation restricted to countries %v (from CF-IPCountry)", allowedCountries)
	}

	perIP := envInt("DAILY_GAME_LIMIT", 5)
	global := envInt("GLOBAL_DAILY_GAME_LIMIT", 0)
	gameLimit := api.NewRateLimiter(perIP, global, 24*time.Hour)
	log.Printf("Game creation limit: %d per IP per 24h, %d global (0 = unlimited)", perIP, global)

	h := hub.New()
	registry := ws.NewClientRegistry()
	// Extra WebSocket origins, for a frontend served from another origin.
	// Same-host origins are always allowed.
	var wsOrigins []string
	if v := os.Getenv("WS_ALLOWED_ORIGINS"); v != "" {
		for _, o := range strings.Split(v, ",") {
			if o = strings.TrimSpace(o); o != "" {
				wsOrigins = append(wsOrigins, o)
			}
		}
		log.Printf("Allowing WebSocket connections from extra origins %v", wsOrigins)
	}
	wsHandler := ws.NewHandler(h, registry, wsOrigins)
	handlers := &api.Handlers{Hub: h, Registry: registry, AI: brain, IP: ipResolver, AllowedCountries: allowedCountries, GameLimit: gameLimit}
	router := api.NewRouter(h, registry, wsHandler, handlers)

	// Only accept requests proxied by our Cloudflare zone, which adds this
	// secret header with a Transform Rule. Unset = direct requests allowed.
	if secret := os.Getenv("CLOUDFLARE_ORIGIN_SECRET"); secret != "" {
		if ipResolver.Cloudflare == nil {
			log.Fatal("CLOUDFLARE_ORIGIN_SECRET needs CLOUDFLARE_IP_FILES to be set")
		}
		if len(secret) < minOriginSecretLen {
			log.Fatalf("CLOUDFLARE_ORIGIN_SECRET must be at least %d characters", minOriginSecretLen)
		}
		router = api.RequireCloudflareMiddleware(ipResolver, secret, router)
		log.Printf("Only accepting requests from Cloudflare with the %s header", api.OriginAuthHeader)
	} else if envBool("REQUIRE_CLOUDFLARE") {
		// Set in fly.toml, so production never runs open by mistake.
		log.Fatal("REQUIRE_CLOUDFLARE is set but CLOUDFLARE_ORIGIN_SECRET isn't: set it with `fly secrets set CLOUDFLARE_ORIGIN_SECRET=...`")
	} else {
		log.Printf("No CLOUDFLARE_ORIGIN_SECRET set — requests that bypass Cloudflare are allowed")
	}

	log.Printf("Starting server on :%s", port)
	// No server-wide ReadTimeout/WriteTimeout: they would cut off long-lived
	// WebSockets. API routes set their own deadlines instead.
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

// envBool reads a true/false environment variable; unset is false.
func envBool(name string) bool {
	v := os.Getenv(name)
	if v == "" {
		return false
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		log.Fatalf("%s must be true or false, not %q", name, v)
	}
	return b
}

func envInt(name string, def int) int {
	v := os.Getenv(name)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		log.Fatalf("%s must be a non-negative integer, got %q", name, v)
	}
	return n
}
