package collector

import (
	"errors"
	"time"

	"fronius-dashboard/internal/fronius"
	"fronius-dashboard/internal/store"
)

func statusOf(live fronius.Live, err error, now time.Time) store.Status {
	if err == nil {
		return store.Status{Time: now, State: store.StateOnline, StatusCode: live.StatusCode, ErrorCode: live.ErrorCode}
	}
	if device, ok := errors.AsType[*fronius.StatusError](err); ok {
		return store.Status{Time: now, State: store.StateDeviceError, APICode: &device.Code}
	}
	return store.Status{Time: now, State: store.StateUnreachable}
}
