package mjpeg

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"
)

// A frame goes out in chunks that each get writeWait, so a slow link that keeps
// moving stays connected and only a viewer that stopped reading is dropped.
const writeChunkSize = 64 * 1024

var (
	crlf      = []byte("\r\n")
	writeWait = 10 * time.Second
)

// viewer carries frames from the streamer to one request handler. The streamer
// only calls offer; the handler alone touches the response, in serve.
type viewer struct {
	frames chan []byte
}

func newViewer() *viewer {
	return &viewer{frames: make(chan []byte, 1)}
}

// offer replaces a frame the viewer has not picked up yet and never blocks.
// All viewers share the frame, so nobody may modify it.
func (v *viewer) offer(frame []byte) {
	select {
	case <-v.frames:
	default:
	}
	select {
	case v.frames <- frame:
	default:
	}
}

// serve writes frames until the request ends or the viewer stops reading.
func (v *viewer) serve(ctx context.Context, w http.ResponseWriter) error {
	out := &frameWriter{ctx: ctx, writer: w, control: http.NewResponseController(w)}
	// The server still has to end the response after the handler returns, which
	// would wait forever for a stalled viewer without a deadline.
	defer func() { _ = out.control.SetWriteDeadline(time.Now().Add(writeWait)) }()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case frame := <-v.frames:
			if err := out.writeFrame(frame); err != nil {
				return err
			}
		}
	}
}

type frameWriter struct {
	ctx     context.Context
	writer  http.ResponseWriter
	control *http.ResponseController
}

func (f *frameWriter) writeFrame(data []byte) error {
	header := "--frame\r\nContent-Type: image/jpeg\r\nContent-Length: " + strconv.Itoa(len(data)) + "\r\n\r\n"
	if err := f.write([]byte(header)); err != nil {
		return err
	}
	for chunk := range slices.Chunk(data, writeChunkSize) {
		if err := f.write(chunk); err != nil {
			return err
		}
	}
	if err := f.write(crlf); err != nil {
		return err
	}
	if err := f.control.Flush(); err != nil {
		return err
	}

	// HTTP/2 resets the stream when a deadline passes even if nothing is being
	// written, and an unchanged screen sends no frames.
	return f.control.SetWriteDeadline(time.Time{})
}

func (f *frameWriter) write(data []byte) error {
	if err := f.ctx.Err(); err != nil {
		return err
	}
	if err := f.control.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
		return err
	}
	_, err := f.writer.Write(data)
	return err
}
