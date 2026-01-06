package main

import (
	//nolint:gosec // really need sha1
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"leaked-passwords-api/store"
	"log/slog"
	"strconv"
	"strings"
)

type PasswordHash struct {
	Hash  string
	Count uint64
}

type PasswordService struct {
	store  store.Store
	logger *slog.Logger
}

func NewPasswordService(s store.Store, logger *slog.Logger) *PasswordService {
	return &PasswordService{
		store:  s,
		logger: logger,
	}
}

func (ps *PasswordService) HashPassword(password string) string {
	//nolint:gosec // really need sha1
	hashBytes := sha1.Sum([]byte(password))
	hashHex := strings.ToUpper(hex.EncodeToString(hashBytes[:]))
	return hashHex
}

func (ps *PasswordService) Check(hashedPassword string) (*PasswordHash, error) {
	hash, err := ps.GetByHash(hashedPassword)
	if err != nil {
		return nil, err
	}

	if hash == nil {
		//nolint:nilnil // this is fine
		return nil, nil
	}

	return hash, nil
}

func (ps *PasswordService) GetByHash(hash string) (*PasswordHash, error) {
	entry, err := ps.store.GetByHash(hash[5:]) // remove prefix before db search
	if err != nil {
		return nil, fmt.Errorf("store lookup failed: %w", err)
	}

	if entry == nil {
		//nolint:nilnil // this is fine
		return nil, nil
	}

	count, _ := strconv.ParseUint(entry.Value, 10, 64)

	return &PasswordHash{
		Hash:  entry.Key,
		Count: count,
	}, nil
}
