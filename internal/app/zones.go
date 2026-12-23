package app

import (
	"math"
	"sort"

	tea "charm.land/bubbletea/v2"

	"tickr/internal/ui"
)

// zoneAt returns the top-most zone under (x, y). Later zones are on top.
func zoneAt(zs []ui.Zone, x, y int) *ui.Zone {
	for i := len(zs) - 1; i >= 0; i-- {
		if zs[i].Contains(x, y) {
			return &zs[i]
		}
	}
	return nil
}

func zoneByID(zs []ui.Zone, id string) *ui.Zone {
	if id == "" {
		return nil
	}
	for i := range zs {
		if zs[i].ID == id {
			return &zs[i]
		}
	}
	return nil
}

// focusRing is the focusable zones in reading order.
func focusRing(zs []ui.Zone) []ui.Zone {
	var out []ui.Zone
	seen := map[string]bool{}
	for _, z := range zs {
		if z.Focusable && z.ID != "" && !seen[z.ID] && z.Click != nil {
			seen[z.ID] = true
			out = append(out, z)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Y != out[j].Y {
			return out[i].Y < out[j].Y
		}
		return out[i].X < out[j].X
	})
	return out
}

// nextInRing moves focus by d (Tab / Shift+Tab).
func nextInRing(zs []ui.Zone, cur string, d int) string {
	ring := focusRing(zs)
	if len(ring) == 0 {
		return ""
	}
	idx := -1
	for i, z := range ring {
		if z.ID == cur {
			idx = i
		}
	}
	if idx < 0 {
		if d > 0 {
			return ring[0].ID
		}
		return ring[len(ring)-1].ID
	}
	return ring[((idx+d)%len(ring)+len(ring))%len(ring)].ID
}

// moveSpatial moves focus to the closest zone in a direction.
func moveSpatial(zs []ui.Zone, cur string, dx, dy int) string {
	ring := focusRing(zs)
	if len(ring) == 0 {
		return ""
	}
	from := zoneByID(ring, cur)
	if from == nil {
		return ring[0].ID
	}
	cx, cy := float64(from.X)+float64(from.W)/2, float64(from.Y)+float64(from.H)/2
	best, bestScore := "", math.MaxFloat64
	for _, z := range ring {
		if z.ID == cur {
			continue
		}
		zx, zy := float64(z.X)+float64(z.W)/2, float64(z.Y)+float64(z.H)/2
		ddx, ddy := zx-cx, zy-cy
		var along, across float64
		switch {
		case dx > 0:
			along, across = ddx, ddy
		case dx < 0:
			along, across = -ddx, ddy
		case dy > 0:
			along, across = ddy, ddx
		default:
			along, across = -ddy, ddx
		}
		if along <= 0.5 {
			continue
		}
		// rows are much closer than columns, so weigh sideways drift more for
		// left/right moves
		w := 2.0
		if dx != 0 {
			w = 6
		}
		score := along + w*math.Abs(across)
		if score < bestScore {
			best, bestScore = z.ID, score
		}
	}
	if best == "" {
		return cur
	}
	return best
}

func (m *Model) handleClick(msg tea.MouseClickMsg) tea.Cmd {
	if msg.Button != tea.MouseLeft {
		return nil
	}
	now := m.now()
	if m.timer.Flashing(now) {
		m.timer.StopFlash()
		// The click only stops the flash, unless a dialog or the system
		// warning is open: its buttons must work at once.
		if m.dialog == nil && !m.sys.Warning(now) {
			return nil
		}
	}
	double := now.Sub(m.lastClick) < 400*1e6 && m.lastClickX == msg.X && m.lastClickY == msg.Y
	m.lastClick, m.lastClickX, m.lastClickY = now, msg.X, msg.Y
	z := zoneAt(m.zones, msg.X, msg.Y)
	if z == nil {
		if m.customizing && m.cust.PopupOpen() && m.dialog == nil {
			m.cust.Escape()
			return nil
		}
		if double && m.zen && m.dialog == nil {
			m.zen = false
		}
		return nil
	}
	if double && m.zen && m.dialog == nil && !z.Focusable {
		m.zen = false
		return nil
	}
	if z.Click != nil {
		return z.Click()
	}
	return nil
}

func (m *Model) handleWheel(msg tea.MouseWheelMsg) tea.Cmd {
	z := zoneAt(m.zones, msg.X, msg.Y)
	up := msg.Button == tea.MouseWheelUp
	down := msg.Button == tea.MouseWheelDown
	if z != nil {
		if up && z.Inc != nil {
			return z.Inc()
		}
		if down && z.Dec != nil {
			return z.Dec()
		}
	}
	if m.help {
		if up {
			m.helpScroll = max(0, m.helpScroll-2)
		} else if down {
			m.helpScroll += 2
		}
		return nil
	}
	if m.customizing && m.dialog == nil {
		if up {
			return m.cust.Move(-1)
		}
		if down {
			return m.cust.Move(1)
		}
	}
	return nil
}

func (m *Model) handleMotion(msg tea.MouseMotionMsg) bool {
	id := ""
	if z := zoneAt(m.zones, msg.X, msg.Y); z != nil {
		id = z.ID
	}
	if id != m.hover {
		m.hover = id
		return true
	}
	return false
}
