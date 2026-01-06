package hibp

import (
	"context"
	"fmt"
	"io"
	"leaked-passwords-api/store"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

const (
	//nolint:gosec // ignore lint
	pwnedRangeAPI = "https://api.pwnedpasswords.com/range/%s"
	totalPrefixes = 0x100000 // 1,048,576  = 5-digit combinations

	httpTimeout     = 30 * time.Second
	maxIdleConn     = 100
	idleConnTimeout = 90 * time.Second
)

type Config struct {
	Workers   int
	Prefixes  int
	UserAgent string
}

type Service struct {
	config Config
	client *http.Client
	store  store.Store
	logger *slog.Logger
}

func NewService(store store.Store, logger *slog.Logger, cfg Config) *Service {
	return &Service{
		config: cfg,
		client: &http.Client{
			Timeout: httpTimeout,
			Transport: &http.Transport{
				MaxIdleConns:        maxIdleConn,
				MaxIdleConnsPerHost: cfg.Workers,
				IdleConnTimeout:     idleConnTimeout,
			},
		},
		store:  store,
		logger: logger,
	}
}

func (s *Service) Download(ctx context.Context) error {
	start := time.Now()
	s.logger.InfoContext(ctx, "Starting HIBP download",
		slog.Int("workers", s.config.Workers),
		slog.Int("prefixes", s.totalPrefixesToDownload()),
	)

	prefixes := s.generatePrefixes(ctx)

	var wg sync.WaitGroup
	var processed atomic.Int64
	var failed atomic.Int64

	for i := range s.config.Workers {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			for prefix := range prefixes {
				if ctx.Err() != nil {
					s.logger.Debug("Worker cancelled", slog.Int("worker", workerID))
					return
				}

				if err := s.processPrefix(ctx, prefix); err != nil {
					failed.Add(1)
					s.logger.Error("Failed to process prefix",
						slog.Int("worker", workerID),
						slog.String("prefix", prefix),
						slog.String("error", err.Error()),
					)
				} else {
					processed.Add(1)
					if processed.Load()%100 == 0 {
						s.logger.Info("Download progress",
							slog.Int64("processed", processed.Load()),
							slog.Int64("failed", failed.Load()),
						)
					}
				}
			}
		}(i)
	}

	wg.Wait()

	duration := time.Since(start)

	if ctx.Err() != nil {
		s.logger.WarnContext(ctx, "Download cancelled",
			slog.Int64("processed", processed.Load()),
			slog.Int64("failed", failed.Load()),
			slog.Duration("duration", duration),
		)
		return ctx.Err()
	}

	s.logger.InfoContext(ctx, "Download complete",
		slog.Int64("processed", processed.Load()),
		slog.Int64("failed", failed.Load()),
		slog.Duration("duration", duration),
	)

	if failed.Load() > 0 {
		return fmt.Errorf(
			"completed with %d failures out of %d prefixes",
			failed.Load(),
			processed.Load()+failed.Load(),
		)
	}

	return nil
}

func (s *Service) processPrefix(ctx context.Context, prefix string) error {
	body, err := s.fetchPrefix(ctx, prefix)
	if err != nil {
		return err
	}

	if storeErr := s.store.Save(body); storeErr != nil {
		return storeErr
	}

	return nil
}

func (s *Service) fetchPrefix(ctx context.Context, prefix string) ([]byte, error) {
	url := fmt.Sprintf(pwnedRangeAPI, prefix)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", s.config.UserAgent)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}

func (s *Service) generatePrefixes(ctx context.Context) <-chan string {
	total := s.totalPrefixesToDownload()
	//nolint:mnd // keep this magic number
	chBuffer := s.config.Workers * 50
	ch := make(chan string, chBuffer)

	go func() {
		defer close(ch)
		for i := range total {
			select {
			case <-ctx.Done():
				return
			case ch <- fmt.Sprintf("%05X", i):
			}
		}
	}()

	return ch
}

func (s *Service) totalPrefixesToDownload() int {
	if s.config.Prefixes > 0 && s.config.Prefixes < totalPrefixes {
		return s.config.Prefixes
	}
	return totalPrefixes
}
