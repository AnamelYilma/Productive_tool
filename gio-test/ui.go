package main

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"todo-calendar/internal/model"
	"todo-calendar/internal/store"
)

const (
	viewHome     = "home"
	viewTasks    = "tasks"
	viewToday    = "today"
	viewCalendar = "calendar"
	viewOverdue  = "overdue"
	viewList     = "list"
	viewSearch   = "search"
	viewSettings = "settings"

	panelToday = "today"
	panelAll   = "all"

	sortManual   = "manual"
	sortDate     = "date"
	sortPriority = "priority"
	sortName     = "name"

	themeLight  = "light"
	themeDark   = "dark"
	themeSystem = "system"
)

type toast struct {
	id     int
	kind   string // "info", "error", or "reminder"
	title  string
	detail string
	undo   func() error
	taskID string    // the task of a reminder
	until  time.Time // zero = stays until closed
}

// prefs is the layout the app remembers between starts.
type prefs struct {
	SidebarHidden bool       `json:"sidebar_hidden"`
	SidebarWidth  int        `json:"sidebar_width"` // 0 = automatic
	ColWidths     [7]float32 `json:"col_widths"`    // 0 = automatic
	Zoom          float32    `json:"zoom"`
	Sort          string     `json:"sort"`
	HideDone      bool       `json:"hide_done"`  // finished tasks are not shown in the calendar
	ShowLater     bool       `json:"show_later"` // Task List and All Tasks also show plans for much later
}

const prefsKey = "gio_ui_prefs"

// addBox is a field for new tasks that also reads dates from what is typed.
type addBox struct {
	ed    widget.Editor
	plain bool // keep the title as typed
}

type ui struct {
	th     *material.Theme
	st     *store.Store
	clock  func() time.Time
	motion bool

	// Work from other goroutines arrives here; wake draws a frame that picks it up.
	async chan func()
	wake  func()
	hwnd  uintptr

	settings   model.Settings
	systemDark bool
	prefs      prefs
	tasks      []model.Task // every task that is not deleted
	lists      []model.List
	stats      model.Stats
	info       model.AppInfo
	today      string

	view, listID  string
	anchor        string // a day in the shown month
	panel         string // side panel on Home; "" = closed
	filter        string // list shown in the All Tasks panel; "" = every task
	fastList      string // list for tasks added in the panel and in calendar days
	showFinished  bool
	addingList    bool
	confirmDelete bool
	expanded      map[string]bool // tasks showing their subtasks
	quickDay      string          // calendar day with an open add field
	renameFocused bool

	dayAdd, panelAdd, pageAdd addBox
	details                   *form // the fields under the page's add box
	panelForm                 *form // the date of a new task in the side panel
	newListEd, renameEd       widget.Editor
	searchEd                  widget.Editor
	searched                  string
	found                     []model.Task
	cloud                     cloudState

	pageList, panelList, sideList, menuList widget.List
	cal                                     calendarState

	form     *form // open task editor
	leaving  *form // the editor on the screen, which stays for a moment after it was closed
	sideOpen bool  // in a narrow window: the sidebar covers the page
	toasts   []*toast
	lastID   int

	menu    string // open menu or date picker
	picking picking
	popped  *popped
	origins map[string]image.Point // where the buttons that open menus are in the window
	metric  unit.Metric

	menuKeys             bool // its address has the keyboard while a menu is open
	menuIndex, menuHover int

	pressAt   image.Point
	pressTime time.Time
	pressed   bool // the mouse was pressed in this frame

	drag     *dragState
	dropped  bool                // Escape ended the drag before the button was released
	orders   map[string][]string // shown order of each list
	ordersAt map[string]int
	shifts   map[string]shift
	rowH     map[string]int
	subs     map[string]*subEditor

	btns      map[string]*widget.Clickable
	zones     map[string]*zone
	frameNo   int
	tweens    map[string]*tween
	tints     map[tintKey]*tint
	glides    map[string]*glide
	wheels    map[event.Tag]*wheel
	monthDir  int               // 1 after going to a later month
	oldBg     color.NRGBA       // of the theme before
	clicked   *widget.Clickable // focused by the mouse, so without a focus ring
	todo      []func()          // what this frame's clicks asked for; run after drawing
	focus     event.Tag
	typing    bool
	focusTask string
	size      image.Point
}

