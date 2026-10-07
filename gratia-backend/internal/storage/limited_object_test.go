package storage

import (
	"bytes"
	"errors"
	"testing"
)

func TestReadLimitedObjectAcceptsExactLimit(t *testing.T) {
	data := []byte("123456")
	got, err := readLimitedObject(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("got %q, want %q", got, data)
	}
}

func TestReadLimitedObjectRejectsOversizedBodyWithoutFullRead(t *testing.T) {
	data := bytes.Repeat([]byte("x"), 1000)
	reader := &countingReadCloser{Reader: bytes.NewReader(data)}
	got, err := readLimitedObject(reader, 64)
	if !errors.Is(err, ErrObjectTooLarge) {
		t.Fatalf("expected ErrObjectTooLarge, got %v", err)
	}
	if got != nil {
		t.Fatalf("oversized body returned %d bytes", len(got))
	}
	if reader.read > 65 {
		t.Fatalf("read %d bytes beyond max+1 bound", reader.read)
	}
}

type countingReadCloser struct {
	*bytes.Reader
	read int
}

func (r *countingReadCloser) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.read += n
	return n, err
}

func (r *countingReadCloser) Close() error { return nil }
