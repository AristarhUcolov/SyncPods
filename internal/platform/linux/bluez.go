//go:build linux

package linux

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/AristarhUcolov/SyncPods/internal/aap"
	"github.com/AristarhUcolov/SyncPods/internal/models"
	"github.com/AristarhUcolov/SyncPods/internal/platform"
)

const (
	bluezService = "org.bluez"
	ifaceAdapter = "org.bluez.Adapter1"
	ifaceDevice  = "org.bluez.Device1"
	ifaceProps   = "org.freedesktop.DBus.Properties"
	ifaceObjMgr  = "org.freedesktop.DBus.ObjectManager"
	busName      = "org.freedesktop.DBus"

	appleCompanyID = 0x004C

	uuidA2DPSink = "0000110b-0000-1000-8000-00805f9b34fb"
	uuidHFP      = "0000111e-0000-1000-8000-00805f9b34fb"
	uuidHSP      = "00001108-0000-1000-8000-00805f9b34fb"

	errNoBluez = "The Bluetooth service (bluetoothd) is not running. Start it with: sudo systemctl enable --now bluetooth"
)

type props = map[string]dbus.Variant

type bzDevice struct {
	props    props
	lastRSSI int
}

// watcher mirrors the BlueZ object tree and turns its changes into
// platform events. It lives on the Run goroutine.
type watcher struct {
	b      *Backend
	ctx    context.Context
	conn   *dbus.Conn
	events chan<- platform.Event

	running  bool // org.bluez has an owner
	adapters map[dbus.ObjectPath]props
	devices  map[dbus.ObjectPath]*bzDevice

	scanOn    dbus.ObjectPath // adapter running our discovery session
	scanRetry time.Time       // no StartDiscovery before this, after a failure
}

func (b *Backend) runBluez(ctx context.Context, events chan<- platform.Event) error {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		b.sendAdapter(ctx, events, platform.Adapter{Error: "D-Bus: " + err.Error()})
		return err
	}
	defer conn.Close()

	rules := [][]dbus.MatchOption{
		{dbus.WithMatchSender(bluezService), dbus.WithMatchInterface(ifaceObjMgr), dbus.WithMatchMember("InterfacesAdded")},
		{dbus.WithMatchSender(bluezService), dbus.WithMatchInterface(ifaceObjMgr), dbus.WithMatchMember("InterfacesRemoved")},
		{dbus.WithMatchSender(bluezService), dbus.WithMatchInterface(ifaceProps), dbus.WithMatchMember("PropertiesChanged"),
			dbus.WithMatchPathNamespace("/org/bluez")},
		{dbus.WithMatchSender(busName), dbus.WithMatchInterface(busName), dbus.WithMatchMember("NameOwnerChanged"),
			dbus.WithMatchArg(0, bluezService)},
	}
	for _, r := range rules {
		if err := conn.AddMatchSignalContext(ctx, r...); err != nil {
			return err
		}
	}
	// Advertisements arrive often (one signal per packet while scanning):
	// a large buffer keeps them in order.
	sigs := make(chan *dbus.Signal, 1024)
	conn.Signal(sigs)
	defer conn.RemoveSignal(sigs)

	b.mu.Lock()
	b.conn = conn
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		b.conn = nil
		b.mu.Unlock()
	}()

	w := &watcher{b: b, ctx: ctx, conn: conn, events: events}
	if err := w.resync(); err != nil {
		return err
	}

	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			// Closing the connection ends our discovery session in BlueZ.
			return nil
		case sig, ok := <-sigs:
			if !ok {
				return errors.New("system bus connection closed")
			}
			w.handle(sig)
		case <-b.scanKick:
			w.applyScan()
		case <-tick.C:
			w.applyScan()
		}
	}
}

// sendAdapter sends an Adapter event when it differs from the last one.
func (b *Backend) sendAdapter(ctx context.Context, events chan<- platform.Event, a platform.Adapter) {
	if b.adapterSet && b.lastAdapter == a {
		return
	}
	b.adapterSet, b.lastAdapter = true, a
	select {
	case events <- a:
	case <-ctx.Done():
	}
}

func (w *watcher) send(ev platform.Event) {
	select {
	case w.events <- ev:
	case <-w.ctx.Done():
	}
}

