package httpapi

import (
	"net/http"
	"net/netip"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"

	chimw "github.com/xcxsar/junkbox-backend/internal/adapters/primary/http/middleware"
)

// RouterOptions es lo que el router necesita para montarse.
type RouterOptions struct {
	Auth  *AuthHandler
	Music *MusicHandler
	// Account expone recuperación de contraseña y verificación de correo.
	// Si es nil, esas rutas no se montan.
	Account *AccountHandler
	// Ratings y Reviews exponen calificaciones y reseñas. Si son nil, esas
	// rutas no se montan.
	Ratings *RatingHandler
	Reviews *ReviewHandler
	// Home expone el feed de Inicio (recomendaciones). Si es nil, la ruta
	// no se monta.
	Home *HomeHandler
	// Social expone el feed de reseñas, perfiles, seguidores, Me gusta y
	// comentarios. Si es nil, esas rutas no se montan.
	Social *SocialHandler
	// Profile expone la edición del perfil propio y el cambio de correo
	// (USER-01). Si es nil, esas rutas no se montan.
	Profile *ProfileHandler
	// Preferences expone las preferencias del usuario (PREF-01). Si es nil,
	// esas rutas no se montan.
	Preferences *PreferencesHandler
	// Spotify expone la vinculación de la cuenta de Spotify (SPOT-01). Si
	// es nil, esas rutas no se montan.
	Spotify *SpotifyHandler
	// Avatars sube y sirve las fotos de perfil (USER-06). Si es nil, esas
	// rutas no se montan.
	Avatars *AvatarHandler
	// Previews redirige a la vista previa de 30 s (PLAY-01). Si es nil, la
	// ruta no se monta.
	Previews *PreviewHandler
	// PreviewIPLimit son las peticiones por minuto y por IP que admite la
	// ruta pública de vistas previas; 0 no limita.
	PreviewIPLimit int
	JWT            chimw.JWTValidator
	// Revocation comprueba la denylist y el corte global en cada petición
	// autenticada. Si es nil, se omite la comprobación (tests).
	Revocation chimw.TokenRevocation
	// AllowedOrigins son los orígenes del frontend admitidos por CORS. Si
	// está vacía, se rechaza cualquier origen.
	AllowedOrigins []string
	// TrustedProxies son los proxies de los que se acepta X-Forwarded-For
	// para obtener la IP del cliente (AUTH-07). Vacía = la IP de la conexión.
	TrustedProxies []netip.Prefix
	// TrustedProxyHops es cuántos proxies hay delante cuando sus IP no se
	// conocen (DEPLOY-02, Heroku: 1); excluyente con TrustedProxies.
	TrustedProxyHops int
}

