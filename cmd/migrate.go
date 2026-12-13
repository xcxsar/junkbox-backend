package cmd

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"text/tabwriter"
	"time"

	"github.com/pressly/goose/v3"
	"github.com/spf13/cobra"

	"github.com/xcxsar/junkbox-backend/config"
	"github.com/xcxsar/junkbox-backend/db"
	"github.com/xcxsar/junkbox-backend/internal/adapters/secondary/postgres"
)

// migrateCmd aplica las migraciones embebidas en el binario (DEPLOY-01). Es
// lo que corre la fase release de Heroku: lee DATABASE_URL, que Heroku
// actualiza al rotar las credenciales, en lugar de GOOSE_DBSTRING. Las
// migraciones nuevas, el rollback y la creación siguen en el Makefile.
var migrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Aplica las migraciones pendientes (igual que migrate up)",
	Long: `Aplica las migraciones pendientes de db/migrations, embebidas en el
binario, contra DATABASE_URL. Solo necesita DATABASE_URL (del entorno o de
--config). "migrate status" muestra cuáles están aplicadas.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error { return runMigrateUp(cmd) },
}

var migrateUpCmd = &cobra.Command{
	Use:   "up",
	Short: "Aplica las migraciones pendientes",
	Args:  cobra.NoArgs,
	RunE:  func(cmd *cobra.Command, _ []string) error { return runMigrateUp(cmd) },
}

var migrateStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Muestra qué migraciones están aplicadas y cuáles pendientes",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		ctx, provider, closeDB, err := newMigrationProvider(cmd)
		if err != nil {
			return err
		}
		defer closeDB()
		statuses, err := provider.Status(ctx)
		if err != nil {
			return fmt.Errorf("migrate: estado: %w", err)
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "APLICADA\tMIGRACIÓN")
		pending := 0
		for _, s := range statuses {
			applied := "pendiente"
			if s.State == goose.StateApplied {
				applied = s.AppliedAt.Local().Format(time.DateTime)
			} else {
				pending++
			}
			fmt.Fprintf(w, "%s\t%s\n", applied, s.Source.Path)
		}
		if err := w.Flush(); err != nil {
			return err
		}
		fmt.Printf("%d migraciones, %d pendientes\n", len(statuses), pending)
		return nil
	},
}

func init() {
	migrateCmd.AddCommand(migrateUpCmd, migrateStatusCmd)
	rootCmd.AddCommand(migrateCmd)
}

func runMigrateUp(cmd *cobra.Command) error {
	ctx, provider, closeDB, err := newMigrationProvider(cmd)
	if err != nil {
		return err
	}
	defer closeDB()
	results, err := provider.Up(ctx)
	for _, r := range results {
		fmt.Printf("migrate: %s (%s)\n", r.Source.Path, r.Duration.Round(time.Millisecond))
	}
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if len(results) == 0 {
		fmt.Println("migrate: sin migraciones pendientes")
	} else {
		fmt.Printf("migrate: %d migraciones aplicadas\n", len(results))
	}
	return nil
}

// newMigrationProvider abre la base de DATABASE_URL y prepara goose con las
// migraciones embebidas.
func newMigrationProvider(cmd *cobra.Command) (context.Context, *goose.Provider, func(), error) {
	dsn, err := config.DatabaseURL(configFile)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	conn, err := postgres.Open(ctx, dsn, postgres.Options{})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("db: %w", err)
	}
	fsys, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		_ = conn.Close()
		return nil, nil, nil, fmt.Errorf("migrate: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, conn, fsys)
	if err != nil {
		_ = conn.Close()
		return nil, nil, nil, fmt.Errorf("migrate: %w", err)
	}
	return ctx, provider, func() { _ = conn.Close() }, nil
}
