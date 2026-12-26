package fronius

import (
	"context"
	"net/url"
	"time"
)

const (
	realtimeEndpoint = "GetInverterRealtimeData.cgi"
	deviceID         = "1"
)

// Live is the inverter's present state. A nil value was not reported, which is normal for power
// and AC values while the inverter is not feeding in.
type Live struct {
	Time          time.Time
	StatusCode    *int
	ErrorCode     *int
	PowerW        *float64
	ACVoltageV    *float64
	ACCurrentA    *float64
	FrequencyHz   *float64
	DCVoltageV    *float64
	DCCurrentA    *float64
	DayEnergyWh   *float64
	YearEnergyWh  *float64
	TotalEnergyWh *float64
}

// Peaks holds the highest values of the current day. A nil value was not reported.
type Peaks struct {
	Time             time.Time
	DayMaxPowerW     *float64
	DayMaxACVoltageV *float64
	DayMaxDCVoltageV *float64
}

type measurement struct {
	Value *float64
}

// Live reads the present state of the inverter.
func (c *Client) Live(ctx context.Context) (Live, error) {
	var data struct {
		PAC          measurement
		UAC          measurement
		IAC          measurement
		FAC          measurement
		UDC          measurement
		IDC          measurement
		DayEnergy    measurement `json:"DAY_ENERGY"`
		YearEnergy   measurement `json:"YEAR_ENERGY"`
		TotalEnergy  measurement `json:"TOTAL_ENERGY"`
		DeviceStatus struct {
			StatusCode *int
			ErrorCode  *int
		}
	}
	timestamp, err := c.get(ctx, realtimeEndpoint, realtimeQuery("CommonInverterData"), &data)
	if err != nil {
		return Live{}, err
	}
	return Live{
		Time:          timestamp.UTC(),
		StatusCode:    data.DeviceStatus.StatusCode,
		ErrorCode:     data.DeviceStatus.ErrorCode,
		PowerW:        data.PAC.Value,
		ACVoltageV:    data.UAC.Value,
		ACCurrentA:    data.IAC.Value,
		FrequencyHz:   data.FAC.Value,
		DCVoltageV:    data.UDC.Value,
		DCCurrentA:    data.IDC.Value,
		DayEnergyWh:   data.DayEnergy.Value,
		YearEnergyWh:  data.YearEnergy.Value,
		TotalEnergyWh: data.TotalEnergy.Value,
	}, nil
}

// Peaks reads the highest values of the current day.
func (c *Client) Peaks(ctx context.Context) (Peaks, error) {
	var data struct {
		MaxPower     measurement `json:"DAY_PMAX"`
		MaxACVoltage measurement `json:"DAY_UACMAX"`
		MaxDCVoltage measurement `json:"DAY_UDCMAX"`
	}
	timestamp, err := c.get(ctx, realtimeEndpoint, realtimeQuery("MinMaxInverterData"), &data)
	if err != nil {
		return Peaks{}, err
	}
	return Peaks{
		Time:             timestamp.UTC(),
		DayMaxPowerW:     data.MaxPower.Value,
		DayMaxACVoltageV: data.MaxACVoltage.Value,
		DayMaxDCVoltageV: data.MaxDCVoltage.Value,
	}, nil
}

func realtimeQuery(collection string) url.Values {
	return url.Values{
		"Scope":          {"Device"},
		"DeviceId":       {deviceID},
		"DataCollection": {collection},
	}
}

// Condition summarises what the inverter is doing.
type Condition string

const (
	ConditionProducing Condition = "producing"
	// ConditionIdle covers starting, standing by and sleeping.
	ConditionIdle  Condition = "idle"
	ConditionFault Condition = "fault"
)

const statusError = 10

// Errors reported on every ordinary morning and evening: too little power (306) or voltage (307) to feed in.
func isRoutineError(code int) bool { return code == 0 || code == 306 || code == 307 }

// Condition tells whether the inverter is producing, idle or faulty.
func (l Live) Condition() Condition {
	hasFault := l.ErrorCode != nil && !isRoutineError(*l.ErrorCode) || l.StatusCode != nil && *l.StatusCode == statusError
	switch {
	case hasFault:
		return ConditionFault
	case l.PowerW != nil && *l.PowerW > 0:
		return ConditionProducing
	default:
		return ConditionIdle
	}
}