// NewRouter construye el árbol de rutas Chi.
func NewRouter(opts RouterOptions) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.ClientIP(opts.TrustedProxies, opts.TrustedProxyHops))
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(corsHandler(opts.AllowedOrigins))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	r.Route("/api/v1", func(r chi.Router) {
		// Endpoints públicos
		r.Post("/auth/register", opts.Auth.Register)
		r.Post("/auth/login", opts.Auth.Login)
		r.Post("/auth/refresh", opts.Auth.Refresh)
		if opts.Account != nil {
			// Sin Bearer: quien olvidó su contraseña no tiene sesión. reset y
			// verify se autentican con el token de un solo uso del correo.
			r.Post("/auth/password/forgot", opts.Account.ForgotPassword)
			r.Post("/auth/password/reset", opts.Account.ResetPassword)
			r.Post("/auth/email/verify", opts.Account.VerifyEmail)
		}
		if opts.Profile != nil {
			// Sin Bearer: el enlace del correo nuevo puede abrirse en otro
			// dispositivo; se autentica con su token de un solo uso.
			r.Post("/users/me/email/confirm", opts.Profile.ConfirmEmailChange)
		}

		if opts.Spotify != nil {
			// Sin Bearer: Spotify redirige aquí el navegador; el usuario se
			// identifica por el state de un solo uso.
			r.Get("/spotify/callback", opts.Spotify.Callback)
		}
		if opts.Avatars != nil {
			// Sin Bearer: las fotos de perfil se ven en perfiles públicos
			// (<img src>).
			r.Get("/avatars/{file}", opts.Avatars.Serve)
		}
		if opts.Previews != nil {
			// Sin Bearer: <audio src> no envía Authorization. HEAD permite al
			// frontend saber de antemano si hay vista previa (302/404/503).
			// Un solo limitador: GET y HEAD comparten el contador de la IP.
			preview := chimw.IPRateLimit(opts.PreviewIPLimit)(http.HandlerFunc(opts.Previews.Preview))
			r.Method(http.MethodGet, "/music/tracks/{id}/preview", preview)
			r.Method(http.MethodHead, "/music/tracks/{id}/preview", preview)
		}

		// Endpoints protegidos (logout necesita el access token para
		// revocarlo en la denylist).
		r.Group(func(r chi.Router) {
			r.Use(chimw.AuthMiddleware(opts.JWT, opts.Revocation))
			r.Get("/auth/me", opts.Auth.Me)
			r.Post("/auth/logout", opts.Auth.Logout)
			r.Post("/auth/password/change", opts.Auth.ChangePassword)
			// USER-05. Ruta fija: chi la prefiere a /users/{id}.
			r.Delete("/users/me", opts.Auth.DeleteAccount)
			if opts.Account != nil {
				r.Post("/auth/email/verify/resend", opts.Account.ResendVerification)
			}

			if opts.Music != nil {
				r.Get("/music/search", opts.Music.Search)
				r.Get("/music/tracks/{id}", opts.Music.Track)
				r.Get("/music/artists/{id}", opts.Music.Artist)
				r.Get("/music/artists/{id}/tracks", opts.Music.ArtistTracks)
				r.Get("/music/artists/{id}/albums", opts.Music.ArtistAlbums)
				r.Post("/music/artists/{id}/sync", opts.Music.SyncArtist)
				r.Get("/music/albums/{id}", opts.Music.Album)
			}
			if opts.Ratings != nil {
				r.Post("/ratings", opts.Ratings.Rate)
				r.Get("/ratings/my", opts.Ratings.Mine)
				r.Delete("/ratings/{id}", opts.Ratings.Delete)
			}
			if opts.Reviews != nil {
				r.Post("/reviews", opts.Reviews.Create)
				r.Get("/reviews", opts.Reviews.List)
				// Ruta fija: chi la prefiere a /reviews/{id}.
				r.Get("/reviews/my", opts.Reviews.Mine)
				r.Get("/reviews/{id}", opts.Reviews.Get)
				r.Put("/reviews/{id}", opts.Reviews.Update)
				r.Delete("/reviews/{id}", opts.Reviews.Delete)
			}
			if opts.Home != nil {
				r.Get("/home", opts.Home.Home)
			}
			if opts.Profile != nil {
				// /users/me es una ruta fija: chi la prefiere a /users/{id}
				// (un username tiene al menos 3 caracteres, así que "me" no
				// choca con ninguno).
				r.Patch("/users/me", opts.Profile.Update)
				r.Post("/users/me/email", opts.Profile.RequestEmailChange)
			}
			if opts.Avatars != nil {
				r.Post("/users/me/avatar", opts.Avatars.Upload)
			}
			if opts.Preferences != nil {
				r.Get("/users/me/preferences", opts.Preferences.Get)
				r.Patch("/users/me/preferences", opts.Preferences.Update)
			}
			if opts.Spotify != nil {
				r.Get("/spotify/link", opts.Spotify.Link)
				r.Delete("/spotify/link", opts.Spotify.Unlink)
				r.Get("/spotify/token", opts.Spotify.Token)
			}
			if opts.Social != nil {
				r.Get("/feed", opts.Social.Feed)
				// Rutas fijas antes que /users/{id}: chi las prefiere, por eso
				// los usernames "suggestions" y "search" están reservados
				// (reservedUsernames en services).
				r.Get("/users/suggestions", opts.Social.Suggestions)
				r.Get("/users/me/saved-reviews", opts.Social.SavedReviews)
				r.Get("/users/search", opts.Social.SearchUsers)
				r.Get("/users/{id}", opts.Social.Profile)
				r.Post("/users/{id}/follow", opts.Social.Follow)
				r.Delete("/users/{id}/follow", opts.Social.Unfollow)
				r.Get("/users/{id}/followers", opts.Social.Followers)
				r.Get("/users/{id}/following", opts.Social.Following)
				r.Get("/users/{id}/reviews", opts.Social.UserReviews)
				r.Get("/users/{id}/ratings", opts.Social.UserRatings)
				r.Post("/reviews/{id}/like", opts.Social.Like)
				r.Delete("/reviews/{id}/like", opts.Social.Unlike)
				r.Post("/reviews/{id}/save", opts.Social.Save)
				r.Delete("/reviews/{id}/save", opts.Social.Unsave)
				r.Get("/reviews/{id}/comments", opts.Social.ListComments)
				r.Post("/reviews/{id}/comments", opts.Social.CreateComment)
				r.Get("/comments/{id}/replies", opts.Social.ListReplies)
				r.Put("/comments/{id}", opts.Social.UpdateComment)
				r.Delete("/comments/{id}", opts.Social.DeleteComment)
			}
		})
	})

	return r
}

// corsHandler permite llamadas desde el navegador solo a los orígenes dados.
// La auth viaja en Authorization y en el cuerpo JSON (sin cookies), así que
// no se habilitan credenciales.
func corsHandler(origins []string) func(http.Handler) http.Handler {
	opts := cors.Options{
		AllowedOrigins: origins,
		AllowedMethods: []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
		AllowedHeaders: []string{"Authorization", "Content-Type"},
		MaxAge:         300,
	}
	// go-chi/cors interpreta una lista vacía como "todos los orígenes".
	if len(origins) == 0 {
		opts.AllowOriginFunc = func(*http.Request, string) bool { return false }
	}
	return cors.Handler(opts)
}
