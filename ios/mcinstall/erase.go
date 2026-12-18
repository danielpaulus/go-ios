package mcinstall

import (
	"fmt"
	"io"

	"github.com/danielpaulus/go-ios/ios"
	"github.com/danielpaulus/go-ios/ios/golog"
)

// EraseOptions changes what EraseWithOptions removes and how the device starts up afterwards.
// The zero value does the same as Erase.
type EraseOptions struct {
	// DeleteDataPlan also removes the eSIM, which is kept by default.
	DeleteDataPlan bool
	// SkipProximitySetup skips the offer to set the device up from another one nearby.
	SkipProximitySetup bool
}

// Erase tells a device to remove all apps and settings. You need to activate it afterwards.
// Be careful with this if you do not have a backup!
func Erase(device ios.DeviceEntry) error {
	return EraseWithOptions(device, EraseOptions{})
}

// EraseWithOptions is Erase with a choice of what happens to the eSIM and during setup.
func EraseWithOptions(device ios.DeviceEntry, options EraseOptions) error {
	conn, err := New(device)
	if err != nil {
		return err
	}
	defer conn.Close()
	golog.Info("start erasing", "module", logModule, "udid", device.Properties.SerialNumber)
	golog.Debug("send flush request", "module", logModule, "udid", device.Properties.SerialNumber)
	_, err = check(conn.sendAndReceive(request("Flush")))
	if err != nil {
		return err
	}
	golog.Debug("get cloud config", "module", logModule, "udid", device.Properties.SerialNumber)
	config, err := check(conn.sendAndReceive(request("GetCloudConfiguration")))
	if err != nil {
		return err
	}
	golog.Debug("got cloud config", "module", logModule, "udid", device.Properties.SerialNumber, "config", config)

	golog.Debug("send erase request", "module", logModule, "udid", device.Properties.SerialNumber)
	_, err = check(conn.sendAndReceive(eraseRequest(options)))
	if err != nil && err != io.EOF {
		return err
	}
	golog.Info("device should be rebooting now", "module", logModule, "udid", device.Properties.SerialNumber)
	return nil
}

func eraseRequest(options EraseOptions) map[string]interface{} {
	req := map[string]interface{}{
		"RequestType":      "EraseDevice",
		"PreserveDataPlan": 1,
	}
	if options.DeleteDataPlan {
		req["PreserveDataPlan"] = false
	}
	if options.SkipProximitySetup {
		req["DisallowProximitySetup"] = true
	}
	return req
}

func check(request map[string]interface{}, err error) (map[string]interface{}, error) {
	if err != nil {
		return map[string]interface{}{}, err
	}
	if !checkStatus(request) {
		return map[string]interface{}{}, fmt.Errorf("failed command: %v", request)
	}
	return request, nil
}