func newUI(st *store.Store, shaper *text.Shaper, clock func() time.Time) *ui {
	th := material.NewTheme()
	th.Shaper, th.Face = shaper, "Segoe UI"
	u := &ui{
		th: th, st: st, clock: clock, view: viewHome, panel: panelToday,
		async: make(chan func(), 16), wake: func() {},
		dayAdd: addBox{ed: line(0)}, panelAdd: addBox{ed: wrapped()}, pageAdd: addBox{ed: wrapped()},
		newListEd: line(80), renameEd: line(80), searchEd: line(0),
		expanded: map[string]bool{}, orders: map[string][]string{}, rowH: map[string]int{}, subs: map[string]*subEditor{},
		btns: map[string]*widget.Clickable{}, zones: map[string]*zone{}, origins: map[string]image.Point{},
		ordersAt: map[string]int{}, shifts: map[string]shift{}, tweens: map[string]*tween{}, tints: map[tintKey]*tint{}, glides: map[string]*glide{}, wheels: map[event.Tag]*wheel{},
	}
	u.loadCloud()
	u.today = clock().Format(isoDate)
	u.anchor = u.today
	if raw, err := st.GetMeta(prefsKey); err == nil && raw != "" {
		_ = json.Unmarshal([]byte(raw), &u.prefs) // an unreadable layout falls back to the default one
	}
	if u.prefs.Zoom < 0.7 || u.prefs.Zoom > 2 {
		u.prefs.Zoom = 1
	}
	if u.prefs.Sort == "" {
		u.prefs.Sort = sortManual
	}
	u.refresh()
	u.goTo(viewHome, "")
	return u
}

// later runs do in the window goroutine.
func (u *ui) later(do func()) {
	u.async <- do
	u.wake()
}

func (u *ui) say(t toast, stay time.Duration) {
	u.lastID++
	t.id = u.lastID
	if stay > 0 {
		t.until = u.clock().Add(stay)
	}
	if len(u.toasts) > 3 {
		u.toasts = u.toasts[1:]
	}
	u.toasts = append(u.toasts, &t)
}

func (u *ui) fail(err error) {
	if err != nil {
		u.say(toast{kind: "error", title: "Something went wrong", detail: err.Error()}, 5500*time.Millisecond)
	}
}

func (u *ui) closeToast(id int) {
	for i, t := range u.toasts {
		if t.id == id {
			u.toasts = append(u.toasts[:i:i], u.toasts[i+1:]...)
			return
		}
	}
}

func (u *ui) refresh() {
	var err error
	if u.settings, err = u.st.GetSettings(); err != nil {
		u.fail(err)
	}
	if tasks, err := u.st.ListAllTasks(); err != nil {
		u.fail(err)
	} else {
		u.tasks = tasks
	}
	if lists, err := u.st.ListLists(); err != nil {
		u.fail(err)
	} else {
		u.lists = lists
	}
	switch u.view {
	case viewToday:
		if u.stats, err = u.st.GetStatsForDay(u.today, u.today); err != nil {
			u.fail(err)
		}
	case viewSearch:
		u.search()
	case viewSettings:
		if u.info.TaskCount, u.info.DirtyCount, err = u.st.Counts(); err != nil {
			u.fail(err)
		}
		u.info.LastSyncAt, _ = u.st.GetMeta("last_sync_at")
	}
	u.applyTheme()
}

func (u *ui) search() {
	u.searched, u.found = u.searchEd.Text(), nil
	if strings.TrimSpace(u.searched) == "" {
		return
	}
	found, err := u.st.SearchTasks(u.searched)
	if err != nil {
		u.fail(err)
	}
	u.found = found
}

func (u *ui) dark() bool {
	return u.settings.Theme == themeDark || u.settings.Theme == themeSystem && u.systemDark
}

func (u *ui) applyTheme() {
	next := light
	if u.dark() {
		next = dark
	}
	if next != pal {
		if u.motion && u.frameNo > 0 {
			u.oldBg = pal.bg
		}
		clear(u.tints)
	}
	pal = next
	u.th.Palette = material.Palette{Fg: pal.text, Bg: pal.bg, ContrastBg: pal.accent, ContrastFg: pal.accentInk}
}

