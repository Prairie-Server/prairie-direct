// Package main builds the C ABI of the prairiedirect facade as a c-archive
// (go build -buildmode=c-archive ./cabi). The Apple slices ship it.
//
// Conventions, the same for every export:
//
//   - A client is a uintptr_t handle from prairiedirect_new; 0 is never valid.
//   - A function that can fail returns a char* error and NULL on success. The
//     error is JSON, {"code":"<code>","detail":"<detail>"}, with no detail member
//     when there is none; the codes are stale, closed, plan_not_runnable,
//     invalid_argument, not_ready, cancelled and internal. A result string comes
//     back through a char** out-parameter.
//   - Every returned char* is allocated by this library. Free it with
//     prairiedirect_free, and nothing else.
//   - Strings in are NUL-terminated UTF-8 and stay the caller's.
//   - There are no callbacks. SetTrustVerifier is Android only and takes a
//     callback, so it has no export.
package main

/*
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
*/
import "C"

import (
	"encoding/json"
	"sync"
	"unsafe"

	"github.com/prairie-server/prairie-direct/prairiedirect"
)

// nodeKeyLen is the length of the node private key the facade holds.
const nodeKeyLen = 32

var (
	mu      sync.Mutex
	clients = map[uintptr]*prairiedirect.Client{}
	issued  uintptr // the last handle handed out
)

// fixed returns the error JSON for a code and a fixed detail, the shape the
// facade's own errors have.
func fixed(code, detail string) string {
	b, _ := json.Marshal(struct {
		Code   string `json:"code"`
		Detail string `json:"detail,omitempty"`
	}{code, detail})
	return string(b)
}

// get returns the client for h, or the error JSON that says why there is none:
// a handle that was issued and is gone is closed, any other is invalid.
func get(h C.uintptr_t) (*prairiedirect.Client, string) { return lookup(h, false) }

// lookup finds h under one lock. With retire it also removes the handle in the
// same critical section, so two closes cannot both get the client.
func lookup(h C.uintptr_t, retire bool) (*prairiedirect.Client, string) {
	mu.Lock()
	defer mu.Unlock()
	if c, ok := clients[uintptr(h)]; ok {
		if retire {
			delete(clients, uintptr(h))
		}
		return c, ""
	}
	if h != 0 && uintptr(h) <= issued {
		return nil, fixed("closed", "")
	}
	return nil, fixed("invalid_argument", "unknown handle")
}

// errText returns the C error for err: NULL for nil.
func errText(err error) *C.char {
	if err == nil {
		return nil
	}
	return C.CString(err.Error())
}

//export prairiedirect_free
func prairiedirect_free(p unsafe.Pointer) { C.free(p) }

//export prairiedirect_new
func prairiedirect_new(baseURL, deviceID *C.char, nodeKey *C.uchar, nodeKeyN C.int, out *C.uintptr_t) *C.char {
	if out == nil {
		return C.CString(fixed("invalid_argument", "out is NULL"))
	}
	cfg := &prairiedirect.Config{BaseURL: C.GoString(baseURL), DeviceID: C.GoString(deviceID)}
	if nodeKey != nil && nodeKeyN > 0 {
		cfg.NodeKey = C.GoBytes(unsafe.Pointer(nodeKey), nodeKeyN)
	}
	c, err := prairiedirect.New(cfg)
	if err != nil {
		return errText(err)
	}
	mu.Lock()
	issued++
	clients[issued] = c
	*out = C.uintptr_t(issued)
	mu.Unlock()
	return nil
}

//export prairiedirect_set_capability
func prairiedirect_set_capability(h C.uintptr_t, doc *C.char) *C.char {
	c, msg := get(h)
	if c == nil {
		return C.CString(msg)
	}
	return errText(c.SetCapability(C.GoString(doc)))
}

//export prairiedirect_set_connection_path
func prairiedirect_set_connection_path(h C.uintptr_t, path *C.char) {
	if c, _ := get(h); c != nil {
		c.SetConnectionPath(C.GoString(path))
	}
}

