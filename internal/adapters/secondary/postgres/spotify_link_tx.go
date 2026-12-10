package postgres

import (
	"context"
	"database/sql"

	"github.com/google/uuid"

	"github.com/xcxsar/junkbox-backend/internal/core/ports"
	"github.com/xcxsar/junkbox-backend/internal/store/sqlc"
)

// SpotifyLinkTx implementa ports.SpotifyLinkTx (SPOT-01).
type SpotifyLinkTx struct {
	db *sql.DB
}

// NewSpotifyLinkTx crea el adaptador sobre el pool dado.
func NewSpotifyLinkTx(db *sql.DB) *SpotifyLinkTx {
	return &SpotifyLinkTx{db: db}
}

var _ ports.SpotifyLinkTx = (*SpotifyLinkTx)(nil)

// WithLockedLink bloquea la fila del usuario en spotify_links durante fn.
// Una segunda petición del mismo usuario espera al commit y lee los tokens
// ya renovados.
func (t *SpotifyLinkTx) WithLockedLink(ctx context.Context, userID uuid.UUID, fn func(link sqlc.SpotifyLink, w ports.SpotifyLinkWriter) error) error {
	return runInTx(ctx, t.db, func(q *sqlc.Queries) error {
		link, err := q.GetSpotifyLinkForUpdate(ctx, userID)
		if err != nil {
			return err
		}
		return fn(link, q)
	})
}
