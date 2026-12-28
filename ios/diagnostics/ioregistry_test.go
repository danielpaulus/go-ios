package diagnostics

import (
	"testing"

	"github.com/danielpaulus/go-ios/ios"
	"github.com/stretchr/testify/assert"
)

func response(registry map[string]interface{}) []byte {
	return ios.ToPlistBytes(map[string]interface{}{
		"Status":      "Success",
		"Diagnostics": map[string]interface{}{"IORegistry": registry},
	})
}

func TestBatteryReadsNestedValues(t *testing.T) {
	battery := batteryFromBytes(response(map[string]interface{}{
		"CycleCount": 147,
		"Voltage":    4399,
		"BatteryData": map[string]interface{}{
			"DesignCapacity":        3329,
			"NominalChargeCapacity": 3352,
			// An int here, although the top level has a bool by the same name.
			"FullyCharged": 0,
		},
	}))
	battery.fillFrom(batteryFromBytes(response(map[string]interface{}{
		"BatteryData": map[string]interface{}{
			"CycleCount":          1,
			"Temperature":         3700,
			"AppleRawMaxCapacity": 3397,
		},
	})))

	assert.Equal(t, IORegistry{
		CycleCount:            147,
		Voltage:               4399,
		DesignCapacity:        3329,
		NominalChargeCapacity: 3352,
		Temperature:           3700,
		AppleRawMaxCapacity:   3397,
	}, battery)
}

func TestBatteryPrefersTopLevelValues(t *testing.T) {
	battery := batteryFromBytes(response(map[string]interface{}{
		"DesignCapacity": 3000,
		"BatteryData":    map[string]interface{}{"DesignCapacity": 1},
	}))

	assert.Equal(t, uint64(3000), battery.DesignCapacity)
}

func TestEntryFromBytes(t *testing.T) {
	entry, err := entryFromBytes(response(map[string]interface{}{"FDRValidated": true}))
	assert.NoError(t, err)
	assert.Equal(t, map[string]interface{}{"FDRValidated": true}, entry)

	// A model without the entry answers with success and no registry.
	entry, err = entryFromBytes(ios.ToPlistBytes(map[string]interface{}{"Status": "Success"}))
	assert.NoError(t, err)
	assert.Empty(t, entry)

	_, err = entryFromBytes(ios.ToPlistBytes(map[string]interface{}{"Status": "Failure"}))
	assert.Error(t, err)
}

func TestPartsFromEntries(t *testing.T) {
	parts := partsFromEntries(
		map[string]interface{}{"Serial": "BATTERY"},
		map[string]interface{}{
			"BackCameraModuleSerialNumString":  "REAR",
			"FrontCameraModuleSerialNumString": "FRONT",
			"CmClValidationStatus":             "Pass",
		},
		map[string]interface{}{"PearlSelfTestResult": uint64(0), "FDRValidated": false},
		map[string]interface{}{"Panel_ID": "PANEL+A+B"},
		map[string]interface{}{"coverglass-serial-number": []byte("GLASS+A\x00\x00")},
	)

	selfTest, validated := uint64(0), false
	assert.Equal(t, Parts{
		Battery:                  "BATTERY",
		RearCamera:               "REAR",
		FrontCamera:              "FRONT",
		RearCameraValidation:     "Pass",
		FaceIDSelfTestResult:     &selfTest,
		FaceIDFactoryDataIsValid: &validated,
		Display:                  "PANEL",
		CoverGlass:               "GLASS",
	}, parts)
}

func TestPartsLeavesOutWhatTheDeviceDoesNotReport(t *testing.T) {
	parts := partsFromEntries(nil, nil, nil, nil, map[string]interface{}{
		"raw-panel-serial-number": []byte("PANEL+A\x00"),
	})

	assert.Equal(t, Parts{Display: "PANEL"}, parts)
}
