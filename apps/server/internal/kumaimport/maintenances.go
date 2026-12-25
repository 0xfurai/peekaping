package kumaimport

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"peekaping/internal/modules/workspaceport"

	"github.com/robfig/cron/v3"
)

const (
	// A recurring window of Kuma may have no date range, and Peekaping needs both of its ends
	alwaysFrom = "2000-01-01T00:00"
	alwaysTo   = "9999-12-31T23:59"
	// documentDateTime is how Peekaping writes a date and time, in the window's time zone
	documentDateTime = "2006-01-02T15:04"
	// Kuma ends a slot with a timer, which holds 2^31-1 milliseconds and ends a longer one at once
	maxKumaSeconds = 1<<31/1000 - 1
	// What the column of Peekaping holds of a title and of a cron expression
	maxWindowTitle, maxCron = 255, 255
)

// kumaWindow is a window being mapped: its row, what Kuma's server says of time zones, and the
// notes to add if it comes over
type kumaWindow struct {
	row        row
	serverZone string
	out        workspaceport.Maintenance
	notes      []workspaceport.Change
}

func (w *kumaWindow) note(kind, reason, from, to string) {
	w.notes = append(w.notes, workspaceport.Change{Kind: kind, Record: workspaceport.RecordMaintenance, Ref: w.out.Ref, Reason: reason, From: from, To: to})
}

// schedules map the timing of each strategy. Each says why the window can't come over, or "": a
// window that would open at another time than in Kuma would hide real alerts, so none is guessed.
var schedules = map[string][]func(*kumaWindow) string{
	// switched on and off by hand: Kuma reads no date of it
	"manual":                 {},
	"single":                 {(*kumaWindow).zone, (*kumaWindow).dates},
	"cron":                   {(*kumaWindow).zone, (*kumaWindow).dates, (*kumaWindow).cron, (*kumaWindow).duration},
	"recurring-weekday":      {(*kumaWindow).zone, (*kumaWindow).dates, (*kumaWindow).timeOfDay, (*kumaWindow).weekdays},
	"recurring-day-of-month": {(*kumaWindow).zone, (*kumaWindow).dates, (*kumaWindow).timeOfDay, (*kumaWindow).daysOfMonth},
	"recurring-interval":     {(*kumaWindow).zone, (*kumaWindow).dates, (*kumaWindow).timeOfDay, (*kumaWindow).interval},
}

func (w *kumaWindow) schedule() string {
	steps, known := schedules[w.out.Strategy]
	if !known {
		return "Peekaping has no strategy " + strconv.Quote(w.out.Strategy)
	}
	for _, step := range steps {
		if reason := step(w); reason != "" {
			return reason
		}
	}
	return ""
}

// maintenances maps the windows. MonitorRefs are made with c.monitorsOf, since a window on a group
// of Kuma covers every monitor below it.
func (c *converter) maintenances() []workspaceport.Maintenance {
	windows := []workspaceport.Maintenance{}
	serverZone, _ := c.settingValues()["serverTimezone"].(string)
	links, pages := groupRows(c.data.rows("monitor_maintenance"), "maintenance_id"), c.pagesOfWindows()
	for _, r := range c.data.rows("maintenance") {
		ref := r.ref()
		w := &kumaWindow{row: r, serverZone: serverZone, out: workspaceport.Maintenance{
			Ref: ref, Title: r.text("title"), Description: r.text("description"), Active: r.flag("active"),
			Strategy: r.text("strategy"), Weekdays: []int{}, DaysOfMonth: []int{},
		}}
		if reason := w.schedule(); reason != "" {
			c.about(workspaceport.RecordMaintenance, ref, w.out.Title).add(NoteMaintenanceSkipped, reason, "", "")
			continue
		}
		w.out.Title = c.fitName(workspaceport.RecordMaintenance, ref, w.out.Title, "Maintenance", 1, maxWindowTitle)
		w.out.MonitorRefs = c.windowMonitors(w, links[ref])
		// each link is walked once, even in a file whose windows share an id
		delete(links, ref)
		if titles := pages[ref]; len(titles) > 0 {
			w.note(NoteSettingDropped, "maintenance_status_page", strings.Join(titles, ", "), "")
		}
		for _, note := range w.notes {
			note.Name = w.out.Title
			c.note(note)
		}
		windows = append(windows, w.out)
	}
	return windows
}

// groupRows are the rows by their value of the column
func groupRows(rows []row, column string) map[string][]row {
	grouped := map[string][]row{}
	for _, r := range rows {
		grouped[r.text(column)] = append(grouped[r.text(column)], r)
	}
	return grouped
}

