package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/evanofslack/pruhue/metrics"
	"github.com/evanofslack/pruhue/render"
	"github.com/evanofslack/pruhue/schedule"
	"github.com/evanofslack/pruhue/store"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/httprate"
)

const (
	// bundleNights is how many nights a bundle covers, starting tonight.
	bundleNights = 7
	// lowBatteryMV is when the frame starts drawing its low-battery mark.
	lowBatteryMV = 3500
	// registerRateLimit is new frames per client per minute.
	registerRateLimit = 10
	maxEvents         = 200
	maxDetailLen      = 200
	maxDeviceNameLen  = 40
	// portalURL is the frame's setup page on its own hotspot.
	portalURL = "http://192.168.4.1"
	// Check-in intervals: unclaimed frames wait to be claimed, frames on USB
	// check hourly, and frames on battery once a day, a little after noon.
	unclaimedCheckin = 2 * time.Minute
	usbCheckin       = time.Hour
	dailyCheckinHour = 12
)

var dayViews = []render.View{render.ViewTonight, render.ViewWeek}

const (
	themeDark  = "dark"
	themeAuto  = "auto"
	themeLight = "light"
)

func defaultSettings() DeviceSettings {
	return DeviceSettings{DefaultView: string(render.ViewTonight), Theme: themeAuto, Words: string(render.WordsNone)}
}

func (set DeviceSettings) withDefaults() DeviceSettings {
	def := defaultSettings()
	if set.Theme == "" {
		set.Theme = def.Theme
	}
	if set.Words == "" {
		set.Words = def.Words
	}
	return set
}

func (set DeviceSettings) look(light bool) render.Look {
	return render.Look{Light: light, Scene: render.SceneSkyline, Words: render.Words(set.Words)}
}

func settingsOf(raw []byte) DeviceSettings {
	def := defaultSettings()
	var set DeviceSettings
	if json.Unmarshal(raw, &set) != nil {
		return def
	}
	if set.DefaultView == string(render.ViewMonth) || set.DefaultView == string(render.ViewLog) {
		set.Words = string(render.WordsNone)
	}
	if !slices.Contains(dayViews, render.View(set.DefaultView)) {
		set.DefaultView = def.DefaultView
	}
	if !validFrameTheme(set.Theme) {
		set.Theme = def.Theme
	}
	if !slices.Contains(render.WordsList, render.Words(set.Words)) {
		set.Words = def.Words
	}
	return set
}

func validFrameTheme(theme string) bool {
	return theme == themeLight || theme == themeAuto || theme == themeDark
}

func validSettings(set DeviceSettings) string {
	set = set.withDefaults()
	if !slices.Contains(dayViews, render.View(set.DefaultView)) {
		return "unknown display"
	}
	if !validFrameTheme(set.Theme) {
		return "theme is dark, auto or light"
	}
	if !slices.Contains(render.WordsList, render.Words(set.Words)) {
		return "words is none, color or cause"
	}
	return ""
}

// daylight is when a night's "light" pictures apply, for theme "auto":
// from sunrise until the crown lights up.
func daylight(nights []schedule.Lighting, day schedule.Date) (from, until time.Time) {
	t := day.Time()
	from = t.Add(7 * time.Hour)
	if rise, ok := schedule.Sunrise(t.Year(), t.Month(), t.Day(), schedule.TowerLat, schedule.TowerLon); ok {
		from = rise
	}
	until, _ = schedule.LightsOn(day, schedule.ProgramUnlisted)
	for _, l := range nights {
		if l.Date == day && !l.LightsOn.IsZero() {
			until = l.LightsOn
		}
	}
	return from, until
}

// lightAt is whether the frame draws on paper at a moment.
func (set DeviceSettings) lightAt(now time.Time, nights []schedule.Lighting, tonight schedule.Date) bool {
	switch set.Theme {
	case themeLight:
		return true
	case themeAuto:
		from, until := daylight(nights, tonight)
		return !now.Before(from) && now.Before(until)
	}
	return false
}

