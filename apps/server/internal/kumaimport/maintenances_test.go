package kumaimport

import (
	"testing"
	"time"

	"peekaping/internal/kumaimport/kumaimporttest"
	"peekaping/internal/modules/maintenance/utils"
	"peekaping/internal/modules/workspaceport"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// windowRow is a window as Kuma's form saves it, without the fields of its strategy
func windowRow(strategy string, more kumaimporttest.Row) kumaimporttest.Row {
	r := kumaimporttest.Row{
		"title": "Upgrade", "description": "", "strategy": strategy, "active": 1, "timezone": "SAME_AS_SERVER",
		"weekdays": "[]", "days_of_month": "[]",
	}
	for column, value := range more {
		r[column] = value
	}
	return r
}

func settingRow(key, value string) kumaimporttest.Row {
	return kumaimporttest.Row{"key": key, "value": value, "type": "general"}
}

func pointer[T any](v T) *T { return &v }

// expectedWindow is a window of the document that has no days and no monitors
func expectedWindow(id int64, strategy string) workspaceport.Maintenance {
	return workspaceport.Maintenance{
		Ref: ref(id), Title: "Upgrade", Active: true, Strategy: strategy,
		Weekdays: []int{}, DaysOfMonth: []int{}, MonitorRefs: []string{},
	}
}

// always fills in the date range that a recurring window of Kuma's without one has: Peekaping
// needs both ends
func always(w *workspaceport.Maintenance) {
	w.StartDateTime, w.EndDateTime = pointer("2000-01-01T00:00"), pointer("9999-12-31T23:59")
}

// Every strategy, plain: what comes over, and not one note
func TestConvert_MaintenanceStrategies(t *testing.T) {
	cases := map[string]struct {
		strategy string
		row      kumaimporttest.Row
		want     func(w *workspaceport.Maintenance)
	}{
		"manual": {"manual", nil, func(*workspaceport.Maintenance) {}},
		"manual, switched off": {"manual", kumaimporttest.Row{"active": 0}, func(w *workspaceport.Maintenance) {
			w.Active = false
		}},
		// Kuma keeps a date in the window's zone, as the form gave it or with seconds
		"single": {"single", kumaimporttest.Row{"start_date": "2026-03-01 22:00:00", "end_date": "2026-03-02T01:00"}, func(w *workspaceport.Maintenance) {
			w.StartDateTime, w.EndDateTime = pointer("2026-03-01T22:00"), pointer("2026-03-02T01:00")
			w.Timezone = pointer("Europe/Berlin")
		}},
		"single in its own zone": {"single", kumaimporttest.Row{"start_date": "2026-03-01T22:00", "end_date": "2026-03-02T01:00", "timezone": "America/New_York"}, func(w *workspaceport.Maintenance) {
			w.StartDateTime, w.EndDateTime = pointer("2026-03-01T22:00"), pointer("2026-03-02T01:00")
			w.Timezone = pointer("America/New_York")
		}},
		// run() of model/maintenance.js gives a window with no zone and no cron UTC, not the server's
		"single with no zone": {"single", kumaimporttest.Row{"start_date": "2026-03-01T22:00", "end_date": "2026-03-02T01:00", "timezone": nil}, func(w *workspaceport.Maintenance) {
			w.StartDateTime, w.EndDateTime = pointer("2026-03-01T22:00"), pointer("2026-03-02T01:00")
			w.Timezone = pointer("UTC")
		}},
		"weekdays, over midnight, Sunday 0": {"recurring-weekday", kumaimporttest.Row{"weekdays": "[5,1,0]", "start_time": "23:30", "end_time": "01:15", "cron": "30 23 * * 0,1,5", "duration": 6300, "timezone": "UTC"}, func(w *workspaceport.Maintenance) {
			always(w)
			w.Weekdays = []int{0, 1, 5}
			w.StartTime, w.EndTime, w.Timezone = pointer("23:30"), pointer("01:15"), pointer("UTC")
		}},
		"weekdays with Sunday as 7": {"recurring-weekday", kumaimporttest.Row{"weekdays": "[7,6]", "start_time": "02:00", "end_time": "03:00", "timezone": "UTC"}, func(w *workspaceport.Maintenance) {
			always(w)
			w.Weekdays = []int{0, 6}
			w.StartTime, w.EndTime, w.Timezone = pointer("02:00"), pointer("03:00"), pointer("UTC")
		}},
		"days of the month in a date range": {"recurring-day-of-month", kumaimporttest.Row{"days_of_month": "[31,1,15]", "start_time": "02:00:00", "end_time": "03:00:00", "start_date": "2026-01-01T00:00", "end_date": "2026-12-31T23:59"}, func(w *workspaceport.Maintenance) {
			w.DaysOfMonth = []int{1, 15, 31}
			w.StartDateTime, w.EndDateTime = pointer("2026-01-01T00:00"), pointer("2026-12-31T23:59")
			w.StartTime, w.EndTime, w.Timezone = pointer("02:00"), pointer("03:00"), pointer("Europe/Berlin")
		}},
		"every day": {"recurring-interval", kumaimporttest.Row{"interval_day": 1, "start_time": "02:00", "end_time": "03:00"}, func(w *workspaceport.Maintenance) {
			always(w)
			w.IntervalDay = pointer(1)
			w.StartTime, w.EndTime, w.Timezone = pointer("02:00"), pointer("03:00"), pointer("Europe/Berlin")
		}},
		// Kuma's duration is in seconds, Peekaping's in minutes
		"cron": {"cron", kumaimporttest.Row{"cron": "30 3 * * 1-5", "duration": 5400}, func(w *workspaceport.Maintenance) {
			always(w)
			w.Cron, w.Duration, w.Timezone = pointer("30 3 * * 1-5"), pointer(90), pointer("Europe/Berlin")
		}},
		"cron with no zone": {"cron", kumaimporttest.Row{"cron": "30 3 * * *", "duration": 60, "timezone": nil}, func(w *workspaceport.Maintenance) {
			always(w)
			w.Cron, w.Duration, w.Timezone = pointer("30 3 * * *"), pointer(1), pointer("Europe/Berlin")
		}},
		// croner reads 7 as Sunday, a nickname, and a seconds field
		"cron with Sunday as 7": {"cron", kumaimporttest.Row{"cron": "0 2 * * 6,7", "duration": 3600, "timezone": "UTC"}, func(w *workspaceport.Maintenance) {
			always(w)
			w.Cron, w.Duration, w.Timezone = pointer("0 2 * * 6,0"), pointer(60), pointer("UTC")
		}},
		"cron nickname": {"cron", kumaimporttest.Row{"cron": "@weekly", "duration": 3600, "timezone": "UTC"}, func(w *workspaceport.Maintenance) {
			always(w)
			w.Cron, w.Duration, w.Timezone = pointer("0 0 * * 0"), pointer(60), pointer("UTC")
		}},
		"cron with second 0": {"cron", kumaimporttest.Row{"cron": "0  15 4 * * MON", "duration": 3600, "timezone": "UTC"}, func(w *workspaceport.Maintenance) {
			always(w)
			w.Cron, w.Duration, w.Timezone = pointer("15 4 * * MON"), pointer(60), pointer("UTC")
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			eachVersion(t, func(t *testing.T, db *kumaimporttest.DB) {
				db.Insert("setting", settingRow("serverTimezone", `"Europe/Berlin"`))
				id := db.Insert("maintenance", windowRow(tc.strategy, tc.row))

				result := convert(t, db)

				want := expectedWindow(id, tc.strategy)
				tc.want(&want)
				assert.Equal(t, []workspaceport.Maintenance{want}, result.Document.Maintenances)
				assert.Empty(t, notesAbout(result, workspaceport.RecordMaintenance))
			})
		})
	}
}

// Kuma counts an interval from the day of the start date. Peekaping counts from the first window at
// or after the start date and time, so the two agree on the days only if that window is one of Kuma's.
func TestConvert_MaintenanceEveryFewDays(t *testing.T) {
	cases := map[string]struct {
		startTime, endTime, wantStart, wantDays string
	}{
		"a window after the start time of day": {"10:00", "11:00", "2026-01-05T09:00", "every 14 days from 2026-01-05"},
		// Kuma's window of 5 January is over before the range starts, and the next is 14 days on
		"a window before it": {"02:00", "03:00", "2026-01-19T00:00", "every 14 days from 2026-01-19"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			db := kumaimporttest.New(t, "2.5.3")
			id := db.Insert("maintenance", windowRow("recurring-interval", kumaimporttest.Row{
				"interval_day": 14, "start_date": "2026-01-05T09:00", "start_time": tc.startTime, "end_time": tc.endTime, "timezone": "UTC",
			}))

			result := convert(t, db)

			require.Len(t, result.Document.Maintenances, 1)
			window := result.Document.Maintenances[0]
			assert.Equal(t, tc.wantStart, *window.StartDateTime)
			assert.Equal(t, []workspaceport.Change{{
				Kind: NoteValueChanged, Record: workspaceport.RecordMaintenance, Ref: ref(id), Name: "Upgrade",
				Reason: "interval_day", From: "14", To: tc.wantDays,
			}}, notesAbout(result, workspaceport.RecordMaintenance))

			// The days that Peekaping's own check finds the window open are Kuma's
			checker := utils.NewTimeWindowChecker(zap.NewNop().Sugar())
			open := map[string]bool{}
			for day := range 40 {
				at, err := time.Parse("2006-01-02 15:04", "2026-01-01 "+tc.startTime)
				require.NoError(t, err)
				at = at.AddDate(0, 0, day)
				found, err := checker.IsInRecurringIntervalWindow(&utils.TimeWindowParams{
					StartDateTime: window.StartDateTime, IntervalDay: window.IntervalDay, StartTime: window.StartTime, EndTime: window.EndTime,
				}, at, time.UTC)
				require.NoError(t, err)
				if found {
					open[at.Format("01-02")] = true
				}
			}
			want := map[string]bool{"01-19": true, "02-02": true}
			if tc.startTime == "10:00" {
				want["01-05"] = true
			}
			assert.Equal(t, want, open)
		})
	}
}

