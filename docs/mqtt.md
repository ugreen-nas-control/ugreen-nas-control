# MQTT

The plugin can publish the status of the NAS to an MQTT broker, for displays and Home Assistant. It is off by default. Switch it on in the MQTT card on the Settings page; a save restarts the publisher. The card shows what the publisher is doing (see [Status](#status)) and tests a connection before you save. The settings are the keys below in `fan.cfg`, which can also be edited by hand, then `ugreen-nas-ctl mqtt-stop` and `mqtt-start`.

The publisher is `ugreen-nas-fan publish` (`backend/internal/mqtt`, a small hand-written MQTT 3.1.1 client, no dependency). It only reads, the way the status page does, and never writes a fan register. It runs apart from the fan daemon, so it also runs where fan control is off. `ugreen-nas-ctl start` and `stop` start and stop it with the daemon; `mqtt-start`, `mqtt-stop` and `mqtt-status` handle it alone. Pid file `/var/run/ugreen-nas-control-mqtt.pid`, log `/var/log/ugreen-nas-control-mqtt.log` (replaced on every start).

## Settings

In `/boot/config/plugins/ugreen-nas-control/fan.cfg`. The keys work in a v1 and a v2 file; the plugin never rewrites the file on its own.

| Key                       | Meaning                                                                                                                                                |
| ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `mqtt_enabled`            | `1` to run the publisher                                                                                                                               |
| `mqtt_host`               | broker (required): a host name, an IPv4 or an IPv6 address (no brackets)                                                                               |
| `mqtt_port`               | default 1883, 8883 with TLS                                                                                                                            |
| `mqtt_tls`                | `1` for TLS (1.2 or newer)                                                                                                                             |
| `mqtt_user`, `mqtt_pass`  | login; the password stays in `fan.cfg` on the flash drive, like the other settings; the page never shows it again and takes none with `"`, `\` or `${` |
| `mqtt_name`               | name in the topics, letters, digits, `_` and `-` (default: the host name)                                                                              |
| `mqtt_interval`           | seconds between two states, 2 to 60 (default 5)                                                                                                        |
| `mqtt_control`            | `1` lets a display restart and shut down the NAS (off by default)                                                                                      |
| `mqtt_control_updates`    | `1` lets a display update plugins (off by default)                                                                                                     |
| `mqtt_control_containers` | `1` lets a display update Docker containers that Unraid lists as having a new image (off by default)                                                   |

## Status

The publisher keeps its connection state in `/var/run/ugreen-nas-control-mqtt.status` (JSON: `state` `connecting`, `connected` or `failed`, with `reason` while it keeps retrying). The file exists while the publisher runs. The Settings card and `ugreen-nas-ctl diag` read it:

| Shown         | Meaning                                                                                                     |
| ------------- | ----------------------------------------------------------------------------------------------------------- |
| Stopped       | the publisher does not run (switched off, or it ended; the log says why)                                    |
| Connecting    | started, no answer from the broker yet                                                                      |
| Connected     | the broker accepted the connection                                                                          |
| Not connected | the broker cannot be reached or refuses the connection; the card names the reason and the publisher retries |

The card refreshes this every 10 s while it is open. A publisher without the file (older) shows only "running".

**Test connection** (`ugreen-nas-fan mqtt-test`, settings as JSON on stdin) connects once with the values in the form, saved or not, and hangs up. It has its own client identifier, so a running publisher keeps its session. An empty password uses the saved one while broker and user are the saved ones; the saved password is never sent to another broker. It takes up to 20 s.

The three `mqtt_control*` switches ask for a confirmation when you switch them on: whoever can publish to the `cmd` topic of the broker can then act on the NAS.

## Topics

Below `ugreen-nas/<name>/`, payloads are JSON:

| Topic           | Direction | Content                                                                                                                                                                                                                                                                                                                            |
| --------------- | --------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `state`         | out       | model, Unraid version, uptime, mode, temperatures (always °C, whatever unit the pages show), fans, bays, NVMe, network rates with each port's IPv4 address, the load of the system (`system`, see below), free space of the array (and each data disk) and the pools, a running parity check, alarms (retained, only when changed) |
| `notifications` | out       | Unraid's unread notifications, newest first, at most 20 (retained)                                                                                                                                                                                                                                                                 |
| `updates`       | out       | updates Unraid already knows of: plugins, containers, Unraid OS (retained, checked once a minute)                                                                                                                                                                                                                                  |
| `availability`  | out       | `online` / `offline` (last will, retained)                                                                                                                                                                                                                                                                                         |
| `cmd`           | in        | commands; subscribed only when `mqtt_control`, `mqtt_control_updates` or `mqtt_control_containers` is on                                                                                                                                                                                                                           |
| `cmd_result`    | out       | the answer to each command, then its progress                                                                                                                                                                                                                                                                                      |

`system` in `state` holds what `top`, `uptime` and `free` show: `cpu_pct` (all logical CPUs together, in %), `cores` (one entry per logical CPU in order: `pct` and `mhz`, its current frequency), `cpu_mhz` (mean of the cores' frequencies), `load` (1, 5 and 15 minutes), `mem` and `swap` (`total`, `available`, `used` in bytes and `used_pct`; `used` is total minus `MemAvailable`, so reclaimable cache counts as free; `swap` is `null` without swap). A utilisation compares two states, so `cpu_pct` and every `pct` are `null` in the first state after the publisher starts; a frequency is `null` where the kernel reports none (a virtual machine).

A worked Home Assistant setup, with sensors for these fields and a dashboard, is in [Home Assistant](home-assistant.md).

`updates` reads what Unraid wrote itself: the fresh `.plg` copies in `/tmp/plugins`, the container status in `/var/lib/docker/unraid-update-status.json` and the OS check in `/tmp/unraidcheck/result.json`. It checks and downloads nothing.

Alarms carry a `code` (`cpu_hot`, `cpu_unreadable`, `disk_hot`, `nvme_hot`, `fan_stalled`) for a display to translate. They use the limits the fan daemon uses, so they also show while the daemon is not running.

## Connection

MQTT 3.1.1, clean session, keep-alive 30 s, reconnect after 1 s up to every 60 s. Commands are subscribed at QoS 1.

- TLS (1.2 or newer) checks the broker certificate and its host name against the CA certificates of the NAS. A certificate from a private or self-signed CA is refused with `x509: certificate signed by unknown authority`, a host name the certificate does not name with `certificate is valid for ..., not ...`; there is no setting for another CA or to skip the check, so connect by a name the certificate carries.
- A refused connection is logged with the broker's reason (protocol version, client identifier, server unavailable, user name or password, not authorized).
- A subscription the broker refuses (SUBACK failure, for example by its access rules) is logged; commands then never arrive.
- Client ID, user name and will topic must be valid UTF-8 without NUL, each string at most 65535 bytes; otherwise the plugin logs the error and does not connect.
- A packet the broker may not send (reserved or client-only types, a second CONNACK, a malformed PUBLISH, a topic with wildcards, QoS 3) closes the connection, and the plugin reconnects. PINGRESP, SUBACK, PUBACK and QoS 1 and 2 PUBLISH are handled.

## Commands

A fixed list, nothing else is run:

| `cmd`      | Needs                     | Runs                                                                                                                                                                                       |
| ---------- | ------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `reboot`   | `mqtt_control`            | `powerdown -r`                                                                                                                                                                             |
| `shutdown` | `mqtt_control`            | `powerdown`                                                                                                                                                                                |
| `update`   | `mqtt_control_updates`    | `plugin update <file>`, `target` `plugin` and `name` from `updates`                                                                                                                        |
| `update`   | `mqtt_control_containers` | `update_container <name>` for each container created from the image, `target` `container` and `name` from `updates`; `target` `containers` (no `name`) updates every container on the list |

```json
{ "cmd": "update", "target": "plugin", "name": "ugreen-nas-control", "ts": 1767000000, "nonce": "a1b2c3" }
```

The first `cmd_result` is `started` or the reason for a refusal. While a command runs, more answers follow: one per step (`step`, `total`, `name`, text `running`, or `failed: ...`) and a last one with `done` set (`done`, or `N of M failed`). A container is found with `docker ps`; the image from `updates` and the one `docker ps` shows are compared with `:latest`, `docker.io/` and `library/` made equal.

A command is refused when:

- `ts` is more than 30 s from the NAS clock, or `nonce` is missing, longer than 64 characters or already used by an accepted command in the last minute (at most 256 are remembered);
- another command was accepted less than 10 s before;
- the previous command has not finished (one program at a time, each ends after 30 minutes at the latest);
- the plugin or container is not on the `updates` list, or no container was created from the image. Unraid itself is refused.

The program starts after `cmd_result` is sent. Give the broker a user that may write `cmd` only where you want it, and keep the broker on your LAN.