// mountDevice adds the frames' api under /api/device. Frames authenticate
// with a bearer token, not a cookie, so there's no origin check.
func (s *Server) mountDevice(r chi.Router) {
	r.Route("/v1", func(r chi.Router) {
		r.With(httprate.Limit(registerRateLimit, time.Minute, httprate.WithKeyFuncs(s.clientKey),
			httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
				writeError(w, http.StatusTooManyRequests, "too many new frames, wait a minute")
			}))).Post("/register", s.registerDevice)
		r.Group(func(r chi.Router) {
			r.Use(s.withDevice)
			r.Get("/state", s.getDeviceState)
			r.Get("/bundle", s.getBundle)
			r.Get("/images/{file}", s.getImage)
			r.Post("/events", s.postEvents)
		})
	})
	r.With(s.withDevice).Get("/compat/current.png", s.getCompatPNG)
}

// mountDevices adds claiming and managing frames, inside mountAccount's group.
func (s *Server) mountDevices(r chi.Router) {
	r.With(httprate.Limit(s.cfg.AuthRateLimit, time.Minute, httprate.WithKeyFuncs(s.clientKey),
		httprate.WithLimitHandler(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusTooManyRequests, "too many tries, wait a minute")
		}))).Get("/devices/claim/{code}", s.getClaimStatus)
	r.Post("/devices/claim", s.requireUser(s.claimDevice))
	r.Get("/me/devices", s.requireUser(s.getMyDevices))
	r.Patch("/me/devices/{id}", s.requireUser(s.patchDevice))
	r.Delete("/me/devices/{id}", s.requireUser(s.unclaimDevice))
	r.Get("/me/devices/{id}/preview.png", s.requireUser(s.getDevicePreview))
}

func (s *Server) mountAdminDevices(r chi.Router) {
	r.Get("/devices", s.getAllDevices)
	r.Post("/devices", s.prepareFrame)
	r.Delete("/devices/{id}", s.deleteDevice)
	r.Put("/devices/{id}/owner", s.assignFrame)
	r.Delete("/devices/{id}/owner", s.releaseFrame)
	r.Put("/devices/{id}/hidden", s.hideFrame)
}

// --- which frame is asking

type deviceKey struct{}

func deviceFrom(ctx context.Context) store.Device {
	d, _ := ctx.Value(deviceKey{}).(store.Device)
	return d
}

// withDevice reads "Authorization: Bearer <token>" (or ?token=, for firmware
// that can only fetch a url) and puts the frame in the context.
func (s *Server) withDevice(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			token = r.URL.Query().Get("token")
		}
		if token == "" {
			writeError(w, http.StatusUnauthorized, "send the frame's token")
			return
		}
		d, err := s.store.DeviceByToken(r.Context(), strings.TrimSpace(token))
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				s.internalError(w, err)
				return
			}
			// the frame should register again
			writeError(w, http.StatusUnauthorized, "unknown frame")
			return
		}
		noteDevice(r.Context(), d.ID)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), deviceKey{}, d)))
	})
}

func (s *Server) claimURL(code string) string {
	return strings.TrimRight(s.cfg.BaseURL, "/") + "/claim?code=" + code
}

func (s *Server) registerDevice(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest
	if r.ContentLength != 0 && !decode(w, r, &req) {
		return
	}
	ssid, pass := truncate(req.APSSID, 32), truncate(req.APPassword, 63)
	d, token, err := s.store.CreateDevice(r.Context(), truncate(req.Firmware, 40), ssid, pass, s.now())
	if err != nil {
		s.internalError(w, err)
		return
	}
	noteDevice(r.Context(), d.ID)
	slog.Info("frame registered", "device", d.ID, "fw", d.Firmware)
	writeJSON(w, http.StatusCreated, RegisterResponse{DeviceID: d.ID, Token: token, ClaimCode: d.ClaimCode, ClaimURL: s.claimURL(d.ClaimCode)})
}

func (s *Server) getDeviceState(w http.ResponseWriter, r *http.Request) {
	d := deviceFrom(r.Context())
	if err := s.store.CheckIn(r.Context(), d.ID, s.now(), 0, "", ""); err != nil {
		s.internalError(w, err)
		return
	}
	s.writeState(w, r, d)
}

