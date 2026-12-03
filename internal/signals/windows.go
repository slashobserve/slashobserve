package signals

// windowRead is one window of a source that reads each window apart, by service, and whether the source cut its list of services there.
type windowRead struct {
	services  map[string]Window
	truncated bool
}

func newWindowRead() *windowRead { return &windowRead{services: map[string]Window{}} }

func (w *windowRead) has(name string) bool {
	_, ok := w.services[name]
	return ok
}

// pairWindows joins two windows read apart. When a window's list was cut, a service missing from it may have been cut rather than silent,
// so it is left out instead of read as a new service or one that stopped.
func pairWindows(current, previous *windowRead) []ServiceReading {
	readings := newServiceReadings()
	for name, w := range current.services {
		if previous.truncated && !previous.has(name) {
			continue
		}
		readings.get(name).Current = w
	}
	for name, w := range previous.services {
		if current.truncated && !current.has(name) {
			continue
		}
		readings.get(name).Previous = w
	}
	return readings.list()
}
