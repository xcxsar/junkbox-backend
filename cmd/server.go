package cmd

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/xcxsar/junkbox-backend/config"
	httpapi "github.com/xcxsar/junkbox-backend/internal/adapters/primary/http"
	chimw "github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/middleware"
	"github.com/xcxsar/junkbox-backend/internal/adapters/secondary/deezer"
	"github.com/xcxsar/junkbox-backend/internal/adapters/secondary/freqblog"
	"github.com/xcxsar/junkbox-backend/internal/adapters/secondary/logmailer"
	"github.com/xcxsar/junkbox-backend/internal/adapters/secondary/postgres"
	"github.com/xcxsar/junkbox-backend/internal/adapters/secondary/security"
	"github.com/xcxsar/junkbox-backend/internal/adapters/secondary/smtp"
	"github.com/xcxsar/junkbox-backend/internal/adapters/secondary/spotify"
	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/core/services"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

var serverCmd = &cobra.Command{
	Use:   "server",
	Short: "Inicia la API REST",
	Run: func(cmd *cobra.Command, args []string) {
		runServer(cmd)
	},
}

func init() {
	serverCmd.Flags().String("addr", "", "dirección de escucha HTTP (default: HTTP_ADDR, :$PORT o :8080)")
	rootCmd.AddCommand(serverCmd)
}

