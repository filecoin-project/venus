package httpreader

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/filecoin-project/venus/pkg/testhelpers/testflags"
)

type errorTestTransport func(*http.Request) (*http.Response, error)

func (f errorTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type errorTestBody struct {
	io.Reader
	closeErr error
	closed   bool
}

func (b *errorTestBody) Close() error { b.closed = true; return b.closeErr }

func TestResumableReaderRejectsMissingContentLength(t *testing.T) {
	testflags.UnitTest(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
	}))
	t.Cleanup(server.Close)

	r, err := NewResumableReader(t.Context(), server.URL)
	if r != nil || !errors.Is(err, errMissingContentLength) {
		t.Fatalf("reader=%v err=%v; want nil reader and missing Content-Length error", r, err)
	}
}

func TestResumableReaderPreservesBodyCloseError(t *testing.T) {
	testflags.UnitTest(t)

	closeErr := errors.New("close failed")
	body := &errorTestBody{Reader: strings.NewReader(""), closeErr: closeErr}
	transport := errorTestTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, ContentLength: -1, Body: body}, nil
	})

	r, err := newResumableReader(t.Context(), "http://example.invalid/resource", transport)
	if r != nil || !errors.Is(err, errMissingContentLength) || !errors.Is(err, closeErr) || !body.closed {
		t.Fatalf("reader=%v err=%v closed=%v; want nil reader, both errors, and a closed body", r, err, body.closed)
	}
}