//export prairiedirect_set_local_route
func prairiedirect_set_local_route(h C.uintptr_t, active C.int) {
	if c, _ := get(h); c != nil {
		c.SetLocalRoute(active != 0)
	}
}

//export prairiedirect_set_background_media
func prairiedirect_set_background_media(h C.uintptr_t, playing C.bool) {
	if c, _ := get(h); c != nil {
		c.SetBackgroundMedia(bool(playing))
	}
}

//export prairiedirect_set_ticket
func prairiedirect_set_ticket(h C.uintptr_t, enrollID, ticket *C.char, expiresAtUnixMs C.longlong) *C.char {
	c, msg := get(h)
	if c == nil {
		return C.CString(msg)
	}
	return errText(c.SetTicket(C.GoString(enrollID), C.GoString(ticket), int64(expiresAtUnixMs)))
}

//export prairiedirect_enroll_failed
func prairiedirect_enroll_failed(h C.uintptr_t, enrollID, code *C.char) *C.char {
	c, msg := get(h)
	if c == nil {
		return C.CString(msg)
	}
	return errText(c.EnrollFailed(C.GoString(enrollID), C.GoString(code)))
}

//export prairiedirect_note_intent
func prairiedirect_note_intent(h C.uintptr_t, kind *C.char) {
	if c, _ := get(h); c != nil {
		c.NoteIntent(C.GoString(kind))
	}
}

// prairiedirect_media_transport returns TransportAdvice JSON through out. call_id
// names the call for prairiedirect_cancel.
//
//export prairiedirect_media_transport
func prairiedirect_media_transport(h C.uintptr_t, callID C.longlong, out **C.char) *C.char {
	if out == nil {
		return C.CString(fixed("invalid_argument", "out is NULL"))
	}
	c, msg := get(h)
	if c == nil {
		return C.CString(msg)
	}
	advice, err := c.MediaTransport(int64(callID))
	if err != nil {
		return errText(err)
	}
	*out = C.CString(advice)
	return nil
}

// prairiedirect_cancel ends the call that holds call_id, or the call that starts with
// it next.
//
//export prairiedirect_cancel
func prairiedirect_cancel(h C.uintptr_t, callID C.longlong) {
	if c, _ := get(h); c != nil {
		c.Cancel(int64(callID))
	}
}

// prairiedirect_stage_plan takes playback_plan JSON and MediaAuthorization JSON and
// returns PlanRoute JSON through out, with the handle that the next three calls
// take. Nothing serves until prairiedirect_activate_plan.
//
//export prairiedirect_stage_plan
func prairiedirect_stage_plan(h C.uintptr_t, callID C.longlong, plan, authorization *C.char, out **C.char) *C.char {
	if out == nil {
		return C.CString(fixed("invalid_argument", "out is NULL"))
	}
	c, msg := get(h)
	if c == nil {
		return C.CString(msg)
	}
	route, err := c.StagePlan(int64(callID), C.GoString(plan), C.GoString(authorization))
	if err != nil {
		return errText(err)
	}
	*out = C.CString(route)
	return nil
}

//export prairiedirect_activate_plan
func prairiedirect_activate_plan(h C.uintptr_t, handle *C.char) *C.char {
	c, msg := get(h)
	if c == nil {
		return C.CString(msg)
	}
	return errText(c.ActivatePlan(C.GoString(handle)))
}

//export prairiedirect_update_authorization
func prairiedirect_update_authorization(h C.uintptr_t, handle, authorization *C.char) *C.char {
	c, msg := get(h)
	if c == nil {
		return C.CString(msg)
	}
	return errText(c.UpdateAuthorization(C.GoString(handle), C.GoString(authorization)))
}

//export prairiedirect_discard_plan
func prairiedirect_discard_plan(h C.uintptr_t, handle *C.char) {
	if c, _ := get(h); c != nil {
		c.DiscardPlan(C.GoString(handle))
	}
}

