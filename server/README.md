# NanoKVM Server

This is the backend server implementation for NanoKVM.

For detailed documentation, please visit our [Wiki](https://wiki.sipeed.com/nanokvm).

## Structure

```shell
server
├── common       // Common utility components
├── config       // Server configuration
├── dl_lib       // Shared object libraries
├── include      // Header files for shared objects
├── logger       // Logging system
├── middleware   // Server middleware components
├── proto        // API request/response definitions
├── router       // API route handlers
├── service      // Core service implementations
├── utils        // Utility functions
└── main.go
```

## Configuration

The configuration file path is `/etc/kvm/server.yaml`.

```yaml
# Network Settings
proto: https           # Access protocol, `https` or `http`. A new device starts with `https`, an updated one keeps what it has. A file without this line means `http`. See "HTTPS" below
host: ""               # The listening address for the HTTP/HTTPS service. If left empty, all network interfaces will be bound
port:
    http: 80           # The listening port for the HTTP service. Default is `80`
    https: 443         # The listening port for the HTTPS service (effective when HTTPS is enabled). Default is `443`
cert:
    crt: /etc/kvm/server.crt    # The path to the certificate for HTTPS, followed by its chain
    key: /etc/kvm/server.key    # The path to the private key file for HTTPS. It can be the same file


# Logging Configuration
logger:
    level: info     # Global log output level. Evaluated options from highest to lowest detail: `trace`, `debug`, `info`, `warn`, `error`, `fatal`, `panic`. Default is `info`
    file: stdout    # Log output destination. `stdout` outputs to the standard console. A file path directs log output to that file. Default is `stdout`


# Authentication & Security
authentication: enable              # Whether to enable identity verification for HTTP API and Web endpoints. Options are `enable` or `disable`. Default is `enable`. Highly recommended to leave this enabled for internet-facing devices!
jwt:
   secretKey: ""                    # The secret key used to sign and verify JWT Tokens. If left empty, a random key will be generated automatically on startup. Older releases could store that generated key here when the terminal session limit was saved. If you did not set it yourself, empty it
   refreshTokenDuration: 604800     # How long a login lasts, in seconds, even while it is in use. Default is `604800` (7 days). `2678400`, the default that older releases wrote into this file, also means 7 days; for about 31 days, use `2678401`
   idleTimeout: 86400               # Ends a login that was not used for this many seconds. An open console, video stream or terminal counts as use. `0` turns it off. Default is `86400` (24 hours)
security:
   loginLockoutDuration: 300        # How long (in seconds) an address is refused after reaching the failure limit. An IPv6 /64 network counts as one address. `0`, which older releases wrote into this file, means the default of `300`. A negative value turns off this limit and the one per account
   loginMaxFailures: 5              # The number of failed logins in a row allowed per address. An account accepts twice as many from all addresses together, then one attempt at a time with a delay that grows up to 30 seconds. Default is `5`
   frameAncestors: []               # Origins of other pages that may show the web UI in a frame. Default is empty. See "HTTPS" below
   allowedHosts: []                 # Only used with `authentication: disable`: further DNS names that open the device without a login, for example `[kvm.example.com]`. Default is empty. See "Disabled Authentication" below


# Image Download by URL
download:
    allowPrivateNetworks: false   # Whether "Download from a URL" may connect to private addresses, for example a NAS on the same network. That covers 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 100.64.0.0/10 (carrier NAT, Tailscale), 198.18.0.0/15, fc00::/7 and every network the device is connected to. It lets any account with the `library.write` grant send requests to those networks. Loopback and link-local addresses and the addresses of the device itself are always refused. Takes effect after a restart. Default is `false`


# WebRTC Traversal Settings
stun: disable                 # The STUN server (format `host:port`) used for NAT hole-punching to establish P2P streams. Both the device and the browser contact it. Default is `disable`; empty means the same
turn:
    turnAddr: example_addr    # The relay (TURN) server address (format `ip:port`) used as a fallback when P2P connection fails. Leave empty to disable TURN relay
    turnUser: example_user    # The username required for authorization to the TURN server
    turnCred: example_cred    # The credential/password required for authorization to the TURN server
```

## HTTPS

A new device serves the web UI over HTTPS and redirects HTTP to it. A device that is updated keeps its protocol. An
administrator who opens it over plain HTTP is asked once per browser whether to change. The setting is under
**Settings > Network**.

**The certificate.** The device makes a self-signed certificate for the first client and keeps it. It names the hostname,
`<hostname>.local`, `localhost` and the addresses the device has at that moment. Browsers warn about it the first time.

- It is not replaced when the hostname or an address changes. A browser asks again at a new address anyway, and a new
  certificate would make it ask at all the others too. **Renew** makes a new one for the current name and addresses.
- It is valid from 2019 to 2049, because the device has no clock that survives a power cut. The early start also keeps it
  out of a rule on macOS and iOS that refuses newer certificates which are valid for more than 825 days.
- Certificates made by earlier releases stay in use while HTTPS stays on. They name only `localhost`, and on macOS Chrome
  may refuse them without a way to continue. Use another browser once and press **Renew**.

**Your own certificate.** **Upload** takes a certificate with its chain and a key without a passphrase, both in PEM format.
The key has to be RSA with at least 2048 bits, or ECDSA P-256 or P-384. The device stores both in `/etc/kvm/custom.pem`. It
does not renew them. An expired certificate stays in use, and browsers warn about it.

**When a certificate cannot be used** the device logs the reason and uses its own one, so the web UI stays reachable. Files in
`/etc/kvm/server.crt` and `server.key` that the device did not make are renamed to `.bak` before it writes there. If another
program has the HTTPS port, the web UI is served over plain HTTP, and the log says so.

**Scripts and MCP clients** have to use the `https://` address and trust the certificate. Copy `/etc/kvm/server.crt` from the
device, and pass it for example as `curl --cacert server.crt` or `NODE_EXTRA_CA_CERTS=server.crt`.

**Passwords** are sent as they are, so only HTTPS protects them on the network. Earlier releases expected them encrypted with a
key that was the same on every device. A client that still does this gets code `-7` from `POST /api/auth/login` and has to send
the password itself.

**Wi-Fi setup.** On the device's own setup access point, the setup page stays on plain HTTP: a phone without internet access
may offer no way past a certificate warning. The access point is encrypted with the key on the screen. Everything that
needs a login uses HTTPS there too.

**Headers.** Every answer carries a Content-Security-Policy that allows only content from the device, and no other page may
show the web UI in a frame. To allow one, such as a dashboard, list its origin:

```yaml
security:
    frameAncestors: ["https://home.example.com:8123"]
```

Logging in works in such a frame only if both pages belong to the same site, for example `https://kvm.example.com` in a page
of `https://home.example.com`. Browsers keep the session cookie from the frames of other sites, and every IP address is a site
of its own.

The device does not send `Strict-Transport-Security`. That header removes the way past a certificate warning and cannot be
taken back, so it would lock out an owner whose certificate is self-signed or has expired.

## Other Origins and Reverse Proxies

The API answers 403 to a state-changing request (anything but `GET`, `HEAD` and `OPTIONS`) that a browser sent from a
page of another origin. Another port or a sibling host counts as another origin. The WebSockets check `Origin` the same
way. Scripts and API clients are not affected: they send neither `Origin` nor `Sec-Fetch-Site`.

A reverse proxy in front of the device has to pass on the `Host` the browser used, including the port if it is not the
default one. In nginx that is `proxy_set_header Host $http_host;`. The device does not read `X-Forwarded-Proto` or
`X-Forwarded-Host`; it takes the page's scheme from `Origin`, so a proxy that terminates TLS needs no further setting.

If the proxy replaces `Host`, the video, the keyboard and mouse, and the terminal do not connect. Over plain HTTP, login
and every change are refused as well, because browsers send `Sec-Fetch-Site` only over HTTPS. The device logs each
refused request with both values.

## Disabled Authentication

With `authentication: disable`, everyone who can reach the device is its administrator, including root access through the
terminal and scripts. Use it only on a network where that is acceptable, or behind a proxy that does its own login.

A web page can point its own domain at the device's address, and the browser then lets that page use the API. To stop
that, the device skips the login only when the address in the browser is one of these:

- an IP address, or `localhost`
- the hostname, alone, with `.local`, or with a search domain from `/etc/resolv.conf`
- the device's Tailscale name
- a name listed in `security.allowedHosts`

Under any other name the login page appears and the normal accounts apply. The default password is refused there. The
log names the address that caused it. To skip the login, add the name to `security.allowedHosts` and restart the server
with `/etc/init.d/S95nanokvm restart`. A proxy has to pass on the `Host` the browser used. If it replaces it with the
device's IP address, the device cannot tell which name was used and skips the login for all of them.

The API sends no CORS headers in any mode, so a page on another origin cannot read its answers.

## Web Users

NanoKVM uses two device-wide roles:

- `admin`: everything below, plus user management.
- `user`: only what the account is granted.

A grant names an action on one party, and the catalog the server serves to the account editor
carries its group, its risk, and the grants it implies:

| Group | Grants |
| --- | --- |
| console (this session) | `console.view`, `console.control` |
| target machine | `power`, `medium.attach` |
| media library (this device) | `library.read`, `library.write` |
| this device | `terminal`, `device`, `network`, `update` |
| services | `mcp`, `tailscale` |

Implied grants are declared once, in the catalog, and the server resolves them before answering any
request: `console.control` implies `console.view`, both `medium.attach` and `library.write` imply
`library.read`, and every grant whose controls live in the console menu — `power`, `device`,
`network`, `update`, `mcp` and `tailscale` — implies `console.view` too, because no page
outside the console renders them. Consequences worth knowing:

- An account can hold no console access at all. The web app then lands on a page that offers the
  sections the account may use (the media library, the terminal) instead of a console it cannot
  open. `library.read` is all that media access needs, because the other two media grants imply it,
  and only `terminal` and the media grants can stand on their own pages in the first place.
- The media grants split along the trust boundary. `medium.attach` mounts or ejects a medium on the
  target machine and writes into the shared partition the target reads; `library.write` changes what
  the library keeps (uploads, deletes, the files inside an image); `library.read` lists and downloads.
  The file endpoints serve an image and the shared partition through one path, so the route admits
  either grant and each request is checked against the medium type it names. Every `.iso` and
  `.img` on the partition is a library entry, so uploading one through the shared partition, or
  deleting a file or folder that holds one, also needs `library.write`.
- The emulated USB devices are neither media nor network: the virtual disk and the RNDIS adapter
  hand the target machine the raw data partition and a network interface, so both follow `device`.
  The data partition can only be attached while a `device` holder has the virtual disk switched
  on, and the storage page says so when it is off. While it is off, the target has no drive.
  Mounting an image then connects a read-only drive for that image until it is ejected, so
  mounting or replacing one also needs `device`; ejecting does not. Whether the target may open
  connections over that network interface, for example to the web UI or SSH, is for administrators
  only (`POST /api/vm/device/virtual/access`). It may not by default.

Three grants reach further than their names suggest and amount to full device control. The catalog
has two risk levels, and `warn` is reserved for them: the account editor marks those three and
names them before the grants are saved:

- `terminal` is a root shell (the same one SSH gives) and can run saved and autostart scripts.
- `mcp` hands out a device-wide API key that drives the keyboard, mouse and screenshots from
  outside the web session. The key is shared, so a copy keeps working after an account loses this
  grant. Whenever a change takes the grant away (revoked, demoted, disabled or deleted), the account
  editor warns and offers to regenerate the key, checked by default; regenerating disconnects every
  MCP client until it is given the new key, and an administrator who keeps the key accepts that a
  copy stays valid. The API takes the choice as `rotateMcpKey` (a body field on update, a query
  parameter on delete) and never rotates without it.
- `update` installs firmware and application packages. An offline package is checked only against
  the checksum its uploader supplies, so installing one is running code as root.

`device` carries no such mark, although it changes what the device does for everyone and cannot be
narrowed per account. `device` reboots the device, hands the raw data partition or a network
interface to the target machine through the emulated USB devices, and edits the OLED, HDMI, mDNS,
memory, swap and HID settings. The editor describes it that way.

Some actions decide who can reach the device at all, so no grant covers them and only an
administrator can use them: turning HTTPS or SSH on or off, changing the certificate, and every
change to Tailscale (install, update, uninstall, sign in or out, up, down, start, stop, restart). `device`
still shows whether SSH is on, and `tailscale` shows the Tailscale status. The `warn` grants above
can get around this, because they amount to root on the device.

A terminal session belongs to the account that opened it. Other accounts cannot list, attach to,
rename or close it; administrators can. The shells of an account end, attached to a page or not, when
the account is disabled or deleted, loses `terminal`, stops being an administrator, gets a new
password, or logs out in a way that revokes its logins (the default). This separates accounts in the
web app and its API. Every shell still runs as root, so it is no barrier against an account that sets
out to reach another one's processes.

Two grants also change settings that affect everyone watching: `console.view` sets the video mode,
resolution, frame rate and quality, and resets the HDMI capture; `power` manages the Wake-on-LAN
device list. Both are described that way in the editor.

Administrators manage accounts from **Settings > Account**. Account data remains in
`/etc/kvm/pwd`; the server migrates the legacy single-account JSON format in place and writes
the multi-user format atomically with mode `0600`. When it starts, it replaces passwords that early
releases stored in a reversible form by hashes.
Holding the BOOT button for 10 seconds resets the logins: `kvm_system` turns SSH and MCP off and
removes the MCP API key and all web accounts. Turning MCP on again makes a new key, which every
MCP client has to be given. On a model with a screen, `admin` and the Linux root account get a random
password, which the screen shows until the button is pressed again or 10 minutes have passed.
Without a screen, the server creates its default account again, and root has no usable password
until the owner changes the one of that account.
Users must confirm their current password when changing it themselves; administrators can reset
non-owner users from the account manager. Only the device owner can change the device owner's
password, because that password is also synchronized to the Linux root account.

A new or reset device has one account, `admin` with the password `admin`. The first login with it
leads to a password change that cannot be skipped. Until it is done, a session of that account
reaches only `GET /api/auth/account`, `GET` and `POST /api/auth/password` and
`POST /api/auth/logout`. Every other route answers 403 with
`{"code": -10, "msg": "password_change_required", "data": null}`, and `GET /api/auth/account`
reports `mustChangePassword: true`. An account migrated from the single-user format is held to this
only if its password is still `admin`. Passwords an administrator sets for other users are not.

All authenticated sessions are backed by the current account state: every request is authorized
against the account file, so a revoked grant stops working immediately without re-issuing a login.
Disabling, deleting, or resetting the password of a user invalidates that user's HTTP and real-time
connections without affecting other users. Changing the role or the grants of an account keeps its
login valid: the account is told to refresh, and only the long-lived connections whose cached
state depends on what changed are dropped (console, video stream, terminal, AI), so those clients
reconnect under the new grants. An account that loses `console.view` is sent to the landing page
instead of a console it can no longer open. Multiple
users may watch and control the KVM concurrently; input uses the existing cooperative HID
coordinator, so simultaneous input can interleave. A user without `console.control` keeps the
video and the menu for its other grants, but the console rejects keyboard and mouse reports and
the web UI marks the session as view only.
Video mode, quality, resolution, MJPEG frame-detection controls, and resetting the HDMI capture
require only `console.view` and stay shared KVM operations; when several users adjust them
concurrently, the latest change applies device-wide. Enabling or disabling the HDMI capture and
its idle timeout are device settings. `console.control` is input only: keyboard, mouse, paste, and
the input region that maps pointer motion onto the target screen.

The account file stores an explicit grant set: a record written before fine-grained permissions
keeps exactly what the user role used to grant, and the split media grants are translated on load,
so the store never holds a missing set that would fall back to different behavior later. Grants
this build does not know are preserved and ignored, so a downgrade cannot lock the device out.
Creating a regular account without naming a grant set keeps that same meaning, so a script that only
knows about roles gets the account the user role used to create; the account editor seeds a new
regular account with `console.view` only, and an explicitly empty set really is empty.

## Compile & Deploy

Note: The manual steps below require a Linux x86-64 host with Go 1.25 or newer; they are not compatible with ARM, Windows or macOS. With Docker you can skip them entirely and use the containerized flow instead — the root [Makefile](../Makefile) (`make shell`) or the dev container (see "Development" in the root [README](../README.md)) — which works on any host OS. For a release, run `make release-build` at the repository root to link the server against the video libraries that will ship.

1. Install the Toolchain
    1. Download the toolchain from the following link: [Download Link](https://sophon-file.sophon.cn/sophon-prod-s3/drive/23/03/07/16/host-tools.tar.gz).
    2. Extract the file and add the `host-tools/gcc/riscv64-linux-musl-x86_64/bin` directory to your PATH environment variable.
    3. Run `riscv64-unknown-linux-musl-gcc -v`. If there is version information in the output, the installation is successful.

2. Compile the Project
    1. Run `cd server` from the project root directory.
    2. Run `go mod tidy` to install Go dependencies.
    3. (Optional) If you compiled `libkvm.so` yourself, you need to modify its RPATH by `patchelf --add-rpath \$ORIGIN ./dl_lib/libkvm.so`.
    4. Run `CGO_ENABLED=1 GOOS=linux GOARCH=riscv64 CC=riscv64-unknown-linux-musl-gcc CGO_CFLAGS="-mcpu=c906fdv -march=rv64imafdcv0p7xthead -mcmodel=medany -mabi=lp64d" go build` to compile the project.
    5. After compilation, an executable file named `NanoKVM-Server` will be generated.

3. Modify RPATH
    1. Run `sudo apt install patchelf` or `pip install patchelf` to install patchelf.
    2. Run `patchelf --version`. Ensure the version is 0.14 or higher`.
    3. Run `patchelf --add-rpath \$ORIGIN/dl_lib NanoKVM-Server` to modify the RPATH of the executable file.

4. Deploy the Application
    1. File uploads requires SSH. Please enable it in the Web Settings: `Settings > SSH`;
    2. Replace the original file in the NanoKVM `/kvmapp/server/` directory with the newly compiled `NanoKVM-Server`.
    3. Restart the service on NanoKVM by executing `/etc/init.d/S95nanokvm restart`.

## Manually Update

> File uploads requires SSH. Please enable it in the Web Settings: `Settings > SSH`;

1. Download the latest application from [GitHub](https://github.com/jmclaren7/NanoKVM/releases);
2. Unzip the downloaded file and rename the unzipped folder to `kvmapp`;
3. Back up the existing `/kvmapp` directory on your NanoKVM, then replace it with the new `kvmapp` folder;
4. Run `/etc/init.d/S95nanokvm restart` on your NanoKVM to restart the service.