// A part of a window that doesn't come over, where the window still does what it did
func TestConvert_MaintenanceChangedValues(t *testing.T) {
	cases := map[string]struct {
		strategy string
		row      kumaimporttest.Row
		check    func(t *testing.T, w workspaceport.Maintenance)
		note     workspaceport.Change
	}{
		// generateCron leaves lastDay2 to lastDay4 out of the cron, so Kuma never ran on them
		"a last day that Kuma ignores": {
			"recurring-day-of-month", kumaimporttest.Row{"days_of_month": `[15,"lastDay2","3"]`, "start_time": "02:00", "end_time": "03:00"},
			func(t *testing.T, w workspaceport.Maintenance) { assert.Equal(t, []int{3, 15}, w.DaysOfMonth) },
			workspaceport.Change{Kind: NoteSettingDropped, Name: "Upgrade", Reason: "days_of_month", From: "lastDay2"},
		},
		"a duration with seconds": {
			"cron", kumaimporttest.Row{"cron": "0 2 * * *", "duration": 150},
			func(t *testing.T, w workspaceport.Maintenance) { assert.Equal(t, 2, *w.Duration) },
			workspaceport.Change{Kind: NoteValueChanged, Name: "Upgrade", Reason: "duration", From: "150", To: "120"},
		},
		"no title": {
			"manual", kumaimporttest.Row{"title": " "},
			func(t *testing.T, w workspaceport.Maintenance) { assert.Equal(t, "Maintenance", w.Title) },
			workspaceport.Change{Kind: NoteNameChanged, Name: "Maintenance", From: " ", To: "Maintenance"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			db := kumaimporttest.New(t, "2.5.3")
			db.Insert("setting", settingRow("serverTimezone", `"UTC"`))
			id := db.Insert("maintenance", windowRow(tc.strategy, tc.row))

			result := convert(t, db)

			require.Len(t, result.Document.Maintenances, 1)
			tc.check(t, result.Document.Maintenances[0])
			tc.note.Record, tc.note.Ref = workspaceport.RecordMaintenance, ref(id)
			assert.Equal(t, []workspaceport.Change{tc.note}, notesAbout(result, workspaceport.RecordMaintenance))
		})
	}
}