func runServer(cmd *cobra.Command) {
	// 1. Configuración (validación dura de JWT_SECRET en config.Load).
	cfg, err := config.Load(configFile)
	if err != nil {
		fatalf("config: %v", err)
	}
	if addr, _ := cmd.Flags().GetString("addr"); addr != "" {
		cfg.HTTPAddr, cfg.HTTPAddrSource = addr, "--addr"
	}

	// 2. Pool de conexiones y queries SQLC.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := postgres.Open(ctx, cfg.DatabaseURL, postgres.Options{
		MaxOpenConns:    10,
		MaxIdleConns:    5,
		ConnMaxLifetime: time.Hour,
	})
	if err != nil {
		fatalf("db: %v", err)
	}
	defer db.Close()
	queries := sqlc.New(db)

	// 3. Adaptadores de seguridad y caso de uso de auth.
	jwtManager := security.NewJWTManager(cfg.JWTSecret, cfg.AccessTTL)
	hasher := security.NewHasher(security.DefaultBcryptCost)
	revocationChecker := chimw.NewRevocationChecker(queries)
	authSvc := services.NewAuthService(queries, postgres.NewRegistrationTx(db), queries, queries, hasher, jwtManager, cfg.RefreshTTL, cfg.TermsVersion)

	// 3b. Correos de cuenta (recuperación de contraseña y verificación): se
	// encolan en email_outbox y un worker los envía con reintentos.
	mailer, err := newMailer(cfg)
	if err != nil {
		fatalf("correo: %v", err)
	}
	accountSvc := services.NewAccountEmailService(queries, queries, postgres.NewAccountTx(db), hasher, services.AccountEmailConfig{
		FrontendURL: cfg.FrontendURL,
		ResetTTL:    cfg.PasswordResetTTL,
		VerifyTTL:   cfg.EmailVerificationTTL,
	})
	authSvc.SetVerificationSender(accountSvc)
	accountTx := postgres.NewAccountTx(db)
	authSvc.SetPasswordChange(accountTx, queries)
	authSvc.SetAccountDeletion(accountTx)
	authSvc.SetLoginAttempts(queries)
	outboxWorker := services.NewEmailOutboxWorker(postgres.NewOutboxStore(db), mailer, services.EmailOutboxWorkerConfig{})
	outboxDone := make(chan struct{})
	go func() {
		defer close(outboxDone)
		outboxWorker.Run(ctx)
	}()

	// 4. Catálogo musical: Spotify como respaldo de la búsqueda (y para
	// completar imágenes) y worker de embeddings con FreqBlog. Ambos son
	// opcionales.
	var queue ports.EmbeddingQueue
	workerDone := make(chan struct{})
	if cfg.FreqBlogAPIKey != "" {
		worker := services.NewAudioFeaturesWorker(freqblog.New(freqblog.Config{APIKey: cfg.FreqBlogAPIKey}), queries, services.AudioFeaturesWorkerConfig{})
		queue = worker
		go func() {
			defer close(workerDone)
			worker.Run(ctx)
		}()
	} else {
		close(workerDone)
		log.Println("aviso: sin FREQBLOG_API_KEY; las canciones importadas quedarán sin embedding")
	}

	importer := postgres.NewCatalogImporter(db)
	var provider ports.MusicProvider
	enrich := services.SearchEnrichment{Budget: cfg.SearchEnrichBudget}
	enrichDone := make(chan struct{})
	syncDone := make(chan struct{})
	var artistResolver *services.ArtistResolver
	var syncWorker *services.DiscographySyncWorker
	if cfg.SpotifyEnabled() {
		spotifyClient := spotify.New(spotify.Config{ClientID: cfg.SpotifyClientID, ClientSecret: cfg.SpotifyClientSecret})
		artistResolver = services.NewArtistResolver(spotifyClient, queries, importer)

		// CAT-01: la sincronización completa de discografías usa un cliente
		// propio (la misma app) que espacia sus llamadas 500 ms, para dejar
		// cuota a la búsqueda. Sus canciones entran con el embedding diferido.
		pacedClient := spotify.New(spotify.Config{ClientID: cfg.SpotifyClientID, ClientSecret: cfg.SpotifyClientSecret, MinInterval: 500 * time.Millisecond})
		syncWorker = services.NewDiscographySyncWorker(queries, queries, importer, pacedClient,
			services.NewCatalogEnricher(pacedClient, queries, importer, nil),
			services.NewArtistResolver(pacedClient, queries, importer),
			services.DiscographySyncWorkerConfig{})
		go func() {
			defer close(syncDone)
			syncWorker.Run(ctx)
		}()

		provider = spotifyClient
		enrich.Enricher = services.NewCatalogEnricher(spotifyClient, queries, importer, queue)
		enrichWorker := services.NewCatalogEnrichmentWorker(enrich.Enricher, services.CatalogEnrichmentWorkerConfig{})
		enrich.Fallback = enrichWorker
		go func() {
			defer close(enrichDone)
			enrichWorker.Run(ctx)
		}()
	} else {
		close(enrichDone)
		close(syncDone)
		log.Println("aviso: sin SPOTIFY_CLIENT_ID/SPOTIFY_CLIENT_SECRET; la búsqueda será solo local")
	}
	musicSvc := services.NewMusicService(queries, importer, provider, queue, cfg.SearchFallbackThreshold, enrich)
	if syncWorker != nil {
		musicSvc.SetCatalogSync(artistResolver, queries)
	}
	profileSvc := services.NewProfileService(queries, cfg.UsernameChangeCooldown)

	// 4b. Vinculación de la cuenta de Spotify del usuario (SPOT-01). El
	// perfil muestra la cuenta vinculada aunque la vinculación esté
	// desactivada; sin configurar, las rutas /spotify/* responden 503.
	authSvc.SetSpotifyLinks(queries)
	profileSvc.SetSpotifyLinks(queries)
	avatarSvc := services.NewAvatarService(postgres.NewAvatarTx(db), queries, cfg.PublicBaseURL, queries)
	if cfg.PublicBaseURL == "" {
		log.Printf("avatar: PUBLIC_BASE_URL vacía; POST /users/me/avatar responderá 503")
	}
	spotifyLinkSvc, err := newSpotifyLinkService(cfg, queries, postgres.NewSpotifyLinkTx(db))
	if err != nil {
		fatalf("spotify: %v", err)
	}
	// 4c. Vista previa de 30 s desde Deezer (PLAY-01). preview_url es el
	// enlace estable del backend, que necesita PUBLIC_BASE_URL.
	var previewHandler *httpapi.PreviewHandler
	var previewLinks services.PreviewLinks
	if cfg.DeezerEnabled {
		previewHandler = httpapi.NewPreviewHandler(services.NewPreviewService(queries, deezer.New(deezer.Config{BaseURL: cfg.DeezerAPIURL})))
		previewLinks = services.NewPreviewLinks(cfg.PublicBaseURL)
		if cfg.PublicBaseURL == "" {
			log.Printf("vista previa: PUBLIC_BASE_URL vacía; preview_url saldrá null")
		}
	} else {
		log.Printf("vista previa: DEEZER_ENABLED=false; preview_url saldrá null")
	}
	musicSvc.SetPreviewLinks(previewLinks)

	ratingSvc := services.NewRatingService(queries, musicSvc)
	reviewSvc := services.NewReviewService(queries, musicSvc, musicSvc)
	recommendationSvc := services.NewRecommendationService(postgres.NewRecommendationStore(db), enrich, cfg.FeedDefaultTimezone)
	recommendationSvc.SetPreviewLinks(previewLinks)
	feedSvc := services.NewFeedService(queries, musicSvc, cfg.FeedDefaultTimezone)
	socialSvc := services.NewSocialService(queries)
	commentSvc := services.NewCommentService(queries, postgres.NewCommentRemover(db))
	suggestionSvc := services.NewSuggestionService(queries, postgres.NewSuggestionRefresher(db), cfg.FeedDefaultTimezone)
	suggestionsDone := make(chan struct{})
	go func() {
		defer close(suggestionsDone)
		services.NewSuggestionWorker(suggestionSvc, cfg.SuggestionsRefreshInterval).Run(ctx)
	}()

	// 5. Purga periódica de la denylist, los tokens de correo y el outbox.
	go purgeRevokedTokens(ctx, queries)

	// 6. Router y servidor HTTP con shutdown elegante.
	handler := httpapi.NewRouter(httpapi.RouterOptions{
		Auth:             httpapi.NewAuthHandler(authSvc, jwtManager),
		Music:            httpapi.NewMusicHandler(musicSvc),
		Account:          httpapi.NewAccountHandler(accountSvc),
		Ratings:          httpapi.NewRatingHandler(ratingSvc),
		Reviews:          httpapi.NewReviewHandler(reviewSvc),
		Home:             httpapi.NewHomeHandler(recommendationSvc),
		Social:           httpapi.NewSocialHandler(feedSvc, socialSvc, commentSvc, suggestionSvc),
		Profile:          httpapi.NewProfileHandler(profileSvc, accountSvc),
		Avatars:          httpapi.NewAvatarHandler(avatarSvc),
		Previews:         previewHandler,
		PreviewIPLimit:   cfg.PreviewIPLimit,
		Preferences:      httpapi.NewPreferencesHandler(services.NewPreferencesService(queries)),
		Spotify:          httpapi.NewSpotifyHandler(spotifyLinkSvc, cfg.FrontendURL),
		JWT:              jwtManager,
		Revocation:       revocationChecker,
		AllowedOrigins:   cfg.CORSAllowedOrigins,
		TrustedProxies:   cfg.TrustedProxies,
		TrustedProxyHops: cfg.TrustedProxyHops,
	})
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	// El puerto se abre antes del log (DEPLOY-01): así el log solo dice que
	// escucha cuando es cierto, y un puerto ocupado o inválido falla aquí.
	ln, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		fatalf("http: escuchar en %s (%s): %v", cfg.HTTPAddr, cfg.HTTPAddrSource, err)
	}
	log.Printf("servidor HTTP escuchando en %s (%s)", cfg.HTTPAddr, cfg.HTTPAddrSource)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fatalf("http: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("señal recibida, cerrando servidor…")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		fatalf("shutdown: %v", err)
	}
	// Los workers terminan de guardar su último lote antes de cerrar el pool.
	<-workerDone
	<-enrichDone
	<-syncDone
	<-outboxDone
	<-suggestionsDone
	log.Println("servidor detenido")
}

