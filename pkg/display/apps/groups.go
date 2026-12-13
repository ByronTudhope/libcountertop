package apps

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ygelfand/libcountertop/pkg/display/icons"
	"github.com/ygelfand/libcountertop/pkg/display/theme"
	"github.com/ygelfand/libcountertop/pkg/say"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

// Section is a group of apps on the Apps screen, by its ID.
type Section string

// The built-in sections, the ones the screen starts with.
const (
	SectionHome     Section = "home"
	SectionEveryday Section = "everyday"
	SectionListen   Section = "listen"
	SectionWatch    Section = "watch"
	// SectionMore holds whatever no other section claims.
	SectionMore Section = "more"
)

// Sections are the built-in sections, in the order the screen starts with.
var Sections = []Section{
	SectionHome, SectionEveryday, SectionListen, SectionWatch, SectionMore,
}

const (
	groupsMost = 20
	nameMost   = 40
)

var builtin = map[string]Section{
	schema.AppLights:     SectionHome,
	schema.AppSwitches:   SectionHome,
	schema.AppThermostat: SectionHome,
	schema.AppCameras:    SectionHome,
	schema.AppDoorbell:   SectionHome,
	schema.AppHomeAlarm:  SectionHome,

	schema.AppAlarms:   SectionEveryday,
	schema.AppTimers:   SectionEveryday,
	schema.AppCalendar: SectionEveryday,
	schema.AppShopping: SectionEveryday,
	schema.AppRecipes:  SectionEveryday,
	schema.AppRadar:    SectionEveryday,

	schema.AppPlayer: SectionListen,
	schema.AppMusic:  SectionListen,
	schema.AppRadio:  SectionListen,

	schema.AppTV:       SectionWatch,
	schema.AppYouTube:  SectionWatch,
	schema.AppPlex:     SectionWatch,
	schema.AppJellyfin: SectionWatch,
	schema.AppTwitch:   SectionWatch,
	schema.AppPhotos:   SectionWatch,
}

// SectionOf is the built-in section an app belongs to.
func SectionOf(app App) Section {
	if slices.Contains(Sections, app.Section) {
		return app.Section
	}
	if g, ok := builtin[app.ID]; ok {
		return g
	}
	return SectionMore
}

// groups are the sections the screen shows now, in order.
func groups(c schema.Apps) []schema.AppGroup {
	if len(c.Groups) > 0 {
		return c.Groups
	}
	out := make([]schema.AppGroup, len(Sections))
	for i, s := range Sections {
		out[i] = schema.AppGroup{ID: string(s)}
	}
	return out
}

func has(gs []schema.AppGroup, id Section) bool {
	return slices.ContainsFunc(gs, func(g schema.AppGroup) bool { return g.ID == string(id) })
}

// placeIn is where an app sits among gs: where it was moved, else its built-in section,
// else More, else the last section, so no app ever goes missing.
func placeIn(gs []schema.AppGroup, moved map[string]string, app App) Section {
	for _, try := range []Section{Section(moved[app.ID]), SectionOf(app), SectionMore} {
		if try != "" && has(gs, try) {
			return try
		}
	}
	return Section(gs[len(gs)-1].ID)
}

// catalogued is whether a section has a name of its own in the catalog: the built-in ones,
// and ones that used to be, so a list saved with them still reads.
func catalogued(id string) bool { return !say.Missing("apps.section." + id) }

// label is a section's name: the one given it, else its catalog one.
func label(g schema.AppGroup) string {
	if g.Name != "" {
		return g.Name
	}
	if catalogued(g.ID) {
		return say.T("apps.section." + g.ID)
	}
	return g.ID
}

// tint is a section's colour: a built-in one keeps its own, others take the theme's in turn.
func tint(pal theme.Theme, id Section, at int) theme.Color {
	switch id {
	case SectionHome:
		return pal.Accent
	case SectionEveryday:
		return pal.Warning
	case SectionListen:
		return pal.Accent2
	case SectionWatch:
		return pal.Danger
	case SectionMore:
		return pal.Muted
	}
	cycle := []theme.Color{pal.Accent, pal.Accent2, pal.Success, pal.Warning, pal.Danger}
	return cycle[at%len(cycle)]
}

// grouped splits the app list into its sections, each in app order; empty ones are left out.
func grouped(list []App, gs []schema.AppGroup, sectionOf func(App) Section) [][]App {
	var out [][]App
	for _, g := range gs {
		var in []App
		for _, app := range list {
			if sectionOf(app) == Section(g.ID) {
				in = append(in, app)
			}
		}
		if len(in) > 0 {
			out = append(out, in)
		}
	}
	return out
}