// A window that Peekaping would open at another time than Kuma did is left out
func TestConvert_MaintenanceLeftOut(t *testing.T) {
	daily := func(more kumaimporttest.Row) kumaimporttest.Row {
		r := kumaimporttest.Row{"start_time": "02:00", "end_time": "03:00", "interval_day": 1, "weekdays": "[1]", "days_of_month": "[1]"}
		for column, value := range more {
			r[column] = value
		}
		return r
	}
	cron := func(expression string, duration any) kumaimporttest.Row {
		return kumaimporttest.Row{"cron": expression, "duration": duration}
	}
	unreadable := "its cron expression is one Peekaping can't run"
	cases := map[string]struct {
		strategy string
		row      kumaimporttest.Row
		reason   string
	}{
		"a strategy of nobody's":                {"yearly", nil, `Peekaping has no strategy "yearly"`},
		"the last day of a month":               {"recurring-day-of-month", daily(kumaimporttest.Row{"days_of_month": `[1,"lastDay1"]`}), "Peekaping can't count days from the end of a month"},
		"no days of the month":                  {"recurring-day-of-month", daily(kumaimporttest.Row{"days_of_month": `[]`}), "it has no day of the month"},
		"only ignored days":                     {"recurring-day-of-month", daily(kumaimporttest.Row{"days_of_month": `["lastDay3"]`}), "it has no day of the month"},
		"a day 32":                              {"recurring-day-of-month", daily(kumaimporttest.Row{"days_of_month": `[32]`}), "its days of the month can't be read"},
		"no weekday":                            {"recurring-weekday", daily(kumaimporttest.Row{"weekdays": `[]`}), "it has no weekday"},
		"a weekday 9":                           {"recurring-weekday", daily(kumaimporttest.Row{"weekdays": `[9]`}), "its weekdays can't be read"},
		"weekdays that are text":                {"recurring-weekday", daily(kumaimporttest.Row{"weekdays": `Monday`}), "its weekdays can't be read"},
		"no interval":                           {"recurring-interval", daily(kumaimporttest.Row{"interval_day": 0}), "its interval is not a number of days"},
		"an interval with no day to count from": {"recurring-interval", daily(kumaimporttest.Row{"interval_day": 3}), "it has no start date, so the days Kuma counted from are not known"},
		"no start time":                         {"recurring-weekday", daily(kumaimporttest.Row{"start_time": nil}), "its time of day can't be read"},
		"an end time that is none":              {"recurring-interval", daily(kumaimporttest.Row{"end_time": "soon"}), "its time of day can't be read"},
		"a window of no length":                 {"recurring-weekday", daily(kumaimporttest.Row{"end_time": "02:00:30"}), "it starts and ends at the same time, so it never opens"},
		"a date that is none":                   {"single", kumaimporttest.Row{"start_date": "soon"}, "its date range can't be read"},
		"a zone of nobody's":                    {"single", kumaimporttest.Row{"timezone": "Mars/Olympus"}, `its time zone "Mars/Olympus" is not known`},
		"no cron":                               {"cron", cron("", 3600), unreadable},
		"the last day in a cron":                {"cron", cron("0 2 L * *", 3600), unreadable},
		"a cron with seconds":                   {"cron", cron("*/5 0 2 * * *", 3600), unreadable},
		"a cron with a minute too many":         {"cron", cron("61 2 * * *", 3600), unreadable},
		"a cron with its own zone":              {"cron", cron("TZ=UTC 0 2 * *", 3600), unreadable},
		"a cron with no duration":               {"cron", cron("0 2 * * *", nil), "it lasts less than a minute"},
		"half a minute":                         {"cron", cron("0 2 * * *", 30), "it lasts less than a minute"},
		// Node's timer ends one of more than 2^31 milliseconds at once
		"longer than Kuma can wait": {"cron", cron("0 2 * * *", 2147484), "its duration is longer than Kuma's timer holds, so it ended at once"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			db := kumaimporttest.New(t, "2.5.3")
			db.Insert("setting", settingRow("serverTimezone", `"UTC"`))
			id := db.Insert("maintenance", windowRow(tc.strategy, tc.row))

			result := convert(t, db)

			assert.Empty(t, result.Document.Maintenances)
			assert.Equal(t, []workspaceport.Change{{
				Kind: NoteMaintenanceSkipped, Record: workspaceport.RecordMaintenance, Ref: ref(id), Name: "Upgrade", Reason: tc.reason,
			}}, notesAbout(result, workspaceport.RecordMaintenance))
		})
	}
}

