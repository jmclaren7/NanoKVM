# Prebuilt binaries

The files below are in the repository as binaries, so their content cannot be
reviewed in a pull request. The boot image and the modules run in the kernel of
the device, and the server, which runs as root, loads some of the libraries.

`scripts/ci/check-binaries.py` compares this list with the repository in the
Checks workflow. It fails when a binary has changed, is new, or is gone. A binary
is any tracked file that is not UTF-8 text, whatever its name. Images, fonts and
icons are out of scope, and so is what a build downloads.

A matching hash shows that a file is the recorded one. It does not show that the
file is harmless.

## When the check fails

1. Find the commit that changed the file and its reason. If there is no good
   reason, restore the file.
2. Find out where the new file comes from. Write "not known" if that is the
   result.
3. Update the row: size, hash, description, origin and commit. Delete the row of
   a file that was removed on purpose.

## Files

"Last changed" is the commit in
[sipeed/NanoKVM](https://github.com/sipeed/NanoKVM) and its author, from
upstream's full history. A shallow clone names a later commit.

| File | Size | SHA-256 | What it is | Origin | Last changed |
| --- | ---: | --- | --- | --- | --- |
| `kvmapp/system/firmware/boot.sd` | 11,532,636 | `8a3f5b4a8273b7df84d9efed4f8a3c80991aa88e5d051044fba1e576e40853e9` | Boot image: Linux 5.10.4, ramdisk, device tree | [Sipeed SDK, own configuration](#boot-image) | `667e30b` 2026-12-10, 916BGAI |
| `kvmapp/system/firmware/lontium_hdmi.ko` | 38,528 | `54a78271db4c154dfcf98742476b9e7c1d06f42610f50d5ca83449fa0e0c788c` | Kernel module: HDMI receiver | [Sipeed SDK, not confirmed](#kernel-modules) | `df4a8d8` 2026-11-30, 916BGAI |
| `kvmapp/system/firmware/soph_mipi_rx.ko` | 122,776 | `63cbc64796f04dc1c3232d734c78e5525b1361c024636036dc6fff8d0acad760` | Kernel module: MIPI camera input | [Sipeed SDK](#kernel-modules) | `80ab5af` 2026-11-24, 916BGAI |
| `server/dl_lib/libaaccomm2.so` | 5,648 | `37f8f739b8b672e3af5f4d5216bbbee87c84da55f916f7c8bf22031188f116cf` | AAC audio, common part | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libaacdec2.so` | 5,888 | `849f83607e546916cfbb72a2768670faa93fba7f4aded94428da0f25c5d13c1f` | AAC decoder | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libaacenc2.so` | 5,872 | `efc799954cb8e3a7f70d21ce04ff2c0cbf5371373fc0b2b881c8fac523b6b402` | AAC encoder | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libaacsbrdec2.so` | 5,648 | `93f33208e8f7d1a7e11fad400e74ef70bce6f64924db8b1cbbdaa2a09306fb37` | AAC decoder, SBR part | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libaacsbrenc2.so` | 5,648 | `da9beaad3606a0d37993f9145ac15a453cfc22a98254981c7a854aac7c1cb2bb` | AAC encoder, SBR part | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libae.so` | 131,360 | `5e75b98a9313b8d0f39c4daca4ed4671472701b386d707eb4baed2a24631ee60` | ISP: auto exposure | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libaf.so` | 5,512 | `eec4150e44bcfe36002c979baae85bdb4de35ad6884fdbb333c7be71869203e7` | ISP: auto focus | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libawb.so` | 51,568 | `b43ddce40fb9779cdabebf1e778fbaef096facb74bdbecabf4531dc5223f48c9` | ISP: auto white balance | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libcli.so` | 40,864 | `f2b91c8ce221b04a8566b0c3d1716cf79961a82fb63d45cf54d71274935e154c` | Command line helper | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libcvi_RES1.so` | 5,824 | `3c13c4ec1168ef334d532e853ed9bed80c63c0a8379675e5139938aa30873e1b` | Audio resampler (`cvi_resample_ver3_fromInfi_20210629`) | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libcvi_VoiceEngine.so` | 18,320 | `8320815d2c42601461302556ed1707501b91e2ba6cf487a67edfe07a1ba91d06` | Audio encoding and decoding (G.711, AAC) | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libcvi_audio.so` | 120,528 | `3595d4d7c831190b19c6d0e511cc1c90ed2429d565b2476dcce83980996f68c6` | Audio input and output (`master_20220429_tiny0323newsdk_ver5_downRes`) | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libcvi_bin.so` | 33,744 | `619c75697eec3ddebeb32c010ab0ffd79bdc5ab40d6df8c8eca8decfcb9a72c0` | Reads and writes the tuning parameter file | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libcvi_bin_isp.so` | 303,472 | `c415a68235596bc404d14294d8be0152b119ebdd4efc64481cc0b0d0f3ff2b95` | ISP part of the tuning parameter file (commit `fc6ce647`) | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libcvi_ispd2.so` | 201,464 | `406a291162d4e2f3aaebab0340f68c3fb3f42610cd2ed64bafea85bfd4409007` | ISP tuning server for a PC tool (`v4.1.0`) | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libcvi_ive.so` | 92,488 | `70ef11381f90786e47ed939dfef20310872b71434fab02c02efb33bdc943cd0d` | Image processing accelerator | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libcvi_ssp.so` | 51,600 | `279cd351a5ef860d19f6eb44d640a335916063795658c6b5965937a2d2fa60e2` | Audio signal processing (`SSP_VER20220128`) | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libcvi_vqe.so` | 35,152 | `ab55102c0c32916168467c58e64e0bb03ccfb0fd9a0392baf8bdfc8762fc219e` | Voice quality enhancement, input | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libdnvqe.so` | 5,392 | `2a7e3a6bffc103eb4738be34f62bcbd3dce01793b6ceabd5f4af635e97aab118` | Voice quality enhancement, output | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libini.so` | 5,432 | `40733d994c0fd557a7f50274e69594a366eeaeef519bfb160468e14ed7b79f93` | INI file parser (inih) | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libisp.so` | 287,368 | `ffcfcbb950d58839eea36249509bdce31ea580816bdff238b2939ef8991eaa20` | Image signal processor control | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libisp_algo.so` | 136,984 | `f544fe04a760a13b21d9c34c31110e21bc73ba46f09f686e78bdcfa9c49b0373` | ISP algorithms | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libjson-c.so.5` | 51,680 | `7078bd892ed052d449f1d71b871c0f0d7916dc37a6c80bd1e47378e397d970f5` | JSON parser json-c (`0.15.99`) | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libkvm.so` | 27,296 | `0f3cb38a006d1aa019259840b6a290df23df5b452b935d570d3727a285825844` | Capture and encoding for the server | [Source in this repository](#video-libraries) | `80ab5af` 2026-11-24, 916BGAI |
| `server/dl_lib/libkvm_mmf.so` | 86,288 | `c244de9897b3e0b17b7fbee3cf37928db362568e7233f73ea6d5207bae925bd7` | Capture and encoding on top of the middleware | [Source in this repository](#video-libraries) | `80ab5af` 2026-11-24, 916BGAI |
| `server/dl_lib/libmipi_tx.so` | 5,312 | `65f362e1a567025091039b6b30327a92a86da8f0cea464c32f8dc5c14be7bf42` | MIPI display output | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libmisc.so` | 18,080 | `c78d2d3cc1dc04da04ea7ef82a4656a1d0911e0784a4c0476b40475ea59cc8fe` | Chip eFuse access | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libopencv_core.so.409` | 1,612,568 | `fc4ffdd709d2241e7392bb0f6f7ade1a5b1dbbefe5b5551dd2f5ae5ec11ff566` | OpenCV 4.9.0, `core` | [MaixCDK release](#opencv) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libopencv_highgui.so.409` | 93,224 | `77ac57b3f652d3df598f89dcbebabb61a31a5794933d4fe703e2875fa83f261f` | OpenCV 4.9.0, `highgui` | [MaixCDK release](#opencv) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libopencv_imgcodecs.so.409` | 725,280 | `4ffc0253a75c47374ba5400d5ba3687c072943c99f83774150b4b800f00029c0` | OpenCV 4.9.0, `imgcodecs` | [MaixCDK release](#opencv) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libopencv_imgproc.so.409` | 1,774,000 | `b01ee9a078c25fbe80aae6ebc5d3da52eebbbef2cb51362808d1d5fe139abff1` | OpenCV 4.9.0, `imgproc` | [MaixCDK release](#opencv) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libosdc.so` | 26,672 | `d257c858a4c897530a0ddf3800b4d4207f59d530b15c2980c76b3ae5f6725014` | On-screen display | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libraw_dump.so` | 22,592 | `8364a3889a9e4a0cb039fd5dc5ed5d096af23e5d34366b5915291cf5cec81e36` | Raw sensor frame dump | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libsys.so` | 60,472 | `c1faab8e19593aa5cca7050c9c89d64846e16a4a207784b0e12de81587c31ffe` | Middleware core: memory, module binding (commit `67a90e2`) | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libtinyalsa.so` | 30,664 | `bb6224946f6b58c3e2c2be7f42c713d48eb1edee7263665013660355e4a45601` | ALSA client library tinyalsa | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libvdec.so` | 9,712 | `f9c3bb7668d3074704d5159ab47436323d14569fc1c0557b526efa2829145d9b` | Video decoder | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libvenc.so` | 13,856 | `427bac7c499c226b249c6fb6e4b380f9d3929c3daf5d660503ec377ba5fe1395` | Video encoder | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `server/dl_lib/libvpu.so` | 167,792 | `5375da35aebc62a0554cbde8f08bf2ff50959661871a809e2629c8c92d1d5ba9` | Video input, scaling and output | [MaixCDK](#sophgo-middleware) | `5a39562` 2024-12-04, wj-xiao |
| `tools/nanokvm_update_edid/E21_NanoKVM.bin` | 256 | `526e33a7d63d8deddbcbb00bc3b89a3a88fae1059f8d16a5b5b3fbd28742146e` | EDID data written to the HDMI receiver, no code | [Not known](#edid-data) | `350dbdf` 2025-08-29, BuGu |

## Origins

Checked on 2026-12-28. "Identical" means byte for byte. Two of Sipeed's public
repositories come up often:

- **SDK**: [sipeed/LicheeRV-Nano-Build](https://github.com/sipeed/LicheeRV-Nano-Build),
  branch `NanoKVM`, at `20e95c97` (2026-12-08). The NanoKVM Full Image workflow
  builds the base system from this commit.
- **MaixCDK**: [sipeed/MaixCDK](https://github.com/sipeed/MaixCDK).

All ELF files were compiled with `Xuantie-900 linux-5.10.4 musl gcc Toolchain
V2.6.1 B-20220906`, GCC 10.2.0, except `libtinyalsa.so` (V2.4.0 B-20220428).

### Boot image

`boot.sd` is a U-Boot FIT image, built by an upstream developer. The source is not
in this repository. It was compared with the `boot.sd` that this fork's CI builds
from the SDK:

| Part | Version | Compared with CI's build |
| --- | --- | --- |
| Kernel | `5.10.4-tag-`, `#1 PREEMPT Thu Dec 10 14:28:12 CST 2026` | Not identical. Same size. The embedded configurations differ in two options: this kernel has `CONFIG_LONTIUM_HDMI=m` and no `CONFIG_LOCALVERSION_AUTO`. |
| Ramdisk | BusyBox 1.36.1, e2fsprogs 1.47.0, GNU parted, musl 1.2.4 | Every file is identical. The SDK holds them as binaries in `ramdisk/initramfs/musl_riscv64/`. |
| Device tree | `sg2002_licheervnano_sd` | Same nodes and values. This one also has the symbols and handles that `dtc -@` adds. |

So the ramdisk and the device tree come from the SDK. The kernel has its version,
its compiler and, but for those two options, its configuration. Whether it was
built from unchanged SDK source is not known.

### Kernel modules

Both are marked GPL and built for `5.10.4-tag- preempt mod_unload riscv`. The
source is not in this repository but in the SDK:

- `soph_mipi_rx.ko`: `osdrv/interdrv/v2/cif/`. Confirmed: code, data and
  relocations are identical to those of the module that this fork's CI builds.
  Only the embedded build path, build date and local symbols differ. This one was
  built on 2026-11-17.
- `lontium_hdmi.ko`: `linux_5.10/drivers/misc/lontium_hdmi.c`. Not confirmed by
  a build, because the SDK's own configuration leaves the driver out. The messages
  in the module match the source at SDK commit `8326ce9f` (2026-11-30) and not the
  version before it.

### Video libraries

The source is in `support/sg2002/additional/kvm/` and
`support/sg2002/additional/kvm_mmf/`. The package build compiles both and ships
its own copies, not these. The files here are what `make app` links against.

- `libkvm.so` is identical to the one CI builds.
- `libkvm_mmf.so` is not: CI's was 68,344 bytes. This copy still holds the names of
  camera sensors that CI's build leaves out, so it was not built from the current
  source, or not in the same way.

### Sophgo middleware

The chip vendor's multimedia libraries. All 32 are identical to files in MaixCDK,
in `components/3rd_party/sophgo-middleware/sophgo-middleware/v2/lib/`: `libvpu.so`
as of commit `fdb00052` (2024-10-14), the others as of `8bef6933` (2024-08-08).
CI does not build them, and the package ships the files in this repository. None
of the source is in this repository.

| Libraries | Source |
| --- | --- |
| `libcvi_bin`, `libmisc`, `libosdc`, `libsys`, `libvdec`, `libvpu` | In the SDK, `middleware/v2/modules/`. Build paths in the files show that Sipeed compiled them from a copy of that repository. Which commit is not known. |
| `libcvi_ive`, `libmipi_tx`, `libvenc`, `libini` | In the SDK, `middleware/v2/modules/` and `3rdparty/inih/`. Whether these files were built from it is not known. |
| `libjson-c`, `libtinyalsa` | The open source projects json-c and tinyalsa. The revision, and any changes, are not known. |
| `libaaccomm2`, `libaacdec2`, `libaacenc2`, `libaacsbrdec2`, `libaacsbrenc2`, `libae`, `libaf`, `libawb`, `libcli`, `libcvi_RES1`, `libcvi_VoiceEngine`, `libcvi_audio`, `libcvi_bin_isp`, `libcvi_ispd2`, `libcvi_ssp`, `libcvi_vqe`, `libdnvqe`, `libisp`, `libisp_algo`, `libraw_dump` | None found in the SDK or in MaixCDK. Who built them is not known; paths in `libisp` and `libcvi_bin_isp` point to the vendor, Cvitek. |

### OpenCV

The four files are identical to those in `opencv4_lib_maixcam_musl_4.9.0.tar.xz`
from MaixCDK's release
[v0.0.0](https://github.com/sipeed/MaixCDK/releases/tag/v0.0.0), SHA-256
`c4553fe39212b271724d2bb9394e8944678f846f4e58a578da1db3013cbc3dcf`. The build
information in `libopencv_core` says OpenCV 4.9.0, commit `8c7aaa5-dirty`, built
on 2024-03-28. What the uncommitted changes were is not known. The source is not
in this repository.

### EDID data

256 bytes that describe a monitor named "NanoKVM" to the connected computer. How
the file was made is not recorded.

## What the device loads

Judged from the libraries that the programs in a package built by CI on 2026-12-28
ask for, directly or through each other, only 13 of the 38 libraries are loaded:
`libkvm`, `libkvm_mmf`, `libae`, `libaf`, `libawb`, `libcvi_bin`, `libcvi_bin_isp`,
`libini`, `libisp`, `libisp_algo`, `libsys`, `libvenc` and `libvpu`. None of the 13
loads others at run time with `dlopen`. The other 25, OpenCV included, are shipped
but nothing in the package uses them.
