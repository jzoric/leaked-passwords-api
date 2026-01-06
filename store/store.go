package store

import (
	"log/slog"

	"github.com/dgraph-io/badger/v4"
)

type HashEntry struct {
	Key   string
	Value string
}

type Store interface {
	Save(blob []byte) error
	GetByHash(passwordHash string) (*HashEntry, error)
}

type BadgerStore struct {
	*badger.DB

	logger *slog.Logger
}