func (u *ui) savePrefs() {
	raw, err := json.Marshal(u.prefs)
	if err == nil {
		err = u.st.SetMeta(prefsKey, string(raw))
	}
	u.fail(err)
}

func (u *ui) saveSettings(change func(*model.Settings)) {
	s := u.settings
	change(&s)
	_, err := u.st.SaveSettings(s)
	u.fail(err)
}

func (u *ui) task(id string) *model.Task {
	for i := range u.tasks {
		if u.tasks[i].ID == id {
			return &u.tasks[i]
		}
	}
	return nil
}

func (u *ui) listByID(id string) *model.List {
	for i := range u.lists {
		if u.lists[i].ID == id {
			return &u.lists[i]
		}
	}
	return nil
}

func (u *ui) pick(keep func(model.Task) bool) []model.Task {
	var out []model.Task
	for _, t := range u.tasks {
		if keep(t) {
			out = append(out, t)
		}
	}
	return out
}

const laterDays = 10

// farOff reports whether the task is a plan for much later, which the lists of all tasks leave out.
// The calendar, its own list and the search always show it.
func (u *ui) farOff(t model.Task) bool { return t.StartDate > addDays(u.today, laterDays) }

func (u *ui) inLists(t model.Task) bool { return u.prefs.ShowLater || !u.farOff(t) }

func countOpen(tasks []model.Task) int {
	n := 0
	for _, t := range tasks {
		if !t.Done {
			n++
		}
	}
	return n
}

func (u *ui) calendarShown() bool { return u.view == viewHome || u.view == viewCalendar }

func (u *ui) goTo(view, listID string) {
	u.sideOpen = false
	u.view, u.listID, u.confirmDelete, u.addingList, u.quickDay, u.menu = view, listID, false, false, "", ""
	u.pageList.Position = layout.Position{}
	u.fastList = u.filter
	u.pageAdd.ed.SetText("")
	u.pageAdd.plain = false
	if l := u.listByID(listID); l != nil {
		u.renameEd.SetText(l.Name)
	}
	date := ""
	if view == viewToday {
		date = u.today
	}
	u.details = blankForm(date)
	u.details.listID = listID
	switch view {
	case viewHome:
		if u.panel == "" {
			u.panel = panelToday
		}
		u.resetPanelForm()
	case viewSearch:
		u.focus = &u.searchEd
	case viewSettings:
		u.cloud.ed.SetText("")
	}
}

func blankForm(date string) *form {
	return newForm(model.Task{StartDate: date, DateType: model.DateTypeSpecific, Priority: model.PriorityMedium, Recurrence: model.RecurrenceNone})
}

// resetPanelForm gives the next task of the side panel its usual date: today in the Today panel, otherwise none.
func (u *ui) resetPanelForm() {
	date := ""
	if u.panel == panelToday {
		date = u.today
	}
	u.panelForm = blankForm(date)
}

func (u *ui) smart(b *addBox, base string) *smartDate {
	if b.plain || b.ed.Len() == 0 {
		return nil
	}
	return parseSmart(oneLine(&b.ed), u.today, base, u.clock().Format("15:04"))
}

// add creates a task from an add box and empties the box once the task is saved.
func (u *ui) add(b *addBox, in model.TaskInput) bool {
	in.Title = oneLine(&b.ed)
	if in.Title == "" {
		return false
	}
	if s := u.smart(b, in.StartDate); s != nil {
		in.Title, in.StartDate = s.title, s.date
		if in.DateType == model.DateTypeRange {
			in.EndDate = max(in.EndDate, s.date)
		}
		if s.clock != "" {
			in.ReminderAt, _ = reminderAt(s.date, s.clock)
		}
	}
	if _, err := u.st.CreateTask(in); err != nil {
		u.fail(err)
		return false
	}
	b.ed.SetText("")
	b.plain = false
	u.say(toast{kind: "info", title: "Task added", detail: in.Title}, 1500*time.Millisecond)
	return true
}