func (w *watcher) call(path dbus.ObjectPath, method string, args ...any) error {
	ctx, cancel := context.WithTimeout(w.ctx, 5*time.Second)
	defer cancel()
	return w.conn.Object(bluezService, path).CallWithContext(ctx, method, 0, args...).Err
}

// resync reads the whole object tree, e.g. at start or after bluetoothd
// restarted.
func (w *watcher) resync() error {
	w.adapters = map[dbus.ObjectPath]props{}
	w.devices = map[dbus.ObjectPath]*bzDevice{}
	w.scanOn = ""

	ctx, cancel := context.WithTimeout(w.ctx, 10*time.Second)
	defer cancel()
	var has bool
	if err := w.conn.BusObject().CallWithContext(ctx, busName+".NameHasOwner", 0, bluezService).Store(&has); err != nil {
		return err
	}
	w.running = has
	if has {
		var objs map[dbus.ObjectPath]map[string]map[string]dbus.Variant
		err := w.conn.Object(bluezService, "/").CallWithContext(ctx, ifaceObjMgr+".GetManagedObjects", 0).Store(&objs)
		if err != nil {
			return err
		}
		paths := make([]dbus.ObjectPath, 0, len(objs))
		for p := range objs {
			paths = append(paths, p)
		}
		sort.Slice(paths, func(i, j int) bool { return paths[i] < paths[j] })
		for _, p := range paths {
			// Cached advertisement data may be old: wait for fresh packets.
			w.added(p, objs[p], false)
		}
	} else {
		w.b.log.Warn("BlueZ is not running")
	}

	// Devices that disappeared while we were not watching.
	present := map[string]bool{}
	for _, d := range w.devices {
		present[platform.NormalizeAddress(vString(d.props, "Address"))] = true
	}
	for addr, prev := range w.b.sent {
		if !present[addr] {
			w.forget(addr, prev)
		}
	}
	w.updateAdapter()
	w.applyScan()
	return nil
}

func (w *watcher) handle(sig *dbus.Signal) {
	switch sig.Name {
	case ifaceObjMgr + ".InterfacesAdded":
		var path dbus.ObjectPath
		var ifaces map[string]map[string]dbus.Variant
		if dbus.Store(sig.Body, &path, &ifaces) != nil {
			return
		}
		w.added(path, ifaces, true)
		if _, ok := ifaces[ifaceAdapter]; ok {
			w.updateAdapter()
			w.applyScan()
		}

	case ifaceObjMgr + ".InterfacesRemoved":
		var path dbus.ObjectPath
		var names []string
		if dbus.Store(sig.Body, &path, &names) != nil {
			return
		}
		for _, n := range names {
			switch n {
			case ifaceDevice:
				w.removeDevice(path)
			case ifaceAdapter:
				delete(w.adapters, path)
				if w.scanOn == path {
					w.scanOn = ""
				}
				w.updateAdapter()
				w.applyScan()
			}
		}

	case ifaceProps + ".PropertiesChanged":
		var iface string
		var changed map[string]dbus.Variant
		var invalidated []string
		if dbus.Store(sig.Body, &iface, &changed, &invalidated) != nil {
			return
		}
		switch iface {
		case ifaceAdapter:
			if p, ok := w.adapters[sig.Path]; ok {
				merge(p, changed, invalidated)
				w.updateAdapter()
				w.applyScan()
			}
		case ifaceDevice:
			if d, ok := w.devices[sig.Path]; ok {
				merge(d.props, changed, invalidated)
				w.emitDevice(sig.Path, d)
				if _, ok := changed["ManufacturerData"]; ok {
					w.advertise(d)
				}
			}
		}

	case busName + ".NameOwnerChanged":
		var name, oldOwner, newOwner string
		if dbus.Store(sig.Body, &name, &oldOwner, &newOwner) != nil || name != bluezService {
			return
		}
		if newOwner == "" {
			w.b.log.Warn("BlueZ stopped")
			w.running = false
			for path := range w.devices {
				w.removeDevice(path)
			}
			w.adapters = map[dbus.ObjectPath]props{}
			w.scanOn = ""
			w.updateAdapter()
			return
		}
		w.b.log.Info("BlueZ started")
		if err := w.resync(); err != nil {
			w.b.log.Warn("BlueZ resync failed", "err", err)
		}
	}
}