// purgeRevokedTokens borra periódicamente los access tokens revocados que
// ya expiraron (no aportan nada una vez pasado su exp), los tokens de correo
// vencidos, los correos ya resueltos del outbox, los intentos fallidos de
// contraseña de más de una hora y los de inicio de sesión de más de 15
// minutos. Se detiene con ctx.
func purgeRevokedTokens(ctx context.Context, q *sqlc.Queries) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			purge(ctx, "tokens revocados", q.PurgeExpiredRevokedTokens)
			purge(ctx, "tokens de correo expirados", q.PurgeExpiredEmailTokens)
			purge(ctx, "outbox de correo", q.PurgeOldOutbox)
			purge(ctx, "intentos de contraseña", q.PurgeOldPasswordAttempts)
			purge(ctx, "intentos de inicio de sesión", q.PurgeOldLoginAttempts)
			purge(ctx, "states de Spotify vencidos", q.PurgeExpiredSpotifyOAuthStates)
			purge(ctx, "historial de sincronizaciones de discografía", q.PurgeOldCatalogSyncJobs)
		}
	}
}

func purge(ctx context.Context, what string, fn func(context.Context) (int64, error)) {
	n, err := fn(ctx)
	if err != nil {
		log.Printf("purga de %s: %v", what, err)
		return
	}
	if n > 0 {
		log.Printf("purga de %s: %d filas eliminadas", what, n)
	}
}

// newSpotifyLinkService construye la vinculación de Spotify (SPOT-01), o
// devuelve nil si no está configurada.
func newSpotifyLinkService(cfg *config.Config, queries *sqlc.Queries, tx *postgres.SpotifyLinkTx) (*services.SpotifyLinkService, error) {
	if !cfg.SpotifyLinkEnabled() {
		log.Println("aviso: sin SPOTIFY_LINK_*; la vinculación de cuentas de Spotify responderá 503")
		return nil, nil
	}
	keys := make([]security.CipherKey, len(cfg.SpotifyTokenKeys))
	for i, k := range cfg.SpotifyTokenKeys {
		keys[i] = security.CipherKey{ID: k.ID, Key: k.Key}
	}
	cipher, err := security.NewTokenCipher(keys)
	if err != nil {
		return nil, err
	}
	oauth := spotify.NewUserAuth(spotify.UserAuthConfig{
		ClientID:     cfg.SpotifyLinkClientID,
		ClientSecret: cfg.SpotifyLinkClientSecret,
		RedirectURI:  cfg.SpotifyLinkRedirectURI,
	})
	return services.NewSpotifyLinkService(queries, tx, oauth, cipher), nil
}

// newMailer construye el driver de correo elegido en MAIL_DRIVER.
func newMailer(cfg *config.Config) (ports.Mailer, error) {
	if cfg.MailDriver != config.MailDriverSMTP {
		log.Println("aviso: MAIL_DRIVER=log; los correos se escriben en la consola y no se envían")
		return logmailer.Mailer{}, nil
	}
	return smtp.New(smtp.Config{
		Host:     cfg.SMTPHost,
		Port:     cfg.SMTPPort,
		Username: cfg.SMTPUsername,
		Password: cfg.SMTPPassword,
		From:     cfg.MailFrom,
		TLS:      cfg.SMTPTLS,
	})
}
