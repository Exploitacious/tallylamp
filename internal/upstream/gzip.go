package upstream

import (
	"bufio"
	"compress/gzip"
	"errors"
	"io"

	"github.com/Exploitacious/tallylamp/internal/model"
	"github.com/Exploitacious/tallylamp/internal/neterr"
)

type unpacked struct {
	io.Reader
	s *stream
}

func (u unpacked) Close() error { return u.s.Close() }

// unpack sniffs for gzip: some servers send guide.xml.gz as a plain file, with
// no Content-Encoding for the transport to act on.
func unpack(op string, s *stream) (io.ReadCloser, error) {
	br := bufio.NewReader(s)
	magic, err := br.Peek(2)
	if err != nil {
		s.Close()
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return nil, safeRead(op, err)
	}
	if magic[0] != 0x1f || magic[1] != 0x8b {
		return unpacked{br, s}, nil
	}
	zr, err := gzip.NewReader(br)
	if err != nil {
		s.Close()
		return nil, safeRead(op, err)
	}
	return unpacked{gzipReader{op, zr}, s}, nil
}

type gzipReader struct {
	op string
	r  io.Reader
}

func (g gzipReader) Read(p []byte) (int, error) {
	n, err := g.r.Read(p)
	if err != nil && err != io.EOF {
		err = safeRead(g.op, err)
	}
	return n, err
}

// safeRead keeps errors that are already safe and replaces the rest.
func safeRead(op string, err error) error {
	var e *neterr.Error
	if errors.As(err, &e) {
		return e
	}
	return neterr.New(op, model.ErrUnavailable, err)
}