func (u *ui) toggleDone(id string) {
	res, err := u.st.ToggleTaskDone(id, u.today)
	if err != nil {
		u.fail(err)
		return
	}
	if next := res.NextOccurrence; next != nil {
		u.say(toast{kind: "info", title: "Next repeat scheduled", detail: displayDate(next.StartDate, u.settings, false)}, 4200*time.Millisecond)
	}
}

func (u *ui) remove(id string) {
	t := u.task(id)
	if t == nil {
		return
	}
	if err := u.st.DeleteTask(id); err != nil {
		u.fail(err)
		return
	}
	if u.form != nil && u.form.id == id {
		u.form = nil
	}
	u.say(toast{kind: "info", title: "Task deleted", detail: t.Title, undo: func() error { return u.st.RestoreTask(id) }}, 8*time.Second)
}

func (u *ui) switchCalendar() {
	next := model.CalendarEthiopian
	if u.settings.CalendarSystem == model.CalendarEthiopian {
		next = model.CalendarGregorian
	}
	u.saveSettings(func(s *model.Settings) { s.CalendarSystem = next })
}

func (u *ui) switchTheme() {
	next := themeDark
	if u.dark() {
		next = themeLight
	}
	u.saveSettings(func(s *model.Settings) { s.Theme = next })
}

func (u *ui) toggleSidebar() {
	if u.narrow() {
		u.sideOpen = !u.sideOpen
		return
	}
	u.prefs.SidebarHidden = !u.prefs.SidebarHidden
	u.savePrefs()
}

// narrow is a window that shares the screen with another one. The sidebar then opens over the page.
func (u *ui) narrow() bool { return u.size.X < u.metric.Dp(860) }

func (u *ui) noSidebar() bool { return u.prefs.SidebarHidden || u.narrow() }

// remind shows a due reminder in the app.
func (u *ui) remind(t model.Task) {
	u.say(toast{kind: "reminder", title: t.Title, detail: "Reminder due", taskID: t.ID}, 0)
	u.refresh()
}

func (u *ui) escape(gtx gc) {
	switch {
	case u.drag != nil:
		u.drag, u.dropped = nil, true
	case u.menu != "":
		u.closeMenu()
	case u.form != nil:
		u.save()
	case u.addingList:
		u.addingList = false
	case u.sideOpen:
		u.sideOpen = false
	case u.confirmDelete:
		u.confirmDelete = false
	case u.quickDay != "":
		u.quickDay = ""
	case u.view == viewHome && u.panel != "" && u.panelForm.open:
		u.panelForm.open, u.focus = false, &u.panelAdd.ed
	case u.details.open:
		u.details.open, u.focus = false, &u.pageAdd.ed
	default:
		gtx.Execute(key.FocusCmd{})
	}
}

// startTyping puts the cursor in the add box that fits the current page.
func (u *ui) startTyping() {
	switch {
	case u.view == viewHome && u.panel != "":
		u.focus = &u.panelAdd.ed
	case u.calendarShown():
		u.anchor = u.today
		u.openDay(u.today)
	default:
		if u.view == viewOverdue || u.view == viewSearch || u.view == viewSettings {
			u.goTo(viewToday, "")
		}
		u.focus = &u.pageAdd.ed
	}
}

func (u *ui) shortcuts(gtx gc) {
	filters := []event.Filter{key.Filter{Name: key.NameEscape}}
	if !u.typing {
		names := []key.Name{key.NameDeleteForward}
		if u.form == nil {
			names = append(names, "1", "2", "3", "4", "B", "C", "N", "/")
		}
		for _, n := range names {
			filters = append(filters, key.Filter{Name: n})
		}
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		var do func()
		switch e.Name {
		case key.NameEscape:
			do = func() { u.escape(gtx) }
		case key.NameDeleteForward:
			id := u.focusTask
			if u.form != nil {
				id = u.form.id
			}
			do = func() { u.remove(id) }
		case "1":
			do = func() { u.goTo(viewHome, "") }
		case "2":
			do = func() { u.goTo(viewTasks, "") }
		case "3":
			do = func() { u.goTo(viewToday, "") }
		case "4":
			do = func() { u.goTo(viewCalendar, "") }
		case "B":
			do = u.toggleSidebar
		case "C":
			do = u.switchCalendar
		case "N":
			do = u.startTyping
		case "/":
			do = func() { u.goTo(viewSearch, "") }
		}
		u.todo = append(u.todo, do)
	}
}

