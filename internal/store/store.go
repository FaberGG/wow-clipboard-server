// Package store gestiona la conexión a PostgreSQL y las transacciones.
// Las consultas tipadas las genera sqlc en el subpaquete db.
package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store envuelve el pool de conexiones a PostgreSQL.
type Store struct {
	Pool *pgxpool.Pool
}

// Open crea el pool y comprueba que la base de datos responde.
func Open(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("crear pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}

	return &Store{Pool: pool}, nil
}

// Ping comprueba que la base de datos sigue disponible.
func (s *Store) Ping(ctx context.Context) error {
	return s.Pool.Ping(ctx)
}

// Close cierra todas las conexiones del pool.
func (s *Store) Close() {
	s.Pool.Close()
}
