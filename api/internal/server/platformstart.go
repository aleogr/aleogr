package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/task"
)

// The automatic start of the shared instance (docs/layout.md, "Shared
// platform"): one schedule that turns it on, made when it is switched on
// and removed when it is switched off, since a paused one is charged the
// same (docs/facts.md).
const (
	// startKind creates, changes or removes it.
	startKind     = "automatic start"
	platformStart = "aleogr-shared-start"

	platformStopHour  = 22
	schedulesReadOn   = "Dec 31, 2026"
	weeksInMonth      = 365.0 / 7 / 12
	onlyWhenAsked     = "Only when you turn it on"
	longestCronShowed = 100
)

var (
	weekdays  = [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	timeOfDay = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)
	startCron = regexp.MustCompile(`^(\d{1,2}) (\d{1,2}) \* \* (\*|[0-6](?:,[0-6])*)$`)
)

// startInput is what the page of the automatic start sends.
type startInput struct {
	On   bool   `json:"on"`
	Days []int  `json:"days"` // 0 is Sunday
	Time string `json:"time"` // "08:00", in the time zone of the platform
	// Has is the schedule the screen showed, as the vendor says it; empty:
	// none. The task does not go on when there is another.
	Has string `json:"has"`
	// Schedules is how many others the screen counted; nil: not all could
	// be read. Only for the amount shown.
	Schedules *int `json:"schedules"`
}

// starting is one automatic start: on which days and when.
type starting struct {
	days         []int // in order
	hour, minute int
}

func (s starting) cron() string {
	days := "*"
	if len(s.days) < len(weekdays) {
		each := make([]string, len(s.days))
		for i, d := range s.days {
			each[i] = strconv.Itoa(d)
		}
		days = strings.Join(each, ",")
	}
	return fmt.Sprintf("%d %d * * %s", s.minute, s.hour, days)
}

func (s starting) words() string {
	days := "every day"
	if len(s.days) < len(weekdays) {
		// The week is written from Monday on.
		each := []string{}
		for i := range weekdays {
			if d := (i + 1) % len(weekdays); slices.Contains(s.days, d) {
				each = append(each, weekdays[d])
			}
		}
		days = strings.Join(each, ", ")
	}
	half := "AM"
	if s.hour >= 12 {
		half = "PM"
	}
	return fmt.Sprintf("%s at %d:%02d %s, São Paulo time", days, (s.hour+11)%12+1, s.minute, half)
}

// each is how many hours one day on lasts, until the automatic shutdown.
func (s starting) each() float64 { return platformStopHour - float64(s.hour) - float64(s.minute)/60 }

func (s starting) month() float64 { return s.each() * float64(len(s.days)) * weeksInMonth }

func (s starting) cost() int64 { return int64(s.month() * priceInstanceHour) }

func (s starting) costWords() string {
	return fmt.Sprintf("About %s, for %.0f hours", dollars(s.cost()), s.month())
}

// startingOf reads a schedule as the console writes it; nil: it is not one.
func startingOf(cron string) *starting {
	found := startCron.FindStringSubmatch(cron)
	if found == nil {
		return nil
	}
	s := starting{}
	s.minute, _ = strconv.Atoi(found[1])
	s.hour, _ = strconv.Atoi(found[2])
	if s.minute > 59 || s.hour >= platformStopHour {
		return nil
	}
	if found[3] == "*" {
		s.days = []int{0, 1, 2, 3, 4, 5, 6}
		return &s
	}
	for _, d := range strings.Split(found[3], ",") {
		n, _ := strconv.Atoi(d)
		if slices.Contains(s.days, n) {
			return nil
		}
		s.days = append(s.days, n)
	}
	return &s
}

// wanted is the automatic start that was asked for, or why it cannot be.
func (in startInput) wanted() (*starting, error) {
	if len(in.Has) > longestCronShowed || in.Schedules != nil && (*in.Schedules < 0 || *in.Schedules > 10000) {
		return nil, errors.New("the automatic start takes the schedule that is there and how many other schedules there are")
	}
	if !in.On {
		if in.Has == "" {
			return nil, errors.New("the automatic start is already off")
		}
		return nil, nil
	}
	if len(in.Days) == 0 {
		return nil, errors.New("choose at least one day")
	}
	s := starting{days: slices.Clone(in.Days)}
	slices.Sort(s.days)
	for i, d := range s.days {
		if d < 0 || d >= len(weekdays) || i > 0 && d == s.days[i-1] {
			return nil, errors.New("each day is a day of the week, once")
		}
	}
	at := timeOfDay.FindStringSubmatch(in.Time)
	if at == nil {
		return nil, errors.New("the time is an hour and a minute of the day")
	}
	s.hour, _ = strconv.Atoi(at[1])
	s.minute, _ = strconv.Atoi(at[2])
	if s.hour >= platformStopHour {
		return nil, errors.New("the time must be before 10:00 PM, when the instance stops by itself")
	}
	if s.cron() == in.Has {
		return nil, errors.New("the automatic start is already like this")
	}
	return &s, nil
}