func merge(p props, changed map[string]dbus.Variant, invalidated []string) {
	for k, v := range changed {
		p[k] = v
	}
	for _, k := range invalidated {
		delete(p, k)
	}
}

func (w *watcher) added(path dbus.ObjectPath, ifaces map[string]map[string]dbus.Variant, fresh bool) {
	if p, ok := ifaces[ifaceAdapter]; ok {
		a := props{}
		merge(a, p, nil)
		w.adapters[path] = a
	}
	if p, ok := ifaces[ifaceDevice]; ok {
		d := w.devices[path]
		if d == nil {
			d = &bzDevice{props: props{}, lastRSSI: -100}
			w.devices[path] = d
		}
		merge(d.props, p, nil)
		w.emitDevice(path, d)
		if fresh {
			w.advertise(d)
		}
	}
}

// emitDevice sends a Device event for paired or connected audio devices
// when something changed, and a removal when a device stops qualifying.
func (w *watcher) emitDevice(path dbus.ObjectPath, d *bzDevice) {
	addr := platform.NormalizeAddress(vString(d.props, "Address"))
	if addr == "" {
		return
	}
	if vString(d.props, "AddressType") != "random" {
		w.b.mu.Lock()
		w.b.paths[addr] = path
		w.b.mu.Unlock()
	}
	dev, ok := classify(d.props)
	prev, had := w.b.sent[addr]
	switch {
	case ok && (!had || prev != dev):
		w.b.sent[addr] = dev
		w.send(dev)
	case !ok && had:
		w.forget(addr, prev)
	}
}

func (w *watcher) removeDevice(path dbus.ObjectPath) {
	d, ok := w.devices[path]
	if !ok {
		return
	}
	delete(w.devices, path)
	addr := platform.NormalizeAddress(vString(d.props, "Address"))
	w.b.mu.Lock()
	if w.b.paths[addr] == path {
		delete(w.b.paths, addr)
	}
	w.b.mu.Unlock()
	if prev, had := w.b.sent[addr]; had {
		w.forget(addr, prev)
	}
}

func (w *watcher) forget(addr string, prev platform.Device) {
	delete(w.b.sent, addr)
	prev.Removed, prev.Connected = true, false
	w.send(prev)
}

// classify turns BlueZ device properties into a platform.Device. Only
// paired or connected headphones (and anything that looks like AirPods or
// Beats) are reported.
func classify(p props) (platform.Device, bool) {
	addr := vString(p, "Address")
	paired := vBool(p, "Paired") || vBool(p, "Bonded")
	connected := vBool(p, "Connected")
	if addr == "" || (!paired && !connected) || vString(p, "AddressType") == "random" {
		return platform.Device{}, false
	}
	name := vString(p, "Name")
	if alias := vString(p, "Alias"); alias != "" && (name != "" || !looksLikeAddress(alias)) {
		name = alias
	}
	uuids := vStrings(p, "UUIDs")
	class := vUint32(p, "Class")
	product, appleVendor := appleDID(vString(p, "Modalias"))
	hasAAP := containsFold(uuids, aap.ServiceUUID)
	audio := (class>>8)&0x1F == 0x04 ||
		strings.HasPrefix(vString(p, "Icon"), "audio-") ||
		containsFold(uuids, uuidA2DPSink) || containsFold(uuids, uuidHFP) || containsFold(uuids, uuidHSP)
	apple := models.LooksLikeAppleAudio(name) || hasAAP || (appleVendor && audio)
	if !audio && !apple {
		return platform.Device{}, false
	}
	d := platform.Device{
		Address:   platform.NormalizeAddress(addr),
		Name:      name,
		Connected: connected,
		Paired:    paired,
		Apple:     apple,
		AAP:       hasAAP,
		Audio:     true,
	}
	if appleVendor {
		d.ProductID = product
	}
	return d, true
}