// checkDate follows the date while the app stays open.
func (u *ui) checkDate() {
	now := u.clock().Format(isoDate)
	if now == u.today {
		return
	}
	if u.anchor == u.today {
		u.anchor = now
	}
	if u.view == viewToday && u.details.start == u.today {
		u.details.start = now
	}
	if u.panelForm.start == u.today && u.panel == panelToday {
		u.panelForm.start = now
	}
	u.today = now
}

func (u *ui) frame(gtx gc) {
	for done := false; !done; {
		select {
		case do := <-u.async:
			do()
		default:
			done = true
		}
	}
	dropCurves()
	u.frameNo++
	u.forget()
	u.checkDate()
	u.shortcuts(gtx)
	u.typing, u.focusTask, u.pressed = false, "", false
	if u.size != gtx.Constraints.Max {
		u.menu = ""
	}
	u.size, u.metric = gtx.Constraints.Max, gtx.Metric
	size := u.size

	// The whole window notes where the mouse was pressed: menus and drags need that place
	window := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.pressAt)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.pressAt, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			u.pressAt, u.pressTime, u.pressed = e.Position.Round(), gtx.Now, true
			// A click anywhere ends typing, which saves the field; a clicked field takes the focus back right after
			gtx.Execute(key.FocusCmd{})
		}
	}

	paint.Fill(gtx.Ops, pal.bg)
	page := gtx
	u.sideOpen = u.sideOpen && u.narrow()
	if u.form != nil || u.sideOpen {
		page = gtx.Disabled() // the editor is on top; nothing behind it reacts
	}
	side := 0
	if !u.noSidebar() {
		side = u.sidebarWidth(gtx)
		place(page, image.Rect(0, 0, side, size.Y), func(gtx gc) dims { return u.enter(gtx, "sidebar", -16, 0, pal.rail, u.sidebar) })
	}
	place(page, image.Rect(side, 0, size.X, size.Y), func(gtx gc) dims {
		return u.enter(gtx, "view:"+u.view+u.listID, 0, 6, pal.bg, func(gtx gc) dims {
			switch u.view {
			case viewHome, viewCalendar:
				return u.home(gtx, side)
			case viewSettings:
				return u.settingsPage(gtx)
			}
			return u.page(gtx)
		})
	})
	if u.noSidebar() {
		at(page, image.Pt(gtx.Dp(12), gtx.Dp(11)), func() {
			page.Constraints.Min = image.Point{}
			u.iconButton(page, "show-sidebar", "Show sidebar", "panel", u.toggleSidebar)
		})
	}
	if u.sideOpen {
		u.press(gtx, "side-backdrop", "Close sidebar", u.toggleSidebar, func(gtx gc, _ bool) dims {
			fill(gtx, color.NRGBA{R: 10, G: 14, B: 22, A: 92}, image.Rectangle{Max: size}, 0)
			return dims{Size: size}
		})
		place(gtx, image.Rect(0, 0, u.sidebarWidth(gtx), size.Y), func(gtx gc) dims { return u.enter(gtx, "sidebar-over", -16, 0, pal.rail, u.sidebar) })
	}
	u.drawer(gtx)
	u.drawPopup(gtx)
	u.dragGhost(gtx)
	u.drawToasts(gtx)
	if u.oldBg.A > 0 { // another theme: the old background clears away
		cover := u.oldBg
		cover.A = uint8(maxCover * (1 - u.tween(gtx, fmt.Sprint("theme:", u.dark()), 1, 0, motionTime)))
		fill(gtx, cover, image.Rectangle{Max: size}, 0)
		if cover.A == 0 {
			u.oldBg = cover
		}
	}
	window.Pop()

	u.cal.cells, u.cal.next = u.cal.next, u.cal.cells[:0]
	if u.focus != nil {
		gtx.Execute(key.FocusCmd{Tag: u.focus})
		u.focus = nil
	}
	if len(u.todo) > 0 {
		todo := u.todo
		u.todo = nil
		for _, do := range todo {
			do()
		}
		u.refresh()
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (u *ui) drawToasts(gtx gc) {
	now := u.clock()
	var shown []*toast
	var undo *toast
	for _, t := range u.toasts {
		if !t.until.IsZero() && !now.Before(t.until) {
			continue
		}
		shown = append(shown, t)
		if t.undo != nil {
			undo = t // only the newest undo shows; older ones reappear once it is used or closed
		}
		if !t.until.IsZero() {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(t.until.Sub(now))})
		}
	}
	u.toasts = shown
	y := u.size.Y - gtx.Dp(18)
	for i := len(shown) - 1; i >= 0; i-- {
		t := shown[i]
		if t.undo != nil && t != undo {
			continue
		}
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(340), u.size.Y)}
		call, size := record(g, func(gtx gc) dims {
			return u.enter(gtx, fmt.Sprint("toast:", t.id), 0, 10, color.NRGBA{}, func(gtx gc) dims { return u.drawToast(gtx, t) })
		})
		y -= size.Y
		at(gtx, image.Pt(u.size.X-gtx.Dp(18)-size.X, y), func() { call.Add(gtx.Ops) })
		y -= gtx.Dp(8)
	}
}