// moveWithin moves an app inside its section and keeps the one app order the settings hold.
func moveWithin(list []App, group []App, from, to int, sectionOf func(App) Section) []string {
	if from == to || from < 0 || to < 0 || from >= len(group) || to >= len(group) {
		return nil
	}
	moved := group[from]
	in := slices.Insert(slices.Delete(slices.Clone(group), from, from+1), to, moved)
	next := 0
	order := make([]string, len(list))
	for n, app := range list {
		if sectionOf(app) == sectionOf(moved) {
			app = in[next]
			next++
		}
		order[n] = app.ID
	}
	return order
}

// fitGroups checks an edited list of sections: names trimmed, new ones given IDs, at
// least one kept. The built-in list, unrenamed, comes back as nil: the default.
func fitGroups(ids, names []string) ([]schema.AppGroup, error) {
	if len(ids) != len(names) {
		return nil, fmt.Errorf("apps: %d section IDs for %d names", len(ids), len(names))
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("apps: keep at least one section")
	}
	if len(ids) > groupsMost {
		return nil, fmt.Errorf("apps: at most %d sections", groupsMost)
	}
	taken := map[string]bool{}
	for _, id := range ids {
		if id != "" {
			if taken[id] {
				return nil, fmt.Errorf("apps: section %q is listed twice", id)
			}
			taken[id] = true
		}
	}
	out := make([]schema.AppGroup, len(ids))
	next := 1
	for i, id := range ids {
		name := strings.TrimSpace(names[i])
		if r := []rune(name); len(r) > nameMost {
			name = string(r[:nameMost])
		}
		if id == "" {
			if name == "" {
				return nil, fmt.Errorf("apps: a new section needs a name")
			}
			for taken["group"+strconv.Itoa(next)] {
				next++
			}
			id = "group" + strconv.Itoa(next)
			taken[id] = true
		}
		if name == "" && !catalogued(id) {
			return nil, fmt.Errorf("apps: section %q needs a name", id)
		}
		out[i] = schema.AppGroup{ID: id, Name: name}
	}
	if slices.EqualFunc(out, Sections, func(g schema.AppGroup, s Section) bool {
		return g.ID == string(s) && g.Name == ""
	}) {
		return nil, nil
	}
	return out, nil
}

// sectionOf is where an app sits now.
func (a *Apps) sectionOf(app App) Section {
	c := a.options.Settings.Read()
	return placeIn(groups(c), c.Sections, app)
}

// GroupList is the Apps screen's sections now, for the web page's group editor.
func (a *Apps) GroupList() (ids, names, labels []string) {
	for _, g := range groups(a.options.Settings.Read()) {
		ids = append(ids, g.ID)
		names = append(names, g.Name)
		labels = append(labels, label(g))
	}
	return ids, names, labels
}

// SetGroups replaces the sections. Apps moved into one that is gone go back to their own.
func (a *Apps) SetGroups(ids, names []string) error {
	gs, err := fitGroups(ids, names)
	if err != nil {
		return err
	}
	a.set("groups", func(c *schema.Apps) {
		c.Groups = gs
		kept := groups(*c)
		var moved map[string]string
		for app, to := range c.Sections {
			if has(kept, Section(to)) {
				if moved == nil {
					moved = map[string]string{}
				}
				moved[app] = to
			}
		}
		c.Sections = moved
	})
	return nil
}

// ResetGroups goes back to the built-in sections, unrenamed.
func (a *Apps) ResetGroups() error {
	ids := make([]string, len(Sections))
	for i, sec := range Sections {
		ids[i] = string(sec)
	}
	return a.SetGroups(ids, make([]string, len(ids)))
}

// AppList is every app, in app order, with its usual section, for the web page's preview.
// Each app comes with its icon as the screen draws it: a glyph of IconFont, or an SVG.
func (a *Apps) AppList() (ids, labels, glyphs, svgs, owns []string) {
	for _, app := range a.List() {
		ids = append(ids, app.ID)
		labels = append(labels, app.Label())
		glyph := ""
		if app.SVG == "" {
			glyph = icons.Glyph(icons.Named(app.Icon))
		}
		glyphs = append(glyphs, glyph)
		svgs = append(svgs, app.SVG)
		owns = append(owns, string(SectionOf(app)))
	}
	return ids, labels, glyphs, svgs, owns
}

// IconFont is the font the app glyphs are drawn from, for the web page's previews.
func (a *Apps) IconFont() []byte { return icons.MDI }