// advertise sends the Apple proximity-pairing data of a device.
func (w *watcher) advertise(d *bzDevice) {
	if v, ok := d.props["RSSI"].Value().(int16); ok {
		d.lastRSSI = int(v)
	}
	md, ok := d.props["ManufacturerData"].Value().(map[uint16]dbus.Variant)
	if !ok {
		return
	}
	data, ok := md[appleCompanyID].Value().([]byte)
	if !ok || !hasProximity(data) {
		return
	}
	addr := vString(d.props, "Address")
	if addr == "" {
		return
	}
	w.send(platform.Advertisement{
		Address: platform.NormalizeAddress(addr),
		RSSI:    d.lastRSSI,
		Data:    append([]byte(nil), data...),
		At:      time.Now(),
	})
}

// pickAdapter returns the first powered adapter, or the first adapter.
func (w *watcher) pickAdapter() dbus.ObjectPath {
	paths := make([]dbus.ObjectPath, 0, len(w.adapters))
	for p := range w.adapters {
		paths = append(paths, p)
	}
	sort.Slice(paths, func(i, j int) bool { return paths[i] < paths[j] })
	for _, p := range paths {
		if vBool(w.adapters[p], "Powered") {
			return p
		}
	}
	if len(paths) > 0 {
		return paths[0]
	}
	return ""
}

func (w *watcher) updateAdapter() {
	path := w.pickAdapter()
	var a platform.Adapter
	switch {
	case !w.running:
		a.Error = errNoBluez
	case path != "":
		p := w.adapters[path]
		a.Present = true
		a.Powered = vBool(p, "Powered")
		a.Name = vString(p, "Alias")
		if a.Name == "" {
			a.Name = vString(p, "Name")
		}
	}
	apple := path != "" && appleDeviceID(vString(w.adapters[path], "Modalias"))
	w.b.mu.Lock()
	w.b.adapter = path
	changed := w.b.appleID != apple
	w.b.appleID = apple
	w.b.mu.Unlock()
	w.b.sendAdapter(w.ctx, w.events, a)
	if changed {
		w.send(platform.CapsChanged{})
	}
}

// applyScan starts or stops our BLE discovery session to match what the
// engine wants. DuplicateData makes BlueZ report every advertisement, so
// battery levels stay live.
func (w *watcher) applyScan() {
	var target dbus.ObjectPath
	if w.running && w.b.scanWanted() {
		if p := w.pickAdapter(); p != "" && vBool(w.adapters[p], "Powered") {
			target = p
		}
	}
	if target == w.scanOn {
		return
	}
	if w.scanOn != "" {
		if vBool(w.adapters[w.scanOn], "Powered") {
			if err := w.call(w.scanOn, ifaceAdapter+".StopDiscovery"); err != nil {
				w.b.log.Debug("StopDiscovery failed", "err", err)
			}
		}
		w.b.log.Info("BLE scanning stopped")
		w.scanOn = ""
	}
	if target == "" || time.Now().Before(w.scanRetry) {
		return
	}
	filter := map[string]dbus.Variant{
		"Transport":     dbus.MakeVariant("le"),
		"DuplicateData": dbus.MakeVariant(true),
	}
	if err := w.call(target, ifaceAdapter+".SetDiscoveryFilter", filter); err != nil {
		w.b.log.Warn("SetDiscoveryFilter failed", "err", err)
	}
	err := w.call(target, ifaceAdapter+".StartDiscovery")
	if err != nil && !dbusErrorIs(err, "org.bluez.Error.InProgress") {
		w.b.log.Warn("BLE scanning failed to start", "err", err)
		w.scanRetry = time.Now().Add(10 * time.Second)
		return
	}
	w.scanOn = target
	w.b.log.Info("BLE scanning started", "adapter", string(target))
}

// Property helpers: a missing property reads as the zero value.

func vString(p props, k string) string {
	s, _ := p[k].Value().(string)
	return s
}

func vBool(p props, k string) bool {
	v, _ := p[k].Value().(bool)
	return v
}

func vUint32(p props, k string) uint32 {
	v, _ := p[k].Value().(uint32)
	return v
}

func vStrings(p props, k string) []string {
	v, _ := p[k].Value().([]string)
	return v
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

// looksLikeAddress reports whether BlueZ's alias is just the address
// ("AA-BB-CC-DD-EE-FF"), which it uses while the name is unknown.
func looksLikeAddress(s string) bool {
	_, err := parseBDAddr(s)
	return err == nil
}
