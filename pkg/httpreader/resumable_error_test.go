package httpreader

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type errorTestTransport func(*http.Request) (*http.Response, error)

func (f errorTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type errorTestBody struct {
	io.Reader
	closeErr error
	closed   bool
}

func (b *errorTestBody) Close() error { b.closed = true; return b.closeErr }

func TestResumableReaderPreservesContentLengthError(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	closeErr := errors.New("close failed")
	for _, closeFailure := range []error{nil, closeErr} {
		body := &errorTestBody{Reader: strings.NewReader(""), closeErr: closeFailure}
		http.DefaultTransport = errorTestTransport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: body}, nil
		})
		r, err := NewResumableReader(context.Background(), "http://example.invalid/resource")
		if r != nil || !errors.Is(err, strconv.ErrSyntax) || !body.closed {
			t.Fatalf("reader=%v err=%v closed=%v", r, err, body.closed)
		}
		if closeFailure != nil && !errors.Is(err, closeFailure) {
			t.Fatalf("close error lost: %v", err)
		}
	}
}
