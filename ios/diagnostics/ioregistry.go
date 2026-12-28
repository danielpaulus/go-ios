package diagnostics

import (
	"bytes"
	"fmt"

	ios "github.com/danielpaulus/go-ios/ios"
	plist "howett.net/plist"
)

type ioregistryRequest struct {
	reqMap map[string]string
}

func newIORegistryRequest() *ioregistryRequest {
	return &ioregistryRequest{map[string]string{
		"Request": "IORegistry",
	}}
}

func (req *ioregistryRequest) addPlane(plane string) {
	req.reqMap["CurrentPlane"] = plane
}

func (req *ioregistryRequest) addName(name string) {
	req.reqMap["EntryName"] = name
}

func (req *ioregistryRequest) addClass(class string) {
	req.reqMap["EntryClass"] = class
}

func (req *ioregistryRequest) encoded() ([]byte, error) {
	bt, err := ios.PlistCodec{}.Encode(req.reqMap)
	if err != nil {
		return nil, err
	}
	return bt, nil
}

// ioregistry sends req and returns the undecoded response.
func (diagnosticsConn *Connection) ioregistry(req *ioregistryRequest) ([]byte, error) {
	encoded, err := req.encoded()
	if err != nil {
		return nil, err
	}
	if err := diagnosticsConn.deviceConn.Send(encoded); err != nil {
		return nil, err
	}
	return diagnosticsConn.plistCodec.Decode(diagnosticsConn.deviceConn.Reader())
}

// entryOfClass returns the properties of the first entry of class, or none if the device has no such entry.
func (diagnosticsConn *Connection) entryOfClass(class string) (map[string]interface{}, error) {
	req := newIORegistryRequest()
	req.addClass(class)
	return diagnosticsConn.entry(req)
}

func (diagnosticsConn *Connection) entry(req *ioregistryRequest) (map[string]interface{}, error) {
	response, err := diagnosticsConn.ioregistry(req)
	if err != nil {
		return nil, err
	}
	return entryFromBytes(response)
}

func entryFromBytes(plistBytes []byte) (map[string]interface{}, error) {
	response, err := ios.ParsePlist(plistBytes)
	if err != nil {
		return nil, err
	}
	if response["Status"] != "Success" {
		return nil, fmt.Errorf("could not read ioregistry, status: %v", response["Status"])
	}
	diagnostics, _ := response["Diagnostics"].(map[string]interface{})
	entry, _ := diagnostics["IORegistry"].(map[string]interface{})
	return entry, nil
}

// batteryFromBytes reads the battery stats from an entry and from the BatteryData inside it,
// where newer devices keep the capacities.
func batteryFromBytes(plistBytes []byte) IORegistry {
	battery := diagnosticsfromBytes(plistBytes).Diagnostics.IORegistry
	var nested struct {
		Diagnostics struct {
			IORegistry struct {
				BatteryData IORegistry
			}
		}
	}
	_ = plist.NewDecoder(bytes.NewReader(plistBytes)).Decode(&nested)
	battery.fillFrom(nested.Diagnostics.IORegistry.BatteryData)
	return battery
}

// fillFrom takes the stats that are missing here from other.
func (registry *IORegistry) fillFrom(other IORegistry) {
	if registry.Temperature == 0 {
		registry.Temperature = other.Temperature
	}
	for _, stat := range []struct{ to, from *uint64 }{
		{&registry.DesignCapacity, &other.DesignCapacity},
		{&registry.NominalChargeCapacity, &other.NominalChargeCapacity},
		{&registry.AbsoluteCapacity, &other.AbsoluteCapacity},
		{&registry.AppleRawCurrentCapacity, &other.AppleRawCurrentCapacity},
		{&registry.AppleRawMaxCapacity, &other.AppleRawMaxCapacity},
		{&registry.CycleCount, &other.CycleCount},
	} {
		if *stat.to == 0 {
			*stat.to = *stat.from
		}
	}
}
