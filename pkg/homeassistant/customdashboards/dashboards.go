// Package customdashboards opens Home Assistant dashboards as apps, one per slot.
package customdashboards

import (
	"slices"
	"sync"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"

	"github.com/ygelfand/libcountertop/pkg/display/apps"
	"github.com/ygelfand/libcountertop/pkg/display/navigation"
	"github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/display/ui"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/homeassistant/lovelaceview"
	"github.com/ygelfand/libcountertop/pkg/hook"
	"github.com/ygelfand/libcountertop/pkg/runtime/product"
	setting "github.com/ygelfand/libcountertop/pkg/settings"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
	"github.com/ygelfand/libcountertop/pkg/settings/storage"
)

// Lovelace is the home dashboard's feature: its lists of dashboards and views, and its sign-in.
type Lovelace interface {
	Dashboards() []setting.Option
	Views(dashboard string) []setting.Option
	View(name string, path func() string) *lovelaceview.View
}

type Options struct {
	Settings storage.Section[schema.Dashboards]
	Lovelace Lovelace
	Listed   *hook.Hook[struct{}]
	Shell    *shell.Shell
	Apps     *apps.Apps
}

// A Dashboard is one Home Assistant page, open while its app is on screen.
type Dashboard struct {
	slot int
	id   string
	icon string
	page *lovelaceview.View
}

func (*Dashboard) Covers() bool { return true }

func (*Dashboard) Timeout() time.Duration { return shell.AppTimeout }

type Dashboards struct {
	o     Options
	knobs *setting.Controls[schema.Dashboards]

	mu   sync.Mutex
	list [schema.DashboardSlots]*Dashboard
}

func New(o Options) *Dashboards {
	d := &Dashboards{o: o}
	d.knobs = &setting.Controls[schema.Dashboards]{
		Table: d.table(),
		Read:  o.Settings.Read,
		Save: func(s Setting, v string) error {
			if err := setting.Store(o.Settings, s, v); err != nil {
				return err
			}
			d.follow()
			return nil
		},
	}
	d.follow()
	o.Listed.Listen(func(struct{}) { d.knobs.Refresh() })
	o.Shell.Changed.Listen(func(c shell.Change) {
		if gone, ok := c.From.(*Dashboard); ok && c.To != c.From {
			gone.page.Set(false)
		}
	})
	return d
}

func Build(
	p product.Context,
	settings storage.Section[schema.Dashboards],
	lovelace *lovelaceview.Feature,
	sh *shell.Shell,
	launcher *apps.Apps,
) *Dashboards {
	d := New(Options{
		Settings: settings,
		Lovelace: lovelace,
		Listed:   &lovelace.Listed,
		Shell:    sh,
		Apps:     launcher,
	})
	p.Settings.Add(d.Controls())
	return d
}

func (d *Dashboards) Name() string { return "dashboards" }

func (d *Dashboards) Controls() *setting.Controls[schema.Dashboards] { return d.knobs }

func (d *Dashboards) Restore() { d.knobs.Publish() }

func (d *Dashboards) current(slot int) schema.CustomDashboard {
	return d.o.Settings.Read().Slot(slot)
}

// follow puts the saved slots in the Apps screen: an app whose ID or icon changed is put back new.
func (d *Dashboards) follow() {
	saved := d.o.Settings.Read()
	var gone, made []*Dashboard
	d.mu.Lock()
	for slot, have := range d.list {
		want := saved.Slot(slot)
		if have != nil && want.Dashboard != "" && have.id == saved.AppID(slot) &&
			have.icon == want.Glyph() {
			continue
		}
		if have != nil {
			gone = append(gone, have)
			d.list[slot] = nil
		}
		if want.Dashboard != "" {
			d.list[slot] = d.build(slot, saved.AppID(slot), want.Glyph())
			made = append(made, d.list[slot])
		}
	}
	d.mu.Unlock()

	for _, b := range gone {
		d.o.Apps.Remove(b.id)
		if slices.Contains(d.o.Shell.Views(), shell.View(b)) {
			d.o.Shell.Remove(b)
		}
		b.page.Set(false)
	}
	for _, b := range made {
		d.o.Apps.Add(d.app(b))
	}
	if len(gone) > 0 || len(made) > 0 {
		d.o.Shell.Redraw()
	}
}

func (d *Dashboards) build(slot int, id, icon string) *Dashboard {
	return &Dashboard{
		slot: slot,
		id:   id,
		icon: icon,
		page: d.o.Lovelace.View("custom-"+id, func() string { return d.current(slot).Path() }),
	}
}

func (d *Dashboards) app(b *Dashboard) apps.App {
	return apps.App{
		ID:      b.id,
		Section: apps.SectionHome,
		Name: func() string {
			c := d.current(b.slot)
			if c.Name == "" {
				return c.Dashboard
			}
			return c.Name
		},
		Icon: b.icon,
		Open: func() { d.o.Shell.Push(b) },
	}
}

func (d *Dashboards) Screens(look *widgets.UI) func(shell.View) *navigation.Screen {
	return func(v shell.View) *navigation.Screen {
		b, ok := v.(*Dashboard)
		if !ok {
			return nil
		}
		return &navigation.Screen{
			View:  v,
			Clear: true,
			Fixed: true,
			Build: func(w *gogui.Window) gogui.View {
				b.page.Set(true)
				vw, vh := w.WindowSize()
				whole := ui.Rect{W: vw, H: vh}
				return gogui.Column(gogui.ContainerCfg{
					ID:      "dashboard-" + b.id,
					Sizing:  gogui.FillFill,
					Padding: gogui.NoPadding,
					Content: []gogui.View{
						widgets.Placed(whole, b.page.Draw(whole)),
						widgets.LeaveCorner(
							look.Presses.Pressable,
							"dashboard-"+b.id+"-close",
							widgets.CornerFloating,
							1,
							func() { d.o.Shell.Remove(b) },
						),
					},
				})
			},
		}
	}
}