// windowMonitors are the imported monitors the window's links cover
func (c *converter) windowMonitors(w *kumaWindow, links []row) []string {
	covered, linked := map[string]bool{}, map[string]bool{}
	refs := []string{}
	for _, link := range links {
		monitor := link.text("monitor_id")
		if linked[monitor] {
			continue
		}
		linked[monitor] = true
		for _, ref := range c.monitorsOf(monitor) {
			if !covered[ref] {
				covered[ref] = true
				refs = append(refs, ref)
			}
		}
	}
	if len(refs) == 0 && len(linked) > 0 {
		w.note(NoteValueChanged, "monitor_maintenance", strconv.Itoa(len(linked)), "0")
	}
	slices.Sort(refs)
	return refs
}

// pagesOfWindows are the titles of the status pages that announce each window
func (c *converter) pagesOfWindows() map[string][]string {
	titles := map[string]string{}
	for _, page := range c.data.rows("status_page") {
		titles[page.ref()] = page.text("title")
	}
	pages, seen := map[string][]string{}, map[[2]string]bool{}
	for _, link := range c.data.rows("maintenance_status_page") {
		window, page := link.text("maintenance_id"), link.text("status_page_id")
		if title, known := titles[page]; known && !seen[[2]string{window, page}] {
			seen[[2]string{window, page}] = true
			pages[window] = append(pages[window], title)
		}
	}
	return pages
}

// zone is the time zone Kuma reads the window in. A window with neither a zone nor a cron gets UTC
// when Kuma loads it (run in model/maintenance.js); any other without a zone of its own gets the
// server's.
func (w *kumaWindow) zone() string {
	name := w.row.text("timezone")
	if name == "" && w.row.text("cron") == "" {
		name = "UTC"
	}
	if name == "" || name == "SAME_AS_SERVER" {
		name = w.serverZone
	}
	if name == "" {
		return "it runs in the Kuma server's time zone, which the database doesn't say"
	}
	// Peekaping reads a zone it doesn't know as UTC
	if _, err := time.LoadLocation(name); err != nil || name == "Local" {
		return "its time zone " + strconv.Quote(name) + " is not known"
	}
	w.out.Timezone = &name
	return ""
}

