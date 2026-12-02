# Raspberry Pi BLE Tuning for Polar H10 (with 130 Hz ECG)

When `opendraft` streams both 130 Hz Polar H10 ECG (PMD) and standard HR (`0x2A37`) on a Raspberry Pi, the onboard Bluetooth controller (`hci0`) can drop or delay HR notifications if the BLE connection interval is too slow or 2.4 GHz interference is high.

## 1. Lower the BLE Connection Interval on `hci0`

Currently `hci0` uses `conn_min_interval=24` / `conn_max_interval=40` (30–50 ms). Lowering this to `6`–`12` (7.5–15 ms) gives the H10 more frequent BLE transmission windows for ECG + HR.

### Test live (resets on reboot)

```bash
echo 6  | sudo tee /sys/kernel/debug/bluetooth/hci0/conn_min_interval
echo 12 | sudo tee /sys/kernel/debug/bluetooth/hci0/conn_max_interval
```

Then reconnect the Polar H10 (or restart the `opendraft` container) so the new connection parameters are negotiated, and check `window_count` (target: close to `120` out of `120`):

```bash
curl -s http://localhost:8081/api/state | jq '{window_count, window_seconds, ekg_active}'
```

### Make persistent across reboots

Create a `systemd` oneshot service (e.g. `/etc/systemd/system/ble-conn-interval.service`):

```ini
[Unit]
Description=Tune BlueZ hci0 BLE connection interval for Polar H10 ECG
After=bluetooth.service
Requires=bluetooth.service

[Service]
Type=oneshot
ExecStart=/bin/sh -c 'echo 6 > /sys/kernel/debug/bluetooth/hci0/conn_min_interval && echo 12 > /sys/kernel/debug/bluetooth/hci0/conn_max_interval'

[Install]
WantedBy=multi-user.target
```

Enable it:

```bash
sudo systemctl daemon-reload
sudo systemctl enable --now ble-conn-interval.service
```

## 2. Stop Home Assistant from Sharing `hci0`

Home Assistant is currently running on `host` networking with Bluetooth integration entries enabled, so its passive/active BLE scanning shares `hci0` with `opendraft`.

- If Bluetooth is not needed in Home Assistant: disable the Bluetooth integration in **Home Assistant → Settings → Devices & services → Bluetooth → ⋮ → Disable**.

## 3. Reduce 2.4 GHz Interference

The Pi's onboard Bluetooth radio (`hci0`) shares 2.4 GHz spectrum/antenna paths with 2.4 GHz Wi-Fi and sits close to any USB Zigbee coordinator (`zigbee2mqtt`).

- Connect the Pi via **Ethernet** or **5 GHz Wi-Fi** (avoid 2.4 GHz Wi-Fi).
- Keep any USB Zigbee dongle on a short USB extension cable away from the Pi's onboard BT antenna.
- If drops persist, add a dedicated **USB Bluetooth dongle** on an extension cable closer to the bike/trainer and bind `opendraft` to that adapter (`hci1`).
