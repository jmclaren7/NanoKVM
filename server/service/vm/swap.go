package vm

import (
	"fmt"
	"os"
	"os/exec"
	"sync"
	"time"

	"NanoKVM-Server/proto"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

var (
	SwapFile    = "/swapfile"
	InittabPath = "/etc/inittab"
	TempInittab = "/etc/.inittab.tmp"

	// swapMutex covers the swap file and its entry in the inittab.
	swapMutex sync.Mutex

	runSwapCommand = func(name string, args ...string) error {
		return exec.Command(name, args...).Run()
	}
)

func (s *Service) GetSwap(c *gin.Context) {
	var rsp proto.Response

	rsp.OkRspWithData(c, &proto.GetSwapRsp{
		Size: getSwapSize(),
	})
}

func (s *Service) SetSwap(c *gin.Context) {
	var rsp proto.Response
	var req proto.SetSwapReq

	if err := proto.ParseFormRequest(c, &req); err != nil {
		rsp.ErrRsp(c, -1, "invalid arguments")
		return
	}

	swapMutex.Lock()
	defer swapMutex.Unlock()

	size := getSwapSize()

	if req.Size == 0 {
		if size != 0 {
			if err := disableSwap(); err != nil {
				rsp.ErrRsp(c, -2, "disable swap failed")
				return
			}
		}
		if err := disableInittab(); err != nil {
			rsp.ErrRsp(c, -3, "disable inittab failed")
			return
		}
	} else {
		if req.Size != size {
			if err := enableSwap(req.Size); err != nil {
				if getSwapSize() == 0 {
					_ = disableInittab()
				}
				rsp.ErrRsp(c, -4, "enable swap failed")
				return
			}
		}
		if err := enableInittab(); err != nil {
			rsp.ErrRsp(c, -5, "enable inittab failed")
			return
		}
	}

	rsp.OkRsp(c)
}

func getSwapSize() int64 {
	fileInfo, err := os.Stat(SwapFile)
	if err != nil {
		return 0
	}

	return fileInfo.Size() / 1024 / 1024
}

func enableSwap(size int64) error {
	if getSwapSize() > 0 {
		if err := disableSwap(); err != nil {
			return err
		}
	}

	commands := [][]string{
		{"fallocate", "-l", fmt.Sprintf("%dM", size), SwapFile},
		{"chmod", "600", SwapFile},
		{"mkswap", SwapFile},
		{"swapon", SwapFile},
	}

	for _, command := range commands {
		err := runSwapCommand(command[0], command[1:]...)
		if err != nil {
			log.Errorf("failed to execute %v: %s", command, err)
			// The size of the file is what reports swap as enabled.
			_ = os.Remove(SwapFile)
			return err
		}

		time.Sleep(300 * time.Millisecond)
	}

	log.Debugf("set swap file size: %d", size)
	return nil
}

func disableSwap() error {
	if err := runSwapCommand("swapoff", "-a"); err != nil {
		log.Errorf("failed to execute swapoff: %s", err)
		return err
	}

	if err := os.Remove(SwapFile); err != nil {
		log.Errorf("failed to delete %s: %s", SwapFile, err)
		return err
	}

	return nil
}

func enableInittab() error {
	err := updateInittab(InittabPath, TempInittab, true)
	if err != nil {
		log.Errorf("write inittab failed: %s", err)
	}
	return err
}

func disableInittab() error {
	err := updateInittab(InittabPath, TempInittab, false)
	if err != nil {
		log.Errorf("write inittab failed: %s", err)
	}
	return err
}
