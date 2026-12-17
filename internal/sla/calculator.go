package sla

import (
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/abhinavxd/libredesk/internal/business_hours/models"
)

var (
	ErrInvalidSLADuration = fmt.Errorf("invalid SLA duration")
	ErrMaxIterations      = fmt.Errorf("sla: exceeded maximum iterations - check configuration")
	ErrInvalidTime        = fmt.Errorf("invalid time")
)

// CalculateDeadline computes the SLA deadline from a start time and SLA duration in minutes
// considering the provided holidays, working hours, and time zone.
func (m *Manager) CalculateDeadline(start time.Time, slaMinutes int, businessHours models.BusinessHours, timeZone string) (time.Time, error) {
	if slaMinutes <= 0 {
		return time.Time{}, ErrInvalidSLADuration
	}

	// If business is always open, return the deadline as the start time plus the SLA duration.
	if businessHours.IsAlwaysOpen {
		return start.Add(time.Duration(slaMinutes) * time.Minute), nil
	}

	// Load the specified time zone.
	loc, err := time.LoadLocation(timeZone)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid time zone %s: %v", timeZone, err)
	}

	// Convert start time to the specified time zone.
	currentTime := start.In(loc)
	remainingMinutes := slaMinutes
	maxIterations := ((slaMinutes+59)/60)*24 + 1

	// Unmarshal working hours.
	var workingHours map[string]models.WorkingHours
	if err := json.Unmarshal(businessHours.Hours, &workingHours); err != nil {
		return time.Time{}, fmt.Errorf("could not unmarshal working hours for SLA deadline calcuation: %v", err)
	}

	// Unmarshal holidays.
	var holidays = []models.Holiday{}
	if len(businessHours.Holidays) > 0 {
		if err := json.Unmarshal(businessHours.Holidays, &holidays); err != nil {
			return time.Time{}, fmt.Errorf("could not unmarshal holidays for SLA deadline calcuation: %v", err)
		}
	}

	// Create a map of holidays.
	holidaysMap := make(map[string]struct{})
	for _, holiday := range holidays {
		holidaysMap[holiday.Date] = struct{}{}
	}

	// Start one day early so an overnight interval that began yesterday still counts.
	day := time.Date(currentTime.Year(), currentTime.Month(), currentTime.Day()-1, 0, 0, 0, 0, loc)
	for iterations := 0; remainingMinutes > 0; iterations++ {
		if iterations > maxIterations {
			return time.Time{}, ErrMaxIterations
		}

		dateStr := day.Format(time.DateOnly)
		if _, isHoliday := holidaysMap[dateStr]; !isHoliday {
			dayOfWeek := day.Weekday().String()
			if workHours, exists := workingHours[dayOfWeek]; exists {
				startOfWork, err := parseTime(day, workHours.Open, loc)
				if err != nil {
					return time.Time{}, fmt.Errorf("invalid open time %s for %s: %v", workHours.Open, dayOfWeek, err)
				}
				endOfWork, err := parseTime(day, workHours.Close, loc)
				if err != nil {
					return time.Time{}, fmt.Errorf("invalid close time %s for %s: %v", workHours.Close, dayOfWeek, err)
				}
				if !endOfWork.After(startOfWork) {
					endOfWork = endOfWork.AddDate(0, 0, 1)
				}

				if endOfWork.After(currentTime) {
					workStart := currentTime
					if workStart.Before(startOfWork) {
						workStart = startOfWork
					}
					workMinutesLeft := int(endOfWork.Sub(workStart).Minutes())
					if workMinutesLeft >= remainingMinutes {
						return workStart.Add(time.Duration(remainingMinutes) * time.Minute), nil
					}
					remainingMinutes -= workMinutesLeft
				}
			}
		}

		day = day.AddDate(0, 0, 1)
	}

	return currentTime, nil
}

// parseTime parses a time string in "HH:MM" format and returns a time.Time object for the given date and location.
func parseTime(date time.Time, timeStr string, loc *time.Location) (time.Time, error) {
	// Validate timeStr is in "HH:MM" format.
	matched, err := regexp.MatchString(`^(?:[01]\d|2[0-3]):[0-5]\d$`, timeStr)
	if err != nil {
		return time.Time{}, fmt.Errorf("could not validate time string %s: %v", timeStr, err)
	}
	if !matched {
		return time.Time{}, ErrInvalidTime
	}

	parsedTime, err := time.ParseInLocation("15:04", timeStr, loc)
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(date.Year(), date.Month(), date.Day(), parsedTime.Hour(), parsedTime.Minute(), 0, 0, loc), nil
}
