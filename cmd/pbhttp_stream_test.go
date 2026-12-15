package main

import (
	"bufio"
	"bytes"
	"io"
	"testing"
)

// overReportingWriter mimics PocketBase's gzip writer: the write that crosses
// its threshold reports the whole buffered length instead of len(b).
type overReportingWriter struct {
	buf       bytes.Buffer
	threshold int
	crossed   bool
}

func (w *overReportingWriter) Write(b []byte) (int, error) {
	w.buf.Write(b)
	if !w.crossed && w.buf.Len() >= w.threshold {
		w.crossed = true
		return w.buf.Len(), nil
	}
	return len(b), nil
}

func TestExactCountWriterWithBufioSource(t *testing.T) {
	src := bytes.Repeat([]byte("0123456789abcdef"), 512) // 8 KiB
	dst := &overReportingWriter{threshold: 1024}
	br := bufio.NewReaderSize(bytes.NewReader(src), 512)
	if _, err := br.Peek(512); err != nil {
		t.Fatal(err)
	}
	n, err := io.Copy(exactCountWriter{dst}, br)
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if n != int64(len(src)) || !bytes.Equal(dst.buf.Bytes(), src) {
		t.Fatalf("copied %d bytes, want %d (content equal: %v)", n, len(src), bytes.Equal(dst.buf.Bytes(), src))
	}
}