func (s *Server) writeState(w http.ResponseWriter, r *http.Request, d store.Device) {
	b, err := s.bundleFor(r, d)
	if err != nil {
		s.internalError(w, err)
		return
	}
	now := s.now()
	set := settingsOf(d.Settings)
	st := DeviceState{Claimed: d.Claimed(), Name: d.Name, BundleVersion: b.Version,
		NextCheckinS: int(nextCheckin(now, d).Seconds()), ServerTime: now.UTC(),
		TZ: schedule.Boston.String(), Tonight: schedule.Tonight(now), Settings: set}
	if !d.Claimed() {
		st.ClaimCode, st.ClaimURL = d.ClaimCode, s.claimURL(d.ClaimCode)
	}
	metrics.DeviceCheckins.Inc()
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, st)
}

// nextCheckin is how long a frame should sleep before checking in again.
func nextCheckin(now time.Time, d store.Device) time.Duration {
	if !d.Claimed() {
		return unclaimedCheckin
	}
	if d.Power == "usb" {
		return usbCheckin
	}
	t := now.In(schedule.Boston)
	next := time.Date(t.Year(), t.Month(), t.Day(), dailyCheckinHour, 5, 0, 0, schedule.Boston)
	if !next.After(t) {
		next = next.AddDate(0, 0, 1)
	}
	return next.Sub(t).Round(time.Second)
}