// startLines compares the cost of a month now and after.
func (in startInput) startLines(want *starting) (lines []task.Line, total string) {
	where := "Google Cloud · " + platformRegion
	others := freeSchedules
	if in.Schedules != nil {
		others = *in.Schedules
	}
	schedule := int64(0)
	if others >= freeSchedules {
		schedule = priceSchedule
	}
	side := func(s *starting, had bool) (hours, sum string) {
		switch {
		case s != nil:
			return s.costWords(), "About " + dollars(priceDiskMonth+s.cost()+schedule)
		case had:
			return "Not known: its schedule is " + in.Has, "Not known"
		}
		return onlyWhenAsked, dollars(priceDiskMonth) + ", plus the hours you turn it on"
	}
	hoursNow, sumNow := side(startingOf(in.Has), in.Has != "")
	hoursAfter, sumAfter := side(want, false)

	hours, piece, scheduleNow, scheduleAfter := "Hours on", "The schedule that turns it on", "None", "Removed"
	if in.Has != "" {
		scheduleNow = dollars(schedule)
		if in.Schedules == nil {
			scheduleNow = "Up to " + scheduleNow
		}
	}
	if want != nil {
		hours += ", " + strconv.FormatFloat(math.Round(want.each()*100)/100, 'f', -1, 64) + " on each day chosen"
		piece += ": " + want.words()
		free := fmt.Sprintf("%d schedules are free", freeSchedules)
		switch {
		case in.Schedules == nil:
			scheduleAfter = "Up to " + dollars(schedule) + ": " + free + ", and how many there are could not be read"
		case schedule > 0:
			scheduleAfter = fmt.Sprintf("%s: %s, and there are %d already", dollars(schedule), free, others)
		default:
			scheduleAfter = fmt.Sprintf("%s: %s, and this is number %d", dollars(schedule), free, others+1)
		}
	}
	return []task.Line{
		{What: hours, Where: where, Now: hoursNow, Cost: hoursAfter},
		{What: piece, Where: where, Now: scheduleNow, Cost: scheduleAfter},
		{What: "The disk", Where: where, Now: dollars(priceDiskMonth), Cost: dollars(priceDiskMonth)},
		{What: "Total", Where: where, Now: sumNow, Cost: sumAfter},
	}, sumAfter
}

// startTask switches the automatic start on, changes it or switches it off.
func (c *connections) startTask() task.Kind {
	needs := []task.Need{{Vendor: "gcp"}, {Vendor: "gcp", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in startInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("the automatic start takes on or off, the days and the time")
		}
		want, err := in.wanted()
		if err != nil {
			return task.Plan{}, err
		}
		labels := platformLabels()
		plan := task.Plan{Name: "Stop turning the shared instance on by itself", Project: platformProject}
		lines, total := in.startLines(want)
		plan.Before = lines
		plan.Cost = dollars(priceDiskMonth) + " a month, plus the hours you turn it on"
		plan.CostNote = "Prices of the vendor's list, read on " + pricesReadOn + " (the schedule, on " + schedulesReadOn +
			"). The bill comes in the currency of who pays."
		did := "Remove the schedule " + platformStart
		if want != nil {
			plan.Name, did = "Turn the shared instance on by itself", "Create the schedule "+platformStart
			if in.Has != "" {
				plan.Name, did = "Change when the shared instance turns on by itself", "Change the schedule "+platformStart
			}
			plan.Cost = total + " a month"
		}
		// now is the schedule that is there, as its screen shows it.
		now := func(ctx context.Context, read family.Access, box string) (string, error) {
			reading, err := c.GCP.Resources(ctx, read, box)
			if err != nil {
				return "", err
			}
			for _, part := range reading.NotRead {
				// Another region that did not answer says nothing of this one.
				elsewhere := part.Kind == gcp.SomeRegions && !slices.Contains(strings.Split(part.Why, ", "), platformRegion)
				if part.What == gcp.SchedulesPart && !elsewhere {
					return "", &family.Error{Kind: family.Unavailable, Detail: "the schedules of the shared platform could not be read"}
				}
			}
			for _, res := range reading.Resources {
				if res.Kind == cloud.ScheduledJob && res.Managed && res.Name == platformStart {
					when, _ := res.Fields["when"].(string)
					return when, nil
				}
			}
			return "", nil
		}
		plan.Steps = []task.StepDef{
			c.cloudStep("Find the shared platform", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					box, err := c.platformBox(ctx, read)
					if err != nil {
						return false, nil, err
					}
					if box == nil {
						return false, nil, &family.Error{Kind: family.NotFound, Detail: "the shared platform was not created yet"}
					}
					if _, err := c.sharedInstance(ctx, read, box.ID); err != nil {
						return false, nil, err
					}
					has, err := now(ctx, read, box.ID)
					if err != nil {
						return false, nil, err
					}
					if has != in.Has {
						return false, nil, errors.New("the automatic start is not as the screen showed: open its page again")
					}
					run.SetNote("box", box.ID)
					return true, nil, nil
				}),
			c.cloudStep(did, waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					box := run.Note("box")
					if want == nil {
						gone, err := g.RemoveSchedule(ctx, write, gcp.Program{Box: box, Name: platformStart, Region: platformRegion, Labels: labels})
						return gone, nil, err
					}
					ready, err := g.EnsureStart(ctx, write, gcp.Shutdown{Box: box, Region: platformRegion, Name: platformStart,
						Instance: instanceName(), When: want.cron(), Zone: platformZone, Mark: cloud.Mark(labels)}, platformStop)
					return ready, []task.Item{{Name: platformStart, Kind: cloud.ScheduledJob}}, err
				}),
			c.cloudStep("Read the platform back, as its screen will", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					has, err := now(ctx, read, run.Note("box"))
					if err != nil {
						return false, nil, err
					}
					if want == nil && has != "" || want != nil && has != want.cron() {
						return false, nil, nil
					}
					return true, []task.Item{{Name: "Shared platform", Kind: "platform", Link: "/console/platform"}}, nil
				}),
		}
		return plan, nil
	}}
}