// Without the setting, the zone of the Kuma server is whatever its machine had
func TestConvert_MaintenanceOfAServerWithNoZone(t *testing.T) {
	db := kumaimporttest.New(t, "2.5.3")
	db.Insert("maintenance", windowRow("recurring-weekday", kumaimporttest.Row{"weekdays": "[1]", "start_time": "02:00", "end_time": "03:00"}))
	db.Insert("maintenance", windowRow("manual", nil))

	result := convert(t, db)

	require.Len(t, result.Document.Maintenances, 1)
	assert.Equal(t, "manual", result.Document.Maintenances[0].Strategy)
	notes := notesOf(result, NoteMaintenanceSkipped)
	require.Len(t, notes, 1)
	assert.Equal(t, "it runs in the Kuma server's time zone, which the database doesn't say", notes[0].Reason)
}

// A window on a group covers what is below it, and a window keeps only the monitors that come over
func TestConvert_MaintenanceMonitors(t *testing.T) {
	eachVersion(t, func(t *testing.T, db *kumaimporttest.DB) {
		group := db.Insert("monitor", kumaimporttest.Row{"name": "Production", "type": "group"})
		web := db.Insert("monitor", httpMonitor("web", kumaimporttest.Row{"parent": group}))
		api := db.Insert("monitor", httpMonitor("api", nil))
		// no monitor of this type comes over
		other := db.Insert("monitor", kumaimporttest.Row{"name": "other", "type": "nothing-like-it"})
		both := db.Insert("maintenance", windowRow("manual", kumaimporttest.Row{"title": "A", "description": "New disks"}))
		lost := db.Insert("maintenance", windowRow("manual", kumaimporttest.Row{"title": "B"}))
		none := db.Insert("maintenance", windowRow("manual", kumaimporttest.Row{"title": "C"}))
		for _, link := range [][2]int64{{group, both}, {web, both}, {api, both}, {other, both}, {other, lost}} {
			db.Insert("monitor_maintenance", kumaimporttest.Row{"monitor_id": link[0], "maintenance_id": link[1]})
		}

		result := convert(t, db)

		covered := map[string][]string{}
		for _, w := range result.Document.Maintenances {
			covered[w.Ref] = w.MonitorRefs
		}
		assert.Equal(t, map[string][]string{ref(both): {ref(web), ref(api)}, ref(lost): {}, ref(none): {}}, covered)
		assert.Equal(t, "New disks", result.Document.Maintenances[0].Description)
		assert.Equal(t, []workspaceport.Change{{
			Kind: NoteValueChanged, Record: workspaceport.RecordMaintenance, Ref: ref(lost), Name: "B",
			Reason: "monitor_maintenance", From: "1", To: "0",
		}}, notesAbout(result, workspaceport.RecordMaintenance))
	})
}

// Peekaping announces no window on a status page
func TestConvert_MaintenanceShownOnStatusPages(t *testing.T) {
	eachVersion(t, func(t *testing.T, db *kumaimporttest.DB) {
		window := db.Insert("maintenance", windowRow("manual", nil))
		for _, title := range []string{"Public", "Internal"} {
			page := db.Insert("status_page", pageRow(title, nil))
			db.Insert("maintenance_status_page", kumaimporttest.Row{"status_page_id": page, "maintenance_id": window})
		}

		result := convert(t, db)

		assert.Equal(t, []workspaceport.Change{{
			Kind: NoteSettingDropped, Record: workspaceport.RecordMaintenance, Ref: ref(window), Name: "Upgrade",
			Reason: "maintenance_status_page", From: "Public, Internal",
		}}, notesAbout(result, workspaceport.RecordMaintenance))
	})
}
