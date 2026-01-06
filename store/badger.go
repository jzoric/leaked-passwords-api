package store

import (
	"errors"
	"log/slog"
	"strings"

	"github.com/dgraph-io/badger/v4"
)

func NewBadgerStore(path string, logger *slog.Logger) (*BadgerStore, error) {
	opts := badger.DefaultOptions(path)
	db, err := badger.Open(opts)
	if err != nil {
		return nil, err
	}
	return &BadgerStore{db, logger}, nil
}

func (bs *BadgerStore) CloseProvider() error {
	return bs.Close()
}

func (bs *BadgerStore) Save(blob []byte) error {
	lines := strings.Split(string(blob), "\r\n")

	err := bs.Update(func(txn *badger.Txn) error {
		for _, line := range lines {
			if line == "" {
				continue
			}

			//nolint:mnd // keep this magic number
			parts := strings.SplitN(line, ":", 2)

			//nolint:mnd // keep this magic number
			if len(parts) != 2 {
				continue
			}

			hash := parts[0]
			count := parts[1]

			if err := txn.Set([]byte(hash), []byte(count)); err != nil {
				return err
			}
		}
		return nil
	})

	if err != nil {
		return err
	}
	return nil
}

func (bs *BadgerStore) GetByHash(passwordHash string) (*HashEntry, error) {
	bs.logger.Info("Get by password hash", "hash", passwordHash)
	var entry *HashEntry

	err := bs.View(func(txn *badger.Txn) error {
		i, err := txn.Get([]byte(passwordHash))
		if err != nil {
			if errors.Is(err, badger.ErrKeyNotFound) {
				entry = nil
				return nil
			}
			return err
		}

		val, err := i.ValueCopy(nil)
		if err != nil {
			return err
		}

		entry = &HashEntry{
			Key:   passwordHash,
			Value: string(val),
		}
		return nil
	})

	if err != nil {
		return nil, err
	}

	return entry, nil
}
