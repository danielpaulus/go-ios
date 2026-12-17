package mcinstall

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEraseRequest(t *testing.T) {
	tests := []struct {
		name     string
		options  EraseOptions
		expected map[string]interface{}
	}{
		{
			"default keeps the data plan",
			EraseOptions{},
			map[string]interface{}{"RequestType": "EraseDevice", "PreserveDataPlan": 1},
		},
		{
			"delete the data plan",
			EraseOptions{DeleteDataPlan: true},
			map[string]interface{}{"RequestType": "EraseDevice", "PreserveDataPlan": false},
		},
		{
			"skip proximity setup",
			EraseOptions{SkipProximitySetup: true},
			map[string]interface{}{"RequestType": "EraseDevice", "PreserveDataPlan": 1, "DisallowProximitySetup": true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, eraseRequest(tt.options))
		})
	}
}
