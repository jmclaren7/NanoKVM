package middleware

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
)

// DefaultBodyLimit is the largest request body of a route that names no limit
// of its own. Such a body is held in memory before the login is checked, so
// this is also what a client without a login can make the device hold for each
// connection.
const DefaultBodyLimit = 64 << 10

const (
	// How long a client may send nothing in the middle of an upload. There is
	// no limit on the whole transfer.
	uploadStallTimeout = 2 * time.Minute
	// How long to wait for the rest of a body that the handler left unread.
	bodyDrainTimeout = 10 * time.Second
	// Setting a deadline is slow on HTTP/2, and mime/multipart reads only 4 KiB
	// at a time.
	uploadReadSize = 32 << 10
)

type bodyLimiter struct {
	limits map[string]int64
	stall  time.Duration
	drain  time.Duration
}

// LimitBody caps the request body of every route and answers 413 above the
// limit. The keys of limits are a method and a route pattern, for example
// "POST /api/vm/script/upload"; all other requests get DefaultBodyLimit.
//
// A body under the default limit is read before the handler runs, so an
// oversized or unfinished one is refused before anything has been changed. A
// listed route reads its body itself, after the login check. When that read
// goes over the limit, ErrRsp answers with 413 whatever the handler reports.
func LimitBody(limits map[string]int64) gin.HandlerFunc {
	return bodyLimiter{limits: limits, stall: uploadStallTimeout, drain: bodyDrainTimeout}.handle
}

func (l bodyLimiter) handle(c *gin.Context) {
	if !hasBody(c.Request) {
		return
	}

	limit, listed := l.limits[c.Request.Method+" "+c.FullPath()]
	if !listed {
		limit = DefaultBodyLimit
	}
	if c.Request.ContentLength > limit {
		refuseBody(c, http.StatusRequestEntityTooLarge)
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)

	// The server's ReadTimeout applies to this read.
	if !listed {
		BufferBody(c)
		return
	}

	body := &uploadBody{
		ReadCloser: c.Request.Body,
		c:          c,
		conn:       http.NewResponseController(c.Writer),
		stall:      l.stall,
	}
	c.Request.Body = struct {
		io.Reader
		io.Closer
	}{bufio.NewReaderSize(body, uploadReadSize), body}
	_ = body.conn.SetReadDeadline(time.Time{})
	// net/http reads on for a while when a handler leaves part of the body,
	// for example after a failed login check.
	defer func() {
		if !body.finished {
			_ = body.conn.SetReadDeadline(time.Now().Add(l.drain))
		}
	}()

	c.Next()
}

// BufferBody reads the whole body before the next handler runs and answers the
// request itself when that fails. Use it after the login check, for a listed
// route whose handler does not report errors through ErrRsp.
func BufferBody(c *gin.Context) {
	if !hasBody(c.Request) {
		return
	}

	data, err := io.ReadAll(c.Request.Body)
	if err != nil {
		status := bodyErrorStatus(err)
		if status == 0 {
			status = http.StatusBadRequest
		}
		refuseBody(c, status)
		return
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(data))
}

// uploadBody is the body of a listed route. It gives up on a client that stops
// sending, and records why a read failed for ErrRsp.
type uploadBody struct {
	io.ReadCloser
	c        *gin.Context
	conn     *http.ResponseController
	stall    time.Duration
	finished bool
}

func (b *uploadBody) Read(p []byte) (int, error) {
	// The deadline must not run while the handler is busy with what it has
	// read: on HTTP/2 an expired one ends the body for good.
	_ = b.conn.SetReadDeadline(time.Now().Add(b.stall))
	n, err := b.ReadCloser.Read(p)
	_ = b.conn.SetReadDeadline(time.Time{})

	if err == io.EOF {
		b.finished = true
	} else if status := bodyErrorStatus(err); status != 0 {
		closeAfterResponse(b.c)
		proto.SetErrStatus(b.c, status)
	}
	return n, err
}

// hasBody relies on net/http reporting a body of unknown length as -1.
func hasBody(r *http.Request) bool {
	return r.Body != nil && r.ContentLength != 0
}

// bodyErrorStatus returns 0 for an error that is neither about the size of the
// body nor about the time it took.
func bodyErrorStatus(err error) int {
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err, os.ErrDeadlineExceeded):
		return http.StatusRequestTimeout
	default:
		return 0
	}
}

func refuseBody(c *gin.Context, status int) {
	var rsp proto.Response

	closeAfterResponse(c)
	proto.SetErrStatus(c, status)
	rsp.ErrRsp(c, -1, "")
	c.Abort()
}

// closeAfterResponse keeps the unread rest of a body from being taken for the
// next request. HTTP/2 resets the one stream instead, and the header would end
// the whole connection there.
func closeAfterResponse(c *gin.Context) {
	if c.Request.ProtoMajor == 1 {
		c.Header("Connection", "close")
	}
}