// parseAs reads the text in the first of the layouts that fits
func parseAs(text string, layouts ...string) (time.Time, bool) {
	for _, layout := range layouts {
		if t, err := time.Parse(layout, text); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// dateEnd is one end of the date range in the form of the document, or open when Kuma has none
func dateEnd(text, open string) (*string, bool) {
	if text == "" {
		return &open, true
	}
	t, ok := parseAs(text, documentDateTime, "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02 15:04:05", "2006-01-02")
	written := t.Format(documentDateTime)
	return &written, ok
}

func (w *kumaWindow) dates() string {
	start, startOK := dateEnd(w.row.text("start_date"), alwaysFrom)
	end, endOK := dateEnd(w.row.text("end_date"), alwaysTo)
	if !startOK || !endOK {
		return "its date range can't be read"
	}
	w.out.StartDateTime, w.out.EndDateTime = start, end
	return ""
}

// timeOfDay is the daily time window of a recurring strategy, of which Kuma reads hours and minutes
func (w *kumaWindow) timeOfDay() string {
	start, startOK := parseAs(w.row.text("start_time"), "15:04", "15:04:05")
	end, endOK := parseAs(w.row.text("end_time"), "15:04", "15:04:05")
	if !startOK || !endOK {
		return "its time of day can't be read"
	}
	from, to := start.Format("15:04"), end.Format("15:04")
	if from == to {
		return "it starts and ends at the same time, so it never opens"
	}
	w.out.StartTime, w.out.EndTime = &from, &to
	return ""
}

// dayList reads a JSON array of days, each a number or text
func (w *kumaWindow) dayList(column string) ([]string, bool) {
	var values []any
	if err := w.row.decode(column, &values); err != nil {
		return nil, false
	}
	days := make([]string, len(values))
	for i, value := range values {
		switch v := value.(type) {
		case string:
			days[i] = v
		case float64:
			days[i] = strconv.FormatFloat(v, 'f', -1, 64)
		default:
			return nil, false
		}
	}
	return days, true
}

// dayNumbers are the days as numbers from low to high, sorted and each once
func dayNumbers(days []string, low, high int) ([]int, bool) {
	numbers := []int{}
	for _, day := range days {
		n, err := strconv.Atoi(day)
		if err != nil || n < low || n > high {
			return nil, false
		}
		numbers = append(numbers, n)
	}
	slices.Sort(numbers)
	return slices.Compact(numbers), true
}

// weekdays are 0 for Sunday to 6 in both, and Kuma's cron takes 7 for Sunday too
func (w *kumaWindow) weekdays() string {
	days, ok := w.dayList("weekdays")
	numbers, inRange := dayNumbers(days, 0, 7)
	if !ok || !inRange {
		return "its weekdays can't be read"
	}
	if len(numbers) == 0 {
		return "it has no weekday"
	}
	if last := len(numbers) - 1; numbers[last] == 7 {
		if numbers = numbers[:last]; !slices.Contains(numbers, 0) {
			numbers = slices.Insert(numbers, 0, 0)
		}
	}
	w.out.Weekdays = numbers
	return ""
}

// daysOfMonth leaves out what Kuma leaves out of its cron: of the days counted from the end of a
// month it runs only the last one, which Peekaping has no way to say
func (w *kumaWindow) daysOfMonth() string {
	days, ok := w.dayList("days_of_month")
	if !ok {
		return "its days of the month can't be read"
	}
	if slices.Contains(days, "lastDay1") {
		return "Peekaping can't count days from the end of a month"
	}
	days = slices.DeleteFunc(days, func(day string) bool {
		ignored := strings.HasPrefix(day, "lastDay")
		if ignored {
			w.note(NoteSettingDropped, "days_of_month", day, "")
		}
		return ignored
	})
	numbers, inRange := dayNumbers(days, 1, 31)
	if !inRange {
		return "its days of the month can't be read"
	}
	if len(numbers) == 0 {
		return "it has no day of the month"
	}
	w.out.DaysOfMonth = numbers
	return ""
}

// interval is a window every so many days. Kuma counts them from the day of the start date;
// Peekaping from the first window at or after the start date and time. Where the start day's window
// opens before that time, the range starts an interval later, so that both count the same days.
func (w *kumaWindow) interval() string {
	every := w.row.integer("interval_day")
	if every < 1 {
		return "its interval is not a number of days"
	}
	w.out.IntervalDay = &every
	if every == 1 {
		return ""
	}
	if w.row.text("start_date") == "" {
		return "it has no start date, so the days Kuma counted from are not known"
	}
	// both were written by dates and timeOfDay
	start, _ := time.Parse(documentDateTime, *w.out.StartDateTime)
	if *w.out.StartTime < start.Format("15:04") {
		start = start.Truncate(24*time.Hour).AddDate(0, 0, every)
		from := start.Format(documentDateTime)
		w.out.StartDateTime = &from
	}
	// Kuma's own count moves when its server restarts, so the days are worth a look
	w.note(NoteValueChanged, "interval_day", strconv.Itoa(every), "every "+strconv.Itoa(every)+" days from "+start.Format(time.DateOnly))
	return ""
}

// cronNicknames are the names Kuma's cron library takes for an expression
var cronNicknames = map[string]string{
	"@yearly": "0 0 1 1 *", "@annually": "0 0 1 1 *", "@monthly": "0 0 1 * *", "@weekly": "0 0 * * 0",
	"@daily": "0 0 * * *", "@hourly": "0 * * * *",
}

// peekapingCron is the expression in the five fields Peekaping reads, or false for one that it
// can't run. Kuma's library also takes a nickname, a seconds field and 7 for Sunday.
func peekapingCron(expression string) (string, bool) {
	if full, known := cronNicknames[strings.TrimSpace(expression)]; known {
		return full, true
	}
	fields := strings.Fields(expression)
	if len(fields) == 6 && fields[0] == "0" {
		fields = fields[1:]
	}
	if len(fields) != 5 {
		return "", false
	}
	weekdays := strings.Split(fields[4], ",")
	for i, day := range weekdays {
		if day == "7" {
			weekdays[i] = "0"
		}
	}
	fields[4] = strings.Join(weekdays, ",")
	written := strings.Join(fields, " ")
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	_, err := parser.Parse(written)
	return written, err == nil && len(written) <= maxCron
}

func (w *kumaWindow) cron() string {
	expression, ok := peekapingCron(w.row.text("cron"))
	if !ok {
		return "its cron expression is one Peekaping can't run"
	}
	w.out.Cron = &expression
	return ""
}

// duration is in seconds in Kuma and in minutes in Peekaping
func (w *kumaWindow) duration() string {
	seconds := w.row.integer("duration")
	if seconds < 60 {
		return "it lasts less than a minute"
	}
	if seconds > maxKumaSeconds {
		return "its duration is longer than Kuma's timer holds, so it ended at once"
	}
	minutes := seconds / 60
	if seconds%60 != 0 {
		w.note(NoteValueChanged, "duration", strconv.Itoa(seconds), strconv.Itoa(minutes*60))
	}
	w.out.Duration = &minutes
	return ""
}
