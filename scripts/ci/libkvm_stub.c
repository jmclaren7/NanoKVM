/*
 * Host stand-in for libkvm.so, used only to link and run the Go tests on a
 * build machine. The real library is a riscv64 binary that drives the capture
 * hardware (server/dl_lib/libkvm.so, source under support/sg2002/additional).
 * Every function here reports "no hardware": no frame, no signal.
 *
 * Keep the signatures in step with server/include/kvm_vision.h; the compiler
 * checks them against that header.
 */
#include <stddef.h>

#include "kvm_vision.h"

void kvmv_init(uint8_t debug_info) { (void)debug_info; }

void kvmv_deinit(void) {}

int kvmv_read_img(uint16_t width, uint16_t height, uint8_t type,
                  uint16_t quality, uint16_t fps, kvmv_frame_t *frame)
{
    (void)width;
    (void)height;
    (void)type;
    (void)quality;
    (void)fps;
    if (frame != NULL) {
        frame->data = NULL;
        frame->size = 0;
    }
    return IMG_NOT_EXIST;
}

void kvmv_release_frame(kvmv_frame_t *frame) { (void)frame; }

void kvmv_stop_stream(uint8_t type) { (void)type; }

void set_h264_gop(uint8_t gop) { (void)gop; }

void set_frame_detact(uint8_t interval) { (void)interval; }

int kvmv_hdmi_control(uint8_t enable)
{
    (void)enable;
    return 0;
}

uint8_t kvmv_hdmi_signal_active(void) { return 0; }

int kvmv_capture_state(uint64_t *receiver_sequence)
{
    if (receiver_sequence != NULL) {
        *receiver_sequence = 0;
    }
    return 0;
}
