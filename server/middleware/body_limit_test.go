package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
)

type bodyTestReq struct {
	Content string `json:"content" form:"content" validate:"required"`
}

const listedTestLimit = 256 << 10

func newBodyTestRouter(handled *bool) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(LimitBody(map[string]int64{
		"POST /large/:name": listedTestLimit,
		"POST /upload":      listedTestLimit,
		"POST /buffered":    listedTestLimit,
	}))

	form := func(c *gin.Context) {
		var req bodyTestReq
		var rsp proto.Response

		*handled = true
		if err := proto.ParseFormRequest(c, &req); err != nil {
			rsp.ErrRsp(c, -1, "invalid arguments")
			return
		}
		rsp.OkRspWithData(c, len(req.Content))
	}
	r.POST("/small", form)
	r.DELETE("/small", form)
	r.POST("/large/:name", form)
	r.POST("/ignores", func(c *gin.Context) {
		var rsp proto.Response
		*handled = true
		rsp.OkRsp(c)
	})
	r.POST("/upload", func(c *gin.Context) {
		var rsp proto.Response

		*handled = true
		reader, err := c.Request.MultipartReader()
		if err != nil {
			rsp.ErrRsp(c, -1, "invalid multipart data")
			return
		}
		part, err := reader.NextPart()
		if err != nil {
			rsp.ErrRsp(c, -1, "failed to read part")
			return
		}
		written, err := io.Copy(io.Discard, part)
		if err != nil {
			rsp.ErrRsp(c, -1, "write failed")
			return
		}
		rsp.OkRspWithData(c, written)
	})
	r.POST("/buffered", BufferBody, func(c *gin.Context) {
		*handled = true
		if _, err := io.ReadAll(c.Request.Body); err != nil {
			c.String(http.StatusBadRequest, "failed to read body")
			return
		}
		c.Status(http.StatusNoContent)
	})
	return r
}

func jsonBody(size int) (string, string) {
	return `{"content":"` + strings.Repeat("a", size-len(`{"content":""}`)) + `"}`, "application/json"
}

func formBody(size int) (string, string) {
	return "content=" + strings.Repeat("a", size-len("content=")), "application/x-www-form-urlencoded"
}

func multipartBody(size int) (string, string) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("file", "a.sh")
	closing := len("\r\n--" + writer.Boundary() + "--\r\n")
	_, _ = part.Write(bytes.Repeat([]byte("a"), size-body.Len()-closing))
	_ = writer.Close()
	return body.String(), writer.FormDataContentType()
}

func TestLimitBody(t *testing.T) {
	tests := []struct {
		name, method, path string
		body               func(int) (string, string)
		limit              int
		// A chunked body states no length, so the handler of a listed route
		// has to run to find out.
		handlerRuns bool
	}{
		{"JSON", http.MethodPost, "/small", jsonBody, DefaultBodyLimit, false},
		{"form", http.MethodPost, "/small", formBody, DefaultBodyLimit, false},
		{"DELETE", http.MethodDelete, "/small", jsonBody, DefaultBodyLimit, false},
		{"handler that ignores the body", http.MethodPost, "/ignores", jsonBody, DefaultBodyLimit, false},
		{"listed route", http.MethodPost, "/large/name", jsonBody, listedTestLimit, true},
		{"listed upload", http.MethodPost, "/upload", multipartBody, listedTestLimit, true},
		{"listed and buffered", http.MethodPost, "/buffered", jsonBody, listedTestLimit, false},
	}
	for _, tt := range tests {
		for _, chunked := range []bool{false, true} {
			name := tt.name
			if chunked {
				name += ", chunked"
			}
			t.Run(name, func(t *testing.T) {
				var handled bool
				r := newBodyTestRouter(&handled)
				send := func(size int) *httptest.ResponseRecorder {
					handled = false
					body, contentType := tt.body(size)
					if len(body) != size {
						t.Fatalf("body is %d bytes, want %d", len(body), size)
					}
					req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(body))
					req.Header.Set("Content-Type", contentType)
					if chunked {
						req.ContentLength = -1
					}
					recorder := httptest.NewRecorder()
					r.ServeHTTP(recorder, req)
					return recorder
				}

				if recorder := send(tt.limit); recorder.Code >= 300 || strings.Contains(recorder.Body.String(), `"code":-1`) {
					t.Fatalf("at the limit: %d %s", recorder.Code, recorder.Body)
				}

				over := tt.limit + 1
				if tt.handlerRuns && chunked {
					// A parser stops at the end of the content and does not
					// notice a few bytes behind it.
					over = 2 * tt.limit
				}
				recorder := send(over)
				if recorder.Code != http.StatusRequestEntityTooLarge {
					t.Fatalf("over the limit: %d %s", recorder.Code, recorder.Body)
				}
				var rsp proto.Response
				if err := json.Unmarshal(recorder.Body.Bytes(), &rsp); err != nil || rsp.Code != -1 || rsp.Msg == "" {
					t.Fatalf("over the limit: %+v, %v", rsp, err)
				}
				if recorder.Header().Get("Connection") != "close" {
					t.Fatal("the connection is kept with an unread body on it")
				}
				if want := tt.handlerRuns && chunked; handled != want {
					t.Fatalf("handler ran = %v, want %v", handled, want)
				}
			})
		}
	}
}

// A failure that has nothing to do with the size or the time keeps the API's
// convention of status 200 with an error code.
func TestLimitBodyKeepsOtherErrors(t *testing.T) {
	var handled bool
	r := newBodyTestRouter(&handled)
	for _, path := range []string{"/small", "/large/name"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"content":`))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		r.ServeHTTP(recorder, req)
		if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "invalid arguments") {
			t.Fatalf("%s: %d %s", path, recorder.Code, recorder.Body)
		}
	}
}
