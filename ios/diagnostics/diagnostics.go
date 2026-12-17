package diagnostics

import (
	"fmt"

	ios "github.com/danielpaulus/go-ios/ios"
)

const serviceName = "com.apple.mobile.diagnostics_relay"

type Connection struct {
	deviceConn ios.DeviceConnectionInterface
	plistCodec ios.PlistCodec
}

func New(device ios.DeviceEntry) (*Connection, error) {
	deviceConn, err := ios.ConnectToService(device, serviceName)
	if err != nil {
		return &Connection{}, err
	}
	return &Connection{deviceConn: deviceConn, plistCodec: ios.NewPlistCodec()}, nil
}

func Reboot(device ios.DeviceEntry) error {
	service, err := New(device)
	if err != nil {
		return err
	}
	err = service.Reboot()
	if err != nil {
		return err
	}
	return service.Close()
}

func Shutdown(device ios.DeviceEntry) error {
	service, err := New(device)
	if err != nil {
		return err
	}
	err = service.Shutdown()
	if err != nil {
		return err
	}
	return service.Close()
}

// Battery extracts the battery ioregistry stats like Temperature, Voltage, CurrentCapacity
func (diagnosticsConn *Connection) Battery() (IORegistry, error) {
	req := newIORegistryRequest()
	req.addClass("IOPMPowerSource")
	response, err := diagnosticsConn.ioregistry(req)
	if err != nil {
		return IORegistry{}, err
	}
	battery := batteryFromBytes(response)

	// Newer devices keep some of the stats, like the temperature, in a separate entry for the pack.
	req = newIORegistryRequest()
	req.addClass("AppleSmartBatteryPack")
	response, err = diagnosticsConn.ioregistry(req)
	if err != nil {
		return IORegistry{}, err
	}
	battery.fillFrom(batteryFromBytes(response))
	return battery, nil
}

func (diagnosticsConn *Connection) Reboot() error {
	req := rebootRequest{Request: "Restart", WaitForDisconnect: true, DisplayFail: true, DisplayPass: true}
	reader := diagnosticsConn.deviceConn.Reader()
	bytes, err := diagnosticsConn.plistCodec.Encode(req)
	if err != nil {
		return err
	}
	err = diagnosticsConn.deviceConn.Send(bytes)
	if err != nil {
		return err
	}
	response, err := diagnosticsConn.plistCodec.Decode(reader)
	if err != nil {
		return err
	}
	plist, err := ios.ParsePlist(response)
	if err != nil {
		return err
	}
	if val, ok := plist["Status"]; ok {
		if statusString, yes := val.(string); yes {
			if statusString == "Success" {
				return nil
			}
		}
	}
	return fmt.Errorf("could not reboot, response: %+v", plist)
}

func (diagnosticsConn *Connection) Shutdown() error {
	req := rebootRequest{Request: "Shutdown", WaitForDisconnect: true, DisplayFail: true, DisplayPass: true}
	reader := diagnosticsConn.deviceConn.Reader()
	bytes, err := diagnosticsConn.plistCodec.Encode(req)
	if err != nil {
		return err
	}
	err = diagnosticsConn.deviceConn.Send(bytes)
	if err != nil {
		return err
	}
	response, err := diagnosticsConn.plistCodec.Decode(reader)
	if err != nil {
		return err
	}
	plist, err := ios.ParsePlist(response)
	if err != nil {
		return err
	}
	if val, ok := plist["Status"]; ok {
		if statusString, yes := val.(string); yes {
			if statusString == "Success" {
				return nil
			}
		}
	}
	return fmt.Errorf("could not shutdown, response: %+v", plist)
}

func (diagnosticsConn *Connection) AllValues() (allDiagnosticsResponse, error) {
	allReq := diagnosticsRequest{"All"}
	reader := diagnosticsConn.deviceConn.Reader()
	bytes, err := diagnosticsConn.plistCodec.Encode(allReq)
	if err != nil {
		return allDiagnosticsResponse{}, err
	}
	diagnosticsConn.deviceConn.Send(bytes)
	response, err := diagnosticsConn.plistCodec.Decode(reader)
	if err != nil {
		return allDiagnosticsResponse{}, err
	}
	return diagnosticsfromBytes(response), nil
}

func (diagnosticsConn *Connection) Close() error {
	reader := diagnosticsConn.deviceConn.Reader()
	closeReq := diagnosticsRequest{"Goodbye"}
	bytes, err := diagnosticsConn.plistCodec.Encode(closeReq)
	if err != nil {
		return err
	}
	err = diagnosticsConn.deviceConn.Send(bytes)
	if err != nil {
		return err
	}
	_, err = diagnosticsConn.plistCodec.Decode(reader)
	if err != nil {
		return err
	}
	diagnosticsConn.deviceConn.Close()
	return nil
}