func (s *Server) getBundle(w http.ResponseWriter, r *http.Request) {
	b, err := s.bundleFor(r, deviceFrom(r.Context()))
	if err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if have := r.URL.Query().Get("have"); have != "" && have == b.Version {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

var imageFileRE = regexp.MustCompile(`^([0-9a-f]{64})\.bin\.gz$`)

// getImage serves a rendered frame. It never changes, so it can be cached
// for good.
func (s *Server) getImage(w http.ResponseWriter, r *http.Request) {
	m := imageFileRE.FindStringSubmatch(chi.URLParam(r, "file"))
	if m == nil {
		writeError(w, http.StatusNotFound, "no such image")
		return
	}
	bin, err := s.store.Image(r.Context(), m[1])
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such image")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Length", strconv.Itoa(len(bin)))
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	w.Header().Set("ETag", `"`+m[1]+`"`)
	w.Write(bin)
}

var eventTypeRE = regexp.MustCompile(`^[a-z_]{1,24}$`)

// postEvents is a frame's check-in: its battery, and what it queued since
// the last one. A "seen" logs the night for the frame's owner, within the
// same window as the web, and keeps any stars or note already given.
func (s *Server) postEvents(w http.ResponseWriter, r *http.Request) {
	d := deviceFrom(r.Context())
	var req EventsRequest
	if !decode(w, r, &req) {
		return
	}
	if len(req.Events) > maxEvents {
		writeError(w, http.StatusRequestEntityTooLarge, "send at most 200 events at a time")
		return
	}
	if req.Power != "" && req.Power != "usb" && req.Power != "battery" {
		writeError(w, http.StatusBadRequest, "power is usb or battery")
		return
	}
	now := s.now()
	tonight := schedule.Tonight(now)
	events := make([]store.DeviceEvent, 0, len(req.Events))
	for _, e := range req.Events {
		if !eventTypeRE.MatchString(e.Type) {
			writeError(w, http.StatusBadRequest, "bad event type")
			return
		}
		if e.At.IsZero() || e.At.After(now) {
			e.At = now // a frame's clock can drift or be unset
		}
		if e.Date == "" {
			e.Date = schedule.Tonight(e.At)
		} else if _, err := schedule.ParseDate(string(e.Date)); err != nil {
			writeError(w, http.StatusBadRequest, "event dates are YYYY-MM-DD")
			return
		}
		events = append(events, store.DeviceEvent{Type: e.Type, At: e.At, Date: e.Date, Detail: truncate(e.Detail, maxDetailLen)})
	}
	if err := s.store.AddEvents(r.Context(), d.ID, events, now); err != nil {
		s.internalError(w, err)
		return
	}
	for _, e := range events {
		if e.Type != "seen" || !d.Claimed() || !canLog(e.Date, tonight) {
			continue
		}
		fresh, err := s.store.MarkSeen(r.Context(), d.UserID, e.Date, now)
		if err != nil {
			s.internalError(w, err)
			return
		}
		if fresh {
			slog.Info("sighting from frame", "user", d.UserID, "device", d.ID, "date", e.Date)
		}
	}
	if err := s.store.CheckIn(r.Context(), d.ID, now, req.BatteryMV, req.Power, truncate(req.Firmware, 40)); err != nil {
		s.internalError(w, err)
		return
	}
	if req.APSSID != "" && req.APPassword != "" && (req.APSSID != d.APSSID || req.APPassword != d.APPassword) {
		if err := s.store.SetHotspot(r.Context(), d.ID, truncate(req.APSSID, 32), truncate(req.APPassword, 63)); err != nil {
			s.internalError(w, err)
			return
		}
	}
	d, err := s.store.DeviceByID(r.Context(), d.ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.writeState(w, r, d)
}

// getCompatPNG is for a first test with the frame's stock firmware, which
// can only fetch one picture from a url: what the frame should show now, in
// the panel's ideal colors (so the firmware's own dithering leaves it alone).
// ?landscape=1 turns it to the panel's 800×480; ?palette=measured previews.
func (s *Server) getCompatPNG(w http.ResponseWriter, r *http.Request) {
	d := deviceFrom(r.Context())
	now := s.now()
	if err := s.store.CheckIn(r.Context(), d.ID, now, 0, "", ""); err != nil {
		s.internalError(w, err)
		return
	}
	tonight := schedule.Tonight(now)
	data, err := s.frameData(r, d, tonight)
	if err != nil {
		s.internalError(w, err)
		return
	}
	set := settingsOf(d.Settings)
	view := render.View(set.DefaultView)
	light := set.lightAt(now, data.Nights, tonight)
	if !d.Claimed() {
		// the welcome screen as the bundle has it: one picture, not by daylight
		view, light = render.ViewSetup, set.Theme == themeLight
	}
	data.Look = set.look(light)
	f, err := render.Render(view, data)
	if err != nil {
		s.internalError(w, err)
		return
	}
	pal := render.Ideal
	if r.URL.Query().Get("palette") == render.Measured.Name {
		pal = render.Measured
	}
	var body []byte
	if r.URL.Query().Get("landscape") == "1" {
		body = f.PanelPNG(pal)
	} else {
		body = f.PNG(pal)
	}
	etag := `"` + f.SHA256()[:24] + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if strings.Contains(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(body)
}

// --- what a frame draws

// frameData gathers the schedule and the owner's sightings for live frame pictures.
func (s *Server) frameData(r *http.Request, d store.Device, tonight schedule.Date) (render.Data, error) {
	// The stale picture can itself show seven nights.
	nights, err := s.lightings(r, tonight, tonight.AddDays(bundleNights+6))
	if err != nil {
		return render.Data{}, err
	}
	data := render.Data{Tonight: tonight, Nights: nights, BaseURL: s.cfg.BaseURL,
		LowBattery: d.Power == "battery" && d.BatteryMV > 0 && d.BatteryMV < lowBatteryMV,
		APSSID:     d.APSSID, APPassword: d.APPassword, PortalURL: portalURL}
	if !d.Claimed() {
		data.ClaimCode, data.ClaimURL = d.ClaimCode, s.claimURL(d.ClaimCode)
		return data, nil
	}
	logged, err := s.store.UserSightings(r.Context(), store.Everyone, d.UserID, tonight, tonight)
	if err != nil {
		return render.Data{}, err
	}
	data.Sightings = map[schedule.Date]render.Sighting{}
	for _, n := range logged {
		data.Sightings[n.Date] = render.Sighting{Seen: true, Rating: n.Rating}
	}
	if err := s.framePrudleHidden(r, d.UserID, tonight, &data); err != nil {
		return render.Data{}, err
	}
	return data, nil
}

// framePrudleHidden keeps December's colors off the owner's frame the way the
// web does: tonight's until their Prudle is over (won, lost or shown), later
// nights' until they're tonight. A hidden night is drawn white, its real
// colors never reach the renderer. Prudle off shows them all.
func (s *Server) framePrudleHidden(r *http.Request, userID int64, tonight schedule.Date, data *render.Data) error {
	if !slices.ContainsFunc(data.Nights, func(l schedule.Lighting) bool { return l.Date >= tonight && prudlePlayable(l) }) {
		return nil
	}
	off, err := s.store.PrudleOff(r.Context(), userID)
	if err != nil || off {
		return err
	}
	over := false
	g, err := s.store.PrudleGame(r.Context(), userID, tonight)
	switch {
	case err == nil:
		over = g.Status != store.PrudlePlaying
	case !errors.Is(err, store.ErrNotFound):
		return err
	}
	nights := slices.Clone(data.Nights)
	for i, l := range nights {
		if !prudlePlayable(l) || l.Date < tonight || (l.Date == tonight && over) {
			continue
		}
		if data.Hidden == nil {
			data.Hidden = map[schedule.Date]bool{}
		}
		data.Hidden[l.Date] = true
		nights[i].Colors = []schedule.ColorKey{schedule.White}
	}
	data.Nights = nights
	return nil
}

// bundles caches built bundles by what went into them, so a frame checking
// in with nothing changed costs a couple of queries and no drawing.
type bundles struct {
	mu    sync.Mutex
	m     map[string]*Bundle
	order []string
}

const bundleCacheSize = 128

func (c *bundles) get(key string) *Bundle {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.m[key]
}

func (c *bundles) put(key string, b *Bundle) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m == nil {
		c.m = map[string]*Bundle{}
	}
	if _, ok := c.m[key]; !ok {
		c.order = append(c.order, key)
	}
	c.m[key] = b
	for len(c.order) > bundleCacheSize {
		delete(c.m, c.order[0])
		c.order = c.order[1:]
	}
}

// bundleFor draws (or finds already drawn) every picture a frame needs for
// the next week. Its version is a hash of the pictures, so it changes
// exactly when one of them would look different.
func (s *Server) bundleFor(r *http.Request, d store.Device) (*Bundle, error) {
	tonight := schedule.Tonight(s.now())
	data, err := s.frameData(r, d, tonight)
	if err != nil {
		return nil, err
	}
	set := settingsOf(d.Settings)
	view := render.View(set.DefaultView)
	in, err := json.Marshal(struct {
		Data     render.Data
		Settings DeviceSettings
		Claimed  bool
	}{data, set, d.Claimed()})
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(in)
	key := hex.EncodeToString(sum[:])
	if b := s.bundles.get(key); b != nil {
		metrics.DeviceBundles.WithLabelValues("cached").Inc()
		return b, nil
	}

	// a picture for a view of a night, in a theme: "" for frames that
	// don't change with the daylight
	b := &Bundle{Tonight: tonight, Items: []BundleItem{}}
	add := func(v render.View, day schedule.Date, stale bool, theme string) error {
		dd := data
		dd.Tonight = day
		dd.Look = set.look(theme == themeLight || (theme == "" && set.Theme == themeLight))
		if stale {
			dd.StaleSince = tonight
		}
		f, err := render.Render(v, dd)
		if err != nil {
			return err
		}
		bin, sha := f.PanelBin(), f.SHA256()
		if err := s.store.SaveImage(r.Context(), sha, bin, s.now()); err != nil {
			return err
		}
		it := BundleItem{Date: day, View: string(v), Stale: stale, SHA256: sha, Size: len(bin),
			URL: "/api/device/v1/images/" + sha + ".bin.gz", Theme: theme}
		if theme == themeLight {
			from, until := daylight(data.Nights, day)
			it.From, it.Until = &from, &until
		}
		b.Items = append(b.Items, it)
		return nil
	}
	// a night's view: twice for "auto" frames, by night and by day
	addNight := func(v render.View, day schedule.Date, stale bool) error {
		if set.Theme != themeAuto {
			return add(v, day, stale, "")
		}
		if err := add(v, day, stale, themeDark); err != nil {
			return err
		}
		if stale {
			return nil
		}
		return add(v, day, stale, themeLight)
	}
	if !d.Claimed() {
		// the welcome screen, a night at a time, until someone claims it
		for i := range bundleNights {
			if err := add(render.ViewSetup, tonight.AddDays(i), false, ""); err != nil {
				return nil, err
			}
		}
	} else {
		for i := range bundleNights {
			if err := addNight(view, tonight.AddDays(i), false); err != nil {
				return nil, err
			}
		}
		if err := addNight(view, tonight.AddDays(bundleNights), true); err != nil {
			return nil, err
		}
	}
	// the Wi-Fi screen, for when no network answers: it has no night
	wifiTheme := ""
	if set.Theme == themeAuto {
		wifiTheme = themeDark
	}
	if err := add(render.ViewWifi, tonight, false, wifiTheme); err != nil {
		return nil, err
	}
	b.Items[len(b.Items)-1].Date = ""
	h := sha256.New()
	for _, it := range b.Items {
		h.Write([]byte(string(it.Date) + " " + it.View + " " + strconv.FormatBool(it.Stale) + " " + it.Theme + " " + it.SHA256 + "\n"))
		if it.From != nil {
			h.Write([]byte(it.From.UTC().Format(time.RFC3339) + " " + it.Until.UTC().Format(time.RFC3339) + "\n"))
		}
	}
	b.Version = hex.EncodeToString(h.Sum(nil))[:16]
	s.bundles.put(key, b)
	metrics.DeviceBundles.WithLabelValues("rendered").Inc()
	return b, nil
}

// --- claiming and managing frames, signed in

func deviceInfoOf(d store.Device) DeviceInfo {
	info := DeviceInfo{ID: d.ID, Name: d.Name, ClaimedAt: d.ClaimedAt, BatteryMV: d.BatteryMV, Power: d.Power,
		Firmware: d.Firmware, Settings: settingsOf(d.Settings)}
	if !d.CheckinAt.IsZero() {
		t := d.CheckinAt
		info.CheckinAt = &t
	}
	return info
}

func cleanDeviceName(name string) (string, bool) {
	name = strings.Join(strings.Fields(name), " ")
	return name, utf8.RuneCountInString(name) <= maxDeviceNameLen
}

func (s *Server) claimDevice(w http.ResponseWriter, r *http.Request) {
	var req ClaimRequest
	if !decode(w, r, &req) {
		return
	}
	name, ok := cleanDeviceName(req.Name)
	if !ok {
		writeError(w, http.StatusBadRequest, "keep the name to 40 characters")
		return
	}
	if name == "" {
		name = "Frame"
	}
	me := userFrom(r.Context())
	d, err := s.store.Claim(r.Context(), req.Code, me.ID, name, s.now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "that code isn't on a frame waiting to be set up")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("frame claimed", "device", d.ID, "user", me.ID)
	s.did(r, AuditFrameClaimed, AuditDetail{Device: d.ID, Frame: d.Name})
	writeJSON(w, http.StatusOK, deviceInfoOf(d))
}

// hiddenFrom is whether a frame an admin hid is out of this person's
// settings. Admins see their own frames always.
func hiddenFrom(d store.Device, u *store.User) bool { return d.Hidden && !u.IsAdmin }

func (s *Server) getMyDevices(w http.ResponseWriter, r *http.Request) {
	me := userFrom(r.Context())
	list, err := s.store.UserDevices(r.Context(), me.ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := []DeviceInfo{}
	for _, d := range list {
		if !hiddenFrom(d, me) {
			out = append(out, deviceInfoOf(d))
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

func idParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "no such frame")
		return 0, false
	}
	return id, true
}

// myDevice is a frame the signed-in user owns and can see.
func (s *Server) myDevice(w http.ResponseWriter, r *http.Request) (store.Device, bool) {
	id, ok := idParam(w, r)
	if !ok {
		return store.Device{}, false
	}
	d, err := s.store.DeviceByID(r.Context(), id)
	me := userFrom(r.Context())
	if errors.Is(err, store.ErrNotFound) || (err == nil && (d.UserID != me.ID || hiddenFrom(d, me))) {
		writeError(w, http.StatusNotFound, "no such frame")
		return store.Device{}, false
	}
	if err != nil {
		s.internalError(w, err)
		return store.Device{}, false
	}
	return d, true
}

func (s *Server) patchDevice(w http.ResponseWriter, r *http.Request) {
	d, ok := s.myDevice(w, r)
	if !ok {
		return
	}
	var req DeviceUpdate
	if !decode(w, r, &req) {
		return
	}
	name, set := d.Name, settingsOf(d.Settings)
	if req.Name != nil {
		n, ok := cleanDeviceName(*req.Name)
		if !ok || n == "" {
			writeError(w, http.StatusBadRequest, "give the frame a name of up to 40 characters")
			return
		}
		name = n
	}
	if req.Settings != nil {
		if msg := validSettings(*req.Settings); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		set = req.Settings.withDefaults()
	}
	raw, _ := json.Marshal(set)
	if err := s.store.UpdateDevice(r.Context(), d.ID, d.UserID, name, raw); err != nil {
		s.internalError(w, err)
		return
	}
	d.Name, d.Settings = name, raw
	writeJSON(w, http.StatusOK, deviceInfoOf(d))
}

// getDevicePreview draws one of the frame's views, as the panel would show
// it, with choices that may not be saved yet: ?view=tonight&light=1
// &words=color. The settings page shows it as you choose.
func (s *Server) getDevicePreview(w http.ResponseWriter, r *http.Request) {
	d, ok := s.myDevice(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	set := settingsOf(d.Settings)
	view := render.View(q.Get("view"))
	if view == "" {
		view = render.View(set.DefaultView)
	}
	if !slices.Contains(dayViews, view) {
		writeError(w, http.StatusBadRequest, "unknown view")
		return
	}
	if v := q.Get("words"); v != "" {
		set.Words = v
	}
	if msg := validSettings(set); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	now := s.now()
	data, err := s.frameData(r, d, schedule.Tonight(now))
	if err != nil {
		s.internalError(w, err)
		return
	}
	light := set.lightAt(now, data.Nights, data.Tonight)
	if q.Has("light") {
		light = q.Get("light") == "1"
	}
	data.Look = set.look(light)
	f, err := render.Render(view, data)
	if err != nil {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Write(f.PNG(render.Measured))
}

// unclaimDevice lets go of a frame. It goes back to its setup screen on its
// next sync, ready for someone to claim it again.
func (s *Server) unclaimDevice(w http.ResponseWriter, r *http.Request) {
	d, ok := s.myDevice(w, r)
	if !ok {
		return
	}
	if err := s.store.Unclaim(r.Context(), d.ID, d.UserID); err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("frame unclaimed", "device", d.ID, "user", d.UserID)
	s.did(r, AuditFrameUnclaimed, AuditDetail{Device: d.ID, Frame: d.Name})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) getAllDevices(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Devices(r.Context())
	if err != nil {
		s.internalError(w, err)
		return
	}
	out := make([]AdminDevice, len(list))
	for i, d := range list {
		out[i] = AdminDevice{DeviceInfo: deviceInfoOf(d), Owner: d.Owner, OwnerID: d.UserID, ClaimCode: d.ClaimCode,
			CreatedAt: d.CreatedAt, Hidden: d.Hidden}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, out)
}

// deleteDevice forgets a frame entirely: its token stops working and it
// has to register again.
func (s *Server) deleteDevice(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	d, err := s.store.DeviceByID(r.Context(), id)
	if err == nil {
		err = s.store.DeleteDevice(r.Context(), id)
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such frame")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("frame deleted", "device", id, "by", userFrom(r.Context()).ID)
	s.didTo(r, AuditFrameDeleted, ownerOf(d), AuditDetail{Device: id, Frame: d.Name})
	w.WriteHeader(http.StatusNoContent)
}

// getClaimStatus says whether a code is on a frame waiting to be claimed.
func (s *Server) getClaimStatus(w http.ResponseWriter, r *http.Request) {
	_, err := s.store.DeviceByClaimCode(r.Context(), chi.URLParam(r, "code"))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.internalError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, ClaimStatus{Waiting: err == nil})
}

// prepareFrame makes a frame's identity before it's flashed, given to
// someone when asked. The token is shown only here.
func (s *Server) prepareFrame(w http.ResponseWriter, r *http.Request) {
	var req PrepareFrame
	if r.ContentLength != 0 && !decode(w, r, &req) {
		return
	}
	var forUser store.User
	if req.ForUserID != nil {
		var err error
		if forUser, err = s.store.UserByID(r.Context(), *req.ForUserID); errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "no such person")
			return
		} else if err != nil {
			s.internalError(w, err)
			return
		}
	}
	cfg, err := s.PrepareFrame(r.Context(), forUser.ID)
	if err != nil {
		s.internalError(w, err)
		return
	}
	s.didTo(r, AuditFramePrepared, forUser, AuditDetail{Device: cfg.DeviceID})
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, cfg)
}

// PrepareFrame makes a new frame's identity, for the admin page and the
// "pruhue frame new" command, and gives it to forUserID unless that's 0.
// The claim code in the config is the one it was made with; a frame given
// to someone no longer needs it.
func (s *Server) PrepareFrame(ctx context.Context, forUserID int64) (FrameConfig, error) {
	now := s.now()
	d, token, err := s.store.CreateDevice(ctx, "", "", "", now)
	if err != nil {
		return FrameConfig{}, err
	}
	if forUserID != 0 {
		if _, err := s.store.AssignDevice(ctx, d.ID, forUserID, now); err != nil {
			return FrameConfig{}, err
		}
	}
	slog.Info("frame prepared", "device", d.ID, "for", forUserID)
	return FrameConfig{Version: 1, Server: strings.TrimRight(s.cfg.BaseURL, "/"), DeviceID: d.ID, Token: token,
		ClaimCode: d.ClaimCode, AP: FrameAP{SSID: d.APSSID, Password: d.APPassword}}, nil
}

// assignFrame gives a frame to someone, whether it was waiting or someone
// else's. It picks up its pictures on its next check-in.
func (s *Server) assignFrame(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var req AssignFrame
	if !decode(w, r, &req) {
		return
	}
	ctx := r.Context()
	to, err := s.store.UserByID(ctx, req.UserID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such person")
		return
	} else if err != nil {
		s.internalError(w, err)
		return
	}
	d, err := s.store.AssignDevice(ctx, id, req.UserID, s.now())
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such frame")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("frame given", "device", id, "user", req.UserID, "by", userFrom(ctx).ID)
	s.didTo(r, AuditFrameGiven, to, AuditDetail{Device: id, Frame: d.Name})
	writeJSON(w, http.StatusOK, deviceInfoOf(d))
}

// hideFrame keeps a frame out of its owner's settings (they can't see,
// change or let go of it) or gives it back to them. The frame itself is
// unchanged. Letting it go clears this.
func (s *Server) hideFrame(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	var req FrameHidden
	if !decode(w, r, &req) {
		return
	}
	d, err := s.store.DeviceByID(r.Context(), id)
	if err == nil {
		err = s.store.SetDeviceHidden(r.Context(), id, req.Hidden)
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no such frame")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("frame hidden", "device", id, "hidden", req.Hidden, "by", userFrom(r.Context()).ID)
	s.didTo(r, AuditFrameHidden, ownerOf(d), AuditDetail{Device: id, Frame: d.Name, Hidden: &req.Hidden})
	w.WriteHeader(http.StatusNoContent)
}

// releaseFrame sends someone's frame back to its setup screen.
func (s *Server) releaseFrame(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	d, err := s.store.DeviceByID(r.Context(), id)
	if err == nil {
		err = s.store.ReleaseDevice(r.Context(), id)
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "no frame with an owner by that id")
		return
	}
	if err != nil {
		s.internalError(w, err)
		return
	}
	slog.Info("frame released", "device", id, "by", userFrom(r.Context()).ID)
	s.didTo(r, AuditFrameReleased, ownerOf(d), AuditDetail{Device: id, Frame: d.Name})
	w.WriteHeader(http.StatusNoContent)
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
