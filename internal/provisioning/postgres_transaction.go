package provisioning

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/ronishg27/HookForge/internal/database"
)

type PostgresTransactionBeginner struct {
	db database.Beginner
}

func NewPostgresTransactionBeginner(db database.Beginner) *PostgresTransactionBeginner {
	return &PostgresTransactionBeginner{db: db}
}

type postgresTransaction struct {
	pgx.Tx
}

func (b *PostgresTransactionBeginner) Begin(ctx context.Context) (Transaction, error) {
	tx, err := b.db.Begin(ctx)
	if err != nil {
		return nil, err
	}

	return &postgresTransaction{tx}, nil
}

var (
	_ Transaction         = (*postgresTransaction)(nil)
	_ TransactionBeginner = (*PostgresTransactionBeginner)(nil)
)
