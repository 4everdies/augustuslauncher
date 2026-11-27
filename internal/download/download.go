package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type ProgressFunc func(downloaded, total int64)

type Client struct {
	HTTP     *http.Client
	Attempts int
}

func NewClient() *Client {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 45 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &Client{
		HTTP:     &http.Client{Transport: transport},
		Attempts: 3,
	}
}

func (c *Client) Fetch(ctx context.Context, url, dest, wantSHA256 string, progress ProgressFunc) error {
	var lastErr error
	for attempt := 1; attempt <= c.Attempts; attempt++ {
		if attempt > 1 {
			delay := time.Duration(1<<uint(attempt-2)) * time.Second
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delay):
			}
		}
		err := c.fetchOnce(ctx, url, dest, wantSHA256, progress)
		if err == nil {
			return nil
		}
		lastErr = err
		if !retryable(err) {
			return err
		}
	}
	return fmt.Errorf("download failed after %d attempts: %w", c.Attempts, lastErr)
}

func (c *Client) fetchOnce(ctx context.Context, url, dest, wantSHA256 string, progress ProgressFunc) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "augustus-launcher/1.0 (+https://github.com/4everdies/augustuslauncher)")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return &httpStatusError{URL: url, Status: resp.StatusCode}
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}

	part := dest + ".part"
	f, err := os.Create(part)
	if err != nil {
		return err
	}

	total := resp.ContentLength
	pw := &progressWriter{w: f, total: total, cb: progress}

	written, copyErr := io.Copy(pw, resp.Body)
	if copyErr == nil {
		copyErr = f.Sync()
	}
	closeErr := f.Close()

	if copyErr != nil {
		_ = os.Remove(part)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(part)
		return closeErr
	}
	if total > 0 && written != total {
		_ = os.Remove(part)
		return &transientError{err: fmt.Errorf("short read: got %d of %d bytes", written, total)}
	}
	if progress != nil {
		progress(written, written)
	}

	if wantSHA256 != "" {
		sum, err := SHA256File(part)
		if err != nil {
			_ = os.Remove(part)
			return err
		}
		if !strings.EqualFold(sum, wantSHA256) {
			_ = os.Remove(part)
			return &transientError{err: fmt.Errorf("checksum mismatch for %s: got %s want %s", filepath.Base(dest), sum, wantSHA256)}
		}
	}

	if err := os.Rename(part, dest); err != nil {
		_ = os.Remove(part)
		return err
	}
	return nil
}

func SHA256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type httpStatusError struct {
	URL    string
	Status int
}

func (e *httpStatusError) Error() string {
	return fmt.Sprintf("%s returned HTTP %d", e.URL, e.Status)
}

type transientError struct{ err error }

func (e *transientError) Error() string { return e.err.Error() }
func (e *transientError) Unwrap() error { return e.err }

func retryable(err error) bool {
	var se *httpStatusError
	if errors.As(err, &se) {
		return se.Status == http.StatusTooManyRequests || se.Status >= 500
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var te *transientError
	if errors.As(err, &te) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	return false
}

type progressWriter struct {
	w       io.Writer
	total   int64
	written int64
	last    time.Time
	cb      ProgressFunc
}

func (p *progressWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	p.written += int64(n)
	if p.cb != nil && (p.last.IsZero() || time.Since(p.last) >= 100*time.Millisecond) {
		p.last = time.Now()
		p.cb(p.written, p.total)
	}
	return n, err
}
