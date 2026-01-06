package store

import (
	"errors"
)

var ErrNotImplemented = errors.New("not implemented")

type InMemoryStore struct {
}

func NewInMemoryStore() *InMemoryStore {
	return &InMemoryStore{}
}

func (ims *InMemoryStore) Save(_ []byte) error {
	return ErrNotImplemented
}

func (ims *InMemoryStore) GetByHash(_ string) (*HashEntry, error) {
	return nil, ErrNotImplemented
}