func (u *ui) drawToast(gtx gc, t *toast) dims {
	key := fmt.Sprint(t.id)
	closing := rigid(func(gtx gc) dims {
		return u.bareIcon(gtx, "close-toast:"+key, "Dismiss", "close", 24, 14, pal.text, pal.hover, func() { u.closeToast(t.id) })
	})
	f := frame{padX: 12, padY: 10, radius: 9, bg: pal.surface, border: pal.strong}
	if t.undo != nil {
		f.padX, f.padY = 8, 3
		return box(gtx, f, func(gtx gc) dims {
			return row(gtx,
				rigid(u.bold(12, pal.text, t.title)), gapX(6),
				layout.Flexed(1, u.label(12, pal.muted, t.detail)), gapX(8),
				rigid(func(gtx gc) dims {
					return u.textButton(gtx, "undo", "Undo", 12, func() {
						u.fail(t.undo())
						u.closeToast(t.id)
					})
				}), gapX(4), closing)
		})
	}
	if t.kind == "error" {
		f.border = pal.late
	}
	gtx.Constraints.Min.X = min(gtx.Constraints.Max.X, gtx.Dp(260))
	d := box(gtx, f, func(gtx gc) dims {
		detail := material.Label(u.th, 12, t.detail)
		detail.Color = pal.muted
		items := []layout.FlexChild{rigid(func(gtx gc) dims {
			return row(gtx, layout.Flexed(1, u.bold(13, pal.text, t.title)), gapX(8), closing)
		})}
		if t.detail != "" {
			items = append(items, rigid(detail.Layout))
		}
		if t.kind == "reminder" {
			answer := func(done bool) func() {
				return func() {
					u.fail(u.st.MarkReminderSent(t.taskID))
					if task := u.task(t.taskID); done && task != nil && !task.Done {
						u.toggleDone(t.taskID)
					}
					u.closeToast(t.id)
				}
			}
			items = append(items, gapY(8), rigid(func(gtx gc) dims {
				return row(gtx,
					rigid(func(gtx gc) dims {
						return u.button(gtx, "remind-done:"+key, "", "Mark Done", primary, true, answer(true))
					}), gapX(6),
					rigid(func(gtx gc) dims {
						return u.button(gtx, "remind-close:"+key, "", "Dismiss", secondary, true, answer(false))
					}))
			}))
		}
		return column(gtx, items...)
	})
	if t.kind == "reminder" {
		fill(gtx, pal.accent, image.Rect(0, gtx.Dp(6), gtx.Dp(3), d.Size.Y-gtx.Dp(6)), 0)
	}
	return d
}

// textButton is an underlined word.
func (u *ui) textButton(gtx gc, key, text string, size unit.Sp, do func()) dims {
	return u.press(gtx, key, text, do, func(gtx gc, hover bool) dims {
		ink := pal.muted
		if hover {
			ink = pal.text
		}
		d := u.label(size, ink, text)(gtx)
		fill(gtx, ink, image.Rect(0, d.Size.Y-max(1, gtx.Dp(1)), d.Size.X, d.Size.Y), 0)
		return d
	})
}
