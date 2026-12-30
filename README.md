# NanoKVM

> [!NOTE]
> **This is a fork of [sipeed/NanoKVM](https://github.com/sipeed/NanoKVM).** It removes the AI features, cleans up and secures the code, and adds a small set of selected features. See [FORK.md](FORK.md) for everything that differs from upstream and why.

<div align="center">
  <br>
  <img src="https://wiki.sipeed.com/hardware/assets/NanoKVM/introduce/NanoKVM_3.png" alt="NanoKVM" style="margin: 20px 0;">
  <h3>
    <a href="https://wiki.sipeed.com/hardware/en/kvm/NanoKVM/introduction.html">🚀 Quick Start</a>
     |
    <a href="https://cn.dl.sipeed.com/shareURL/KVM/nanoKVM">🛠️ Hardware Details</a>
     |
    <a href="https://github.com/sipeed/NanoKVM/releases/latest">💾 Firmware Releases</a>
  </h3>
  <br>
</div>

## 🌟 What is NanoKVM?

NanoKVM is a series of compact, open-source IP-KVM devices based on the LicheeRV Nano (RISC-V). It lets you remotely access and control computers as if you were sitting in front of them, making it useful for servers, embedded systems, and other headless machines.

## 📦 Product Family

Choose the NanoKVM model that best fits your deployment:

- **NanoKVM-Cube Lite:** A barebones kit for DIY users and bulk deployments.
- **NanoKVM-Cube Full:** A ready-to-use kit with a case, accessories, and a pre-flashed system SD card.
- **NanoKVM-PCIe:** A PCIe-bracket form factor for internal chassis mounting. It draws power from the PCIe slot and supports optional Wi-Fi and PoE.
- **[NanoKVM-Pro](https://github.com/sipeed/NanoKVM-Pro):** A higher-performance version with major upgrades:
  - **Resolution:** Up to **4K@30fps / 2K@60fps**.
  - **Network:** **1Gbps Ethernet + PoE + Wi-Fi 6**, upgraded from 100Mbps Ethernet.
  - **Latency:** Hardware-accelerated encoding reduces latency from 100-150ms to **50-100ms**.

<div align="center">
  <img src="https://cdn.sipeed.com/public/nanokvm-products-v2.jpg" alt="NanoKVM Product Family" width="100%" style="margin: 20px 0;">
</div>

> If you are looking for a USB-based KVM solution, check out [NanoKVM-USB](https://github.com/sipeed/NanoKVM-USB).

## 🛠️ Technical Specifications

| Feature            | NanoKVM-Pro                           | NanoKVM (Cube/PCIe)               | GxxKVM                             | JxxKVM                              |
| ------------------ | ------------------------------------- | --------------------------------- | ---------------------------------- | ----------------------------------- |
| Core               | AX630C 2xA53 1.2G                     | SG2002 1xC906 1.0G                | RV1126 4xA7 1.5G                   | RV1106 1xA7 1.2G                    |
| Memory & Storage   | 1G LPDDR4X + 32G eMMC                 | 256M DDR3 + 32G microSD           | 1G DDR3 + 8G eMMC                  | 256M DDR3 + 16G eMMC                |
| System             | NanoKVM / PiKVM                       | NanoKVM                           | GxxKVM                             | JxxKVM                              |
| Resolution         | 4K@30fps / 2K@60fps                   | 1080P@60fps                       | 4K@30fps / 2K@60fps                | 1080P@60fps                         |
| HDMI Loopout       | 4K loopout                            | —                                 | —                                  | —                                   |
| Video Encoding     | MJPEG / H.264 / H.265                 | MJPEG / H.264                     | MJPEG / H.264                      | MJPEG / H.264                       |
| Audio Transmit     | ✓                                     | —                                 | ✓                                  | —                                   |
| UEFI / BIOS        | ✓                                     | ✓                                 | ✓                                  | ✓                                   |
| Emulated USB Keyboard & Mouse | ✓                          | ✓                                 | ✓                                  | ✓                                   |
| Emulated USB ISO   | ✓                                     | ✓                                 | ✓                                  | ✓                                   |
| IPMI               | ✓                                     | ✓                                 | ✓                                  | —                                   |
| Wake-on-LAN        | ✓                                     | ✓                                 | ✓                                  | ✓                                   |
| Web Terminal       | ✓                                     | ✓                                 | ✓                                  | ✓                                   |
| Serial Terminal    | 2 channels                            | 2 channels                        | —                                  | 1 channel                           |
| Custom Scripts     | ✓                                     | ✓                                 | —                                  | —                                   |
| Storage            | 32G eMMC 300MB/s                      | 32G MicroSD 12MB/s                | 8G eMMC 120MB/s                    | 8G eMMC 60MB/s                      |
| Ethernet           | 1000M                                 | 100M                              | 1000M                              | 100M                                |
| PoE                | Optional                              | Optional                          | —                                  | —                                   |
| Wi-Fi              | Optional Wi-Fi 6                      | Optional Wi-Fi 6                  | —                                  | —                                   |
| ATX Power Control  | ✓                                     | ✓                                 | Extra $15                          | Extra $10                           |
| Display            | 1.47" 320x172 LCD / 0.96" 128x64 OLED | 0.96" 128x64 OLED                 | —                                  | 1.68" 280x240                       |
| More Features      | Sync LED Strip / Smart Assistant      | —                                 | —                                  | —                                   |
| Power Consumption  | 0.6A@5V                               | 0.2A@5V                           | 0.4A@5V                            | 0.2A@5V                             |
| Power Input        | USB-C or PoE                          | USB-C                             | USB-C                              | USB-C                               |
| Dimensions         | 65x65x26mm                            | 40x36x36mm                        | 80x60x17.5mm                       | 60x43x(24~31)mm                     |

## 🔒 SSH

- SSH is off on a new installation. An update leaves it as it was: on if it was on, off if it was off.
- Switch it on in **Settings > Device**. The device refuses while root still has the default password. Change the password of the device owner account first: root gets the same one.
- Log in as `root` with that password, or with a key in `/root/.ssh/authorized_keys`.
- A freshly flashed card has no root password at all until you change the web password. Until then, no password is accepted over SSH or on the serial console.

**If you cannot reach the web UI,** put an empty file named `start_ssh_once` in the top folder of the SD card's first partition (`boot`, readable on any computer) and start the device. SSH then runs until the next restart, even if it is switched off in the settings, and the file is removed. It does not change any password, so change a default password as soon as you are in.

## 🧱 The Computer You Control Is Not Trusted

NanoKVM hangs on the USB port of the computer it controls. If that computer is compromised, it must not get into NanoKVM, and through it into your network.

A new installation offers the computer only a keyboard and a mouse. Switch on more in **Settings > Device** if you need it. An update leaves both switches as they were.

- **Virtual network:** the computer gets an address on this link and can answer connections that NanoKVM opens. It cannot open connections itself: not to the web UI, not to SSH, not to any other port. An administrator can allow it in **Settings > Device > Access over Virtual Network**. The first setup of a new device needs Ethernet or Wi-Fi.
- **Virtual disk:** this shares the data partition of the SD card (`/data`), including the disk images on it. While it is on, the computer can change everything there, and NanoKVM reads a file system that the computer wrote. Nothing in `/data` can be run on NanoKVM. Do not keep anything secret there, and switch the virtual disk off when you do not need it.
- **Image files** can be mounted without the virtual disk. The computer then gets a read-only drive with just that image, until you eject it or NanoKVM restarts.
- `/boot/usb.disk0` can name an image file for the virtual disk. Only files below `/data` are accepted.

This is about the USB connection. A computer on the same network as NanoKVM can reach it there like any other.

## Outbound Connections

On a new installation, the only thing that contacts an outside host by itself is the time service. Everything else waits for a user. This is the full list, for owners who want to firewall the device:

| Purpose | Contacts | When | How to turn it off |
| --- | --- | --- | --- |
| Time (NTP) | `0.pool.ntp.org` to `3.pool.ntp.org`, UDP 123 | Always, from boot. `ntpd` belongs to the base system image, not to this repository. | Name your own time server in `/etc/ntp.conf`. Or run `/etc/init.d/S49ntp stop` and delete that script; HTTPS downloads then fail if the clock is wrong. |
| DNS | The servers from DHCP, the gateway if `/boot/eth.nodhcp` sets a static address, or the servers entered under **Settings > Network > DNS**. Port 53. | When something else in this list needs a name, so also for the time service. | Turn off what needs it. |
| STUN | The server set as `stun`. Contacted by the device and by the browser. | **Off by default.** If on, at the start of each H.264 (WebRTC) video session. | `stun: disable` in `/etc/kvm/server.yaml` |
| TURN | The server set as `turn.turnAddr`. Contacted by the device and by the browser. | **Off by default.** If on, as for STUN. | Leave `turnAddr` empty. |
| Updates | `github.com` and `*.githubusercontent.com`, or your custom update server. HTTPS. | When a user opens **Settings > Check for Updates** or installs an online update. With **Automatic Check** on, also each time that browser opens the console; **off by default**. | Leave Automatic Check off and use offline updates. |
| Image download | The host in the URL | When a user downloads an image from a URL | Do not use it. |
| Tailscale | `pkgs.tailscale.com` to install it, then Tailscale's own servers and your other machines | Only after a user installs or starts it, and from then on at every boot | Stop it under **Settings > Tailscale**. |

On the local network, the device also uses DHCP, answers mDNS (switch under **Settings > Device**), sends Wake-on-LAN packets when asked, and pings its default gateway every few seconds to show the network state. To stop the ping, create the file `/etc/kvm/stop_ping` and reboot.

### Video from another network

H.264 (WebRTC) video works without STUN wherever the browser can reach the device's own address, such as on a LAN or through a VPN. Through NAT it may need a STUN server. To use one, set it in `/etc/kvm/server.yaml` as `host:port`, for example `stun: stun.example.com:3478`, and run `/etc/init.d/S95nanokvm restart`. The video modes H.264 (Direct) and MJPEG never need one.

### Devices set up with other firmware

An update changes neither of these settings, which upstream firmware and earlier versions of this fork wrote on first start:

- **STUN:** `/etc/kvm/server.yaml` usually names `stun.l.google.com:19302`. Change it to `disable` and run `/etc/init.d/S95nanokvm restart`.
- **DNS:** `/boot/resolv.conf` lists public DNS servers, which are used in place of those from DHCP. To use DHCP, switch the mode under **Settings > Network > DNS**.

## 📂 Project Structure

```text
├── kvmapp          # APP update package
│   ├── kvm_new_app # Triggers components for kvm_system updates
│   ├── kvm_system  # Core KVM application
│   ├── server      # Front-end and back-end integration
│   └── system      # Essential system components
├── web             # NanoKVM Front-end (UI)
├── server          # NanoKVM Back-end (Service)
├── support         # Auxiliary modules (Image subsystem, status, updates, OLED, HID, etc.)
├── ...
```

## 💻 Development

Start with the guide that matches the part of NanoKVM you want to work on:

- **System support modules:** Build and update the low-level hardware support components in [support/sg2002/README.md](support/sg2002/README.md).
- **Backend service:** Set up, build, and understand the Go service in [server/README.md](server/README.md).
- **Frontend UI:** Develop, lint, and build the React interface in [web/README.md](web/README.md).
- **Release packaging:** Assemble the `nanokvm_<version>.tar.gz` update package in [scripts/README.md](scripts/README.md).

> Backend compilation and runtime validation require the target toolchain or a NanoKVM device. See the module-specific guides above for the latest development workflow.

### Dev container (optional)

The repository ships a [Dev Container](https://containers.dev) setup (`.devcontainer/`) that layers the frontend toolchain (Node 22, pnpm 11) on top of the release builder image (RISC-V cross toolchain, Go, MaixCDK), so one container covers Go, C support-layer and web development. It is a convenience for IDE users; the `make` targets in the repository root remain the canonical CLI workflow.

- Requirements: Docker plus an editor or CLI with dev container support (e.g. the VS Code "Dev Containers" extension, or `devcontainer up`).
- On creation the container prepares itself automatically: `support/sg2002/build update_lib` (resyncs MaixCDK components with the checkout) and `pnpm install` for the frontend.
- Backend: inside the container, run `./build.sh` from `server/`. On the host, `make app` runs the same script in Docker. Both use the prebuilt libraries in `server/dl_lib/`, enable the BoringCrypto build option, and set the `dl_lib` RPATH.
- Support layer: `cd support/sg2002 && ./build kvm_system` (the MaixCDK virtualenv is part of the container environment).
- Frontend: `cd web && pnpm dev` (VS Code forwards port 3001 automatically; other clients may need to map it themselves); see [web/README.md](web/README.md) for pointing it at a device.
- The base image `ghcr.io/sipeed/nanokvm-builder:latest` is x86-64 only; on Apple Silicon it runs under emulation (works, but C builds are slow). You can also build the image locally first (`make builder-image`) and point the `BASE_IMAGE` build arg at it (e.g. via `build.args` in `devcontainer.json`). On Linux hosts the first container creation also takes a while: the container user is remapped to your uid, which re-chowns its home directory once.
- Hardware-dependent verification still requires a real NanoKVM device; the container covers compiling, linting and mock-mode web development only.

## 🔩 Hardware Platform (NanoKVM Cube/PCIe)

NanoKVM is based on Sipeed [LicheeRV Nano](https://wiki.sipeed.com/hardware/zh/lichee/RV_Nano/1_intro.html). You can find specifications, schematics, and dimensional drawings in the [download station](https://dl.sipeed.com/shareURL/LICHEE/LicheeRV_Nano).

The NanoKVM Cube/PCIe hardware is built from these components:

- **NanoKVM Lite:** LicheeRV Nano plus the HDMI-to-CSI board.
- **NanoKVM Full:** NanoKVM Lite plus the NanoKVM-A/B boards and enclosure.
- **HDMI-to-CSI board:** Converts the HDMI input signal.
- **NanoKVM-A board:** Provides OLED, ATX control output through USB-C, auxiliary power, and physical ATX power/reset buttons.
- **NanoKVM-B board:** Connects NanoKVM-A to the host computer's ATX pins for remote power control.

The NanoKVM image is built with the LicheeRV Nano SDK and MaixCDK. It is intended for NanoKVM hardware and is not a general-purpose KVM software package for other LicheeRV Nano or SG2002 products. If you want to build an HDMI input application on LicheeRV Nano or MaixCam, please contact us for technical support.

> Note: Of the 256MB memory on SG2002, 158MB is currently allocated to the multimedia subsystem for video capture and processing.

- [NanoKVM-A Schematic](https://cn.dl.sipeed.com/fileList/KVM/nanoKVM/HDK/02_Schematic/SCH_RV_Nano_KVM_A_30111.pdf)
- [NanoKVM-B Schematic](https://cn.dl.sipeed.com/fileList/KVM/nanoKVM/HDK/02_Schematic/SCH_RV_Nano_KVM_B_30131.pdf)
- [NanoKVM-PCIe Schematic](https://cn.dl.sipeed.com/fileList/KVM/KVM_PCIE/HDK/01_Schematic/SCH_nanoKVM_PCIE_3105D_2025-12-19.pdf)
- [NanoKVM image](https://github.com/sipeed/NanoKVM/releases/tag/NanoKVM)

<div align="center">
  <img src="https://wiki.sipeed.com/hardware/zh/kvm/assets/NanoKVM/1_intro/NanoKVM_2.jpg" alt="NanoKVM PCB Pinout" width="80%" style="margin: 20px 0;">
</div>

## 🤝 Contributing

We welcome contributions. To get started:

1. Fork the repository.
2. Create a feature branch.
3. Commit your changes.
4. Push to the branch.
5. Open a Pull Request.

Please keep your pull requests small and focused to facilitate easier review and merging.

> 🎁 **Contributors who submit high-quality Pull Requests may receive a NanoKVM Cube, PCIe, or Pro as a token of our appreciation!**

## 🛒 Where to Buy

- [AliExpress (global, except USA and Russia)](https://www.aliexpress.com/item/1005007369816019.html)
- [Taobao](https://item.taobao.com/item.htm?id=811206560480)
- [Preorder for other regions](https://sipeed.com/nanokvm)

## 💬 Community & Support

- [Discord](https://discord.gg/V4sAZ9XWpN)
- QQ group: 703230713
- Email: [support@sipeed.com](mailto:support@sipeed.com)
- [FAQ](https://wiki.sipeed.com/hardware/en/kvm/NanoKVM/faq.html)

## 📜 License

This project is licensed under the GPL-3.0 License. See [LICENSE](LICENSE) for details.
