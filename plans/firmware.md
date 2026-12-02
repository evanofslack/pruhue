# Frame firmware: what it reads and how it behaves

The PhotoPainter uses upstream [ESP32 PhotoFrame](https://github.com/aitjcize/esp32-photoframe)
in URL mode with `https://pruhue.com/api/device/compat/current.png` and the prepared frame's access token.
Assign the frame to its owner and choose the display in PruHue Settings. Press KEY to fetch the picture
or let the firmware's schedule fetch it. Unchanged images return HTTP 304. The picture is decided when it's
fetched: "dark at night" (`auto`) is light from sunrise (about 7 a.m. in December) until lights-on (5 p.m. for 31
Nights, else sunset), dark otherwise.

In December the frame keeps its owner's Prudle: tonight and later December nights are a white tower with the
cause and "Play Prudle to reveal" until tonight's game is over (Prudle off shows them). Two or three fetches a
day cover it, in Boston time:

- ~7:30 a.m.: the new night (it rolls at 4 a.m.), light for `auto`, colors hidden
- 8–9 p.m.: dark for `auto`, with the colors if the owner has played
- optional ~11 p.m.: for a late game; or press KEY after playing

The device API below is implemented by the server and exercised by the emulator.

## Preparing a frame

1. **Identity, on the server.** Either `/admin` → Frames → "Prepare a frame" (downloads
   `frame-<id>.json`), or `docker compose exec prulights pruhue frame new -out frame.json`. Either can
   give it to someone straight away (pick them, or `-for-user NAME`); otherwise whoever scans its code
   signed in gets it, or an admin gives it to someone later from `/admin`. A frame given to someone
   drops its claim code, so the welcome screen on its SD card is only seen until its first sync.
2. **Wi-Fi for device API clients, locally.** `just frame-config -from frame.json -wifi "Home:password" -wifi "Cape:password"
   -out sd`. The networks go only into these files, never to the server.
3. Copy `sd/` onto the frame's SD card (or write `config.json` into NVS when flashing).

`sd/` holds:

| File | What |
|---|---|
| `config.json` | identity + networks (below). Holds the device token: keep it private. |
| `setup.bin.gz` | the welcome screen (white tower, QR code to `/claim?code=`), for a first boot with no network |
| `wifi.bin.gz` | the Wi-Fi setup screen (hotspot QR code, name, password, `192.168.4.1`) |
| `*.png` | previews of the two, for you |

## config.json (version 1)

```json
{
  "version": 1,
  "server": "https://pruhue.com",
  "device_id": 7,
  "token": "…",
  "claim_code": "K7Q-9MX",
  "ap": { "ssid": "prulights-K7Q9", "password": "mxq4ad7tph" },
  "wifi": [{ "ssid": "Home", "password": "…" }, { "ssid": "Cape", "password": "…" }]
}
```

- `token` goes in `Authorization: Bearer` on every `/api/device/v1` call. A 401 means the server
  forgot the frame (an admin removed it): register again (`POST /register`, sending `ap`), then show
  the new welcome screen.
- `ap` is the frame's own setup hotspot. Send it on `POST /register` and `POST /events`
  (`ap_ssid`, `ap_password`) if it ever changes, so the server's Wi-Fi screen matches.
- `wifi` is up to 5 networks. Networks added on the setup page are appended (dropping the oldest).

## Each wake

1. Scan; join the strongest network in `wifi`.
2. If none answer after 3 tries: show the saved `wifi.bin.gz`, open the hotspot (below) for 10
   minutes, then sleep. The screen keeps saying how to set up Wi-Fi without using power; the next
   wake or a button hold tries again.
3. Online: `POST /events` with the queued events, `battery_mv`, `power` and `firmware`. The answer is
   the state: `bundle_version`, `next_checkin_s`, `server_time` (set the clock), `settings`.
4. If `bundle_version` changed: `GET /bundle?have=<old>`, download the pictures whose `sha256` it
   doesn't have (`GET` each `url`, check the hash of the unzipped bytes), keep the bundle on flash or
   SD.
5. Show the right picture, redrawing only when it changed:
   - unclaimed: the `setup` item for tonight
   - else the owner's selected display for tonight
   - past the last night: the `stale` item
   - no network and nothing saved: `wifi`

   A frame set to "dark at night" (`settings.theme` `auto`) gets each night's display twice: `theme`
   `dark`, and `theme` `light` with `from` and `until` (sunrise to lights-on). Of the items for a
   night and view, show the one whose window holds the time, else the one without a window. Redraw
   when the window opens or closes: wake at `from` and `until` as well as at the 4am rollover.
6. Sleep `next_checkin_s`, or until the 4am rollover (or a light picture's `from`/`until`),
   whichever is first.

"Tonight" rolls over at 04:00 America/New_York.

## The button

KEY checks in immediately and shows the owner's selected display. Wi-Fi setup is a separate action
in the device emulator. The upstream PhotoFrame firmware handles its own setup and networking.

## Setup hotspot

- WPA2 network `ap.ssid` / `ap.password`. The Wi-Fi screen's QR code is
  `WIFI:T:WPA;S:<ssid>;P:<password>;;`, which phone cameras join directly.
- Captive-portal DNS answers every name with `192.168.4.1`, so phones pop the page open. Typing
  `http://192.168.4.1` works too.
- The page lists nearby networks, takes a password, adds the network to `wifi`, then tries it. On
  success it says "Connected — the frame is updating" and closes the hotspot. The frame syncs, and if
  it's unclaimed it shows the welcome screen: step 2, scan to connect your phone.
- The phone can't make a passkey while on the hotspot (no internet), which is why Wi-Fi and the
  account are two steps.