//export prairiedirect_close_plan
func prairiedirect_close_plan(h C.uintptr_t, handle *C.char) {
	if c, _ := get(h); c != nil {
		c.ClosePlan(C.GoString(handle))
	}
}

// prairiedirect_dismiss_action retires one pending action. plan_id is "" for the whole
// action, or names one plan of a reopen_plans action.
//
//export prairiedirect_dismiss_action
func prairiedirect_dismiss_action(h C.uintptr_t, actionID, planID *C.char) *C.char {
	c, msg := get(h)
	if c == nil {
		return C.CString(msg)
	}
	return errText(c.DismissAction(C.GoString(actionID), C.GoString(planID)))
}

//export prairiedirect_open_probe
func prairiedirect_open_probe(h C.uintptr_t, callID, sizeBytes C.longlong, authorization *C.char, out **C.char) *C.char {
	if out == nil {
		return C.CString(fixed("invalid_argument", "out is NULL"))
	}
	c, msg := get(h)
	if c == nil {
		return C.CString(msg)
	}
	route, err := c.OpenProbe(int64(callID), int64(sizeBytes), C.GoString(authorization))
	if err != nil {
		return errText(err)
	}
	*out = C.CString(route)
	return nil
}

//export prairiedirect_sample_failed
func prairiedirect_sample_failed(h C.uintptr_t, sampleID *C.char) *C.char {
	c, msg := get(h)
	if c == nil {
		return C.CString(msg)
	}
	return errText(c.SampleFailed(C.GoString(sampleID)))
}

//export prairiedirect_record_reading
func prairiedirect_record_reading(h C.uintptr_t, reading *C.char) *C.char {
	c, msg := get(h)
	if c == nil {
		return C.CString(msg)
	}
	return errText(c.RecordReading(C.GoString(reading)))
}

// prairiedirect_speed_comparison returns Comparison JSON, or NULL for a handle
// that is not open.
//
//export prairiedirect_speed_comparison
func prairiedirect_speed_comparison(h C.uintptr_t) *C.char {
	c, _ := get(h)
	if c == nil {
		return nil
	}
	return C.CString(c.SpeedComparison())
}

// prairiedirect_status returns Status JSON, or NULL for a handle that is not open.
//
//export prairiedirect_status
func prairiedirect_status(h C.uintptr_t) *C.char {
	c, _ := get(h)
	if c == nil {
		return nil
	}
	return C.CString(c.Status())
}

//export prairiedirect_wait_change
func prairiedirect_wait_change(h C.uintptr_t, timeoutMs C.longlong, generation *C.longlong) *C.char {
	if generation == nil {
		return C.CString(fixed("invalid_argument", "generation is NULL"))
	}
	c, msg := get(h)
	if c == nil {
		return C.CString(msg)
	}
	g, err := c.WaitChange(int64(timeoutMs))
	if err != nil {
		return errText(err)
	}
	*generation = C.longlong(g)
	return nil
}

// prairiedirect_close closes the client and retires its handle.
//
//export prairiedirect_close
func prairiedirect_close(h C.uintptr_t) *C.char {
	c, msg := lookup(h, true)
	if c == nil {
		return C.CString(msg)
	}
	return errText(c.Close())
}

// prairiedirect_node_key copies the 32-byte node private key into out, which
// holds at least 32 bytes, and returns 32. It returns 0 when the handle is not
// open or the client holds no key.
//
//export prairiedirect_node_key
func prairiedirect_node_key(h C.uintptr_t, out *C.uchar) C.int {
	c, _ := get(h)
	if c == nil {
		return 0
	}
	key := c.NodeKey()
	if len(key) != nodeKeyLen || out == nil {
		return 0
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(out)), nodeKeyLen), key)
	return nodeKeyLen
}

//export prairiedirect_set_platform
func prairiedirect_set_platform(state *C.char) { prairiedirect.SetPlatform(C.GoString(state)) }

// main is required by -buildmode=c-archive and never runs.
func main() {}
