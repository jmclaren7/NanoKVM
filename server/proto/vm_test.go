package proto

import (
	"strings"
	"testing"
)

func TestDeviceSettingRanges(t *testing.T) {
	accepted := []any{
		// everything the web UI offers
		&SetSwapReq{Size: 0}, &SetSwapReq{Size: 64}, &SetSwapReq{Size: 128}, &SetSwapReq{Size: 256}, &SetSwapReq{Size: 512},
		&SetGpioReq{Type: "power", Duration: 800}, &SetGpioReq{Type: "power", Duration: 1000}, &SetGpioReq{Type: "power", Duration: 30000},
		// a client that leaves the duration out gets the default
		&SetGpioReq{Type: "reset"},
		&SetWebTitleReq{}, &SetWebTitleReq{Title: strings.Repeat("ß", 256)},
		&SetMacNameReq{Mac: "00:11:22:33:44:55", Name: strings.Repeat("ß", 64)},
		// the limit
		&SetSwapReq{Size: 2048}, &SetGpioReq{Type: "power", Duration: 60000},
	}
	for _, req := range accepted {
		if err := ValidateRequest(req); err != nil {
			t.Errorf("%T%.60v was refused: %v", req, req, err)
		}
	}

	refused := []any{
		&SetSwapReq{Size: -1}, &SetSwapReq{Size: 2049},
		&SetGpioReq{Type: "power", Duration: 60001}, &SetGpioReq{Type: "power", Duration: ^uint(0)},
		&SetWebTitleReq{Title: strings.Repeat("x", 257)},
		&SetMacNameReq{Mac: "00:11:22:33:44:55", Name: strings.Repeat("x", 65)},
	}
	for _, req := range refused {
		if err := ValidateRequest(req); err == nil {
			t.Errorf("%T%.60v was accepted", req, req)
		}
	}
}
