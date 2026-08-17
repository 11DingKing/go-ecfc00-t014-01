package app

import (
	"testing"
	"time"

	"github.com/hualong/patrol/internal/domain"
)

// routeWaypoints is a short east-west prescribed line used by the 漏巡 tests.
func routeWaypoints() []domain.Waypoint {
	return []domain.Waypoint{{Lat: 38.0, Lng: 100.0}, {Lat: 38.0, Lng: 100.01}}
}

// startedTask dispatches, accepts and starts a task so it is in progress.
func startedTask(t *testing.T, svc *Service, id string) *domain.Task {
	t.Helper()
	task := &domain.Task{
		ID: id, GroupID: "G1", VehicleID: "V1",
		Route: domain.Route{Waypoints: routeWaypoints()},
	}
	if err := svc.DispatchTask(task); err != nil {
		t.Fatalf("dispatch %s: %v", id, err)
	}
	if err := svc.AcceptTask(id); err != nil {
		t.Fatalf("accept %s: %v", id, err)
	}
	if err := svc.StartTask(id); err != nil {
		t.Fatalf("start %s: %v", id, err)
	}
	return task
}

// TestOffRouteExcursionStillJudgedMissed describes the expected 漏巡 behaviour
// when a patrol leaves the prescribed line and then comes back onto it.
//
// Input: an in-progress patrol uploads three track points in order — on route,
// about 66m north of the route (an off-route excursion beyond the 50m
// tolerance), and back on route again. Then the background missed-patrol scan
// runs.
//
// Expected output: the task's recorded deviation keeps the worst value seen
// during the whole patrol (>50m), the scan flags the task as missed (漏巡), and
// every uploaded track point is still stored.
func TestOffRouteExcursionStillJudgedMissed(t *testing.T) {
	svc, _ := newService(t)
	base := mustTime("2026-08-16T09:00:00Z")
	startedTask(t, svc, "EXC-1")

	points := []domain.TrackPoint{
		{Lat: 38.0, Lng: 100.002, Time: base},                      // on route
		{Lat: 38.0006, Lng: 100.005, Time: base.Add(time.Minute)},  // ~66m off route
		{Lat: 38.0, Lng: 100.008, Time: base.Add(2 * time.Minute)}, // back on route
	}
	for i, p := range points {
		if err := svc.AddTrack("EXC-1", p); err != nil {
			t.Fatalf("track %d: %v", i, err)
		}
	}

	task := svc.Task("EXC-1")
	if len(task.Track) != 3 {
		t.Fatalf("expected 3 stored track points, got %d", len(task.Track))
	}
	if task.Deviation <= domain.MaxRouteDeviation {
		t.Fatalf("expected the worst deviation of the whole patrol to stay above %.0fm, got %.2fm",
			domain.MaxRouteDeviation, task.Deviation)
	}

	if missed := svc.MarkMissedPatrols(); missed != 1 {
		t.Fatalf("expected 1 patrol flagged as missed, got %d", missed)
	}
	if got := svc.Task("EXC-1").Status; got != domain.TaskStatusMissed {
		t.Fatalf("expected status %s after the off-route excursion, got %s",
			domain.TaskStatusMissed, got)
	}
}

// TestFullyOnRoutePatrolCompletes keeps the ordinary path covered: a patrol that
// never leaves the tolerance must stay in progress, must not be flagged by the
// scan, and must be completable.
func TestFullyOnRoutePatrolCompletes(t *testing.T) {
	svc, _ := newService(t)
	base := mustTime("2026-08-16T09:00:00Z")
	startedTask(t, svc, "EXC-2")

	for i, p := range []domain.TrackPoint{
		{Lat: 38.0, Lng: 100.002, Time: base},
		{Lat: 38.00005, Lng: 100.005, Time: base.Add(time.Minute)},
		{Lat: 38.0, Lng: 100.009, Time: base.Add(2 * time.Minute)},
	} {
		if err := svc.AddTrack("EXC-2", p); err != nil {
			t.Fatalf("track %d: %v", i, err)
		}
	}

	if dev := svc.Task("EXC-2").Deviation; dev > domain.MaxRouteDeviation {
		t.Fatalf("expected deviation within %.0fm, got %.2fm", domain.MaxRouteDeviation, dev)
	}
	if missed := svc.MarkMissedPatrols(); missed != 0 {
		t.Fatalf("expected no missed patrol, got %d", missed)
	}
	if err := svc.CompleteTask("EXC-2"); err != nil {
		t.Fatalf("complete: %v", err)
	}
	if got := svc.Task("EXC-2").Status; got != domain.TaskStatusCompleted {
		t.Fatalf("expected status %s, got %s", domain.TaskStatusCompleted, got)
	}
}
