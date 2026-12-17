package diagnostics

import "strings"

// Parts has the serial numbers and self-checks of a device's replaceable parts, as the device
// reports them. What a device does not report stays empty or nil, which says nothing about the part.
type Parts struct {
	Battery         string `json:",omitempty"`
	Display         string `json:",omitempty"`
	CoverGlass      string `json:",omitempty"`
	RearCamera      string `json:",omitempty"`
	UltraWideCamera string `json:",omitempty"`
	TelephotoCamera string `json:",omitempty"`
	FrontCamera     string `json:",omitempty"`
	FaceIDCamera    string `json:",omitempty"`
	FaceIDProjector string `json:",omitempty"`

	RearCameraValidation  string `json:",omitempty"`
	FrontCameraValidation string `json:",omitempty"`
	// FaceIDSelfTestResult is 0 for a pass. What other values mean is not documented.
	FaceIDSelfTestResult     *uint64 `json:",omitempty"`
	FaceIDFactoryDataIsValid *bool   `json:",omitempty"`
}

// cameraClasses are the names of the camera driver, which differ between chip generations.
var cameraClasses = []string{"AppleH13CamIn", "AppleH16CamIn", "AppleH17CamIn", "AppleH10CamIn"}

// Parts reads the serial numbers and self-checks of the device's replaceable parts.
func (diagnosticsConn *Connection) Parts() (Parts, error) {
	battery, err := diagnosticsConn.entryOfClass("AppleSmartBattery")
	if err != nil {
		return Parts{}, err
	}
	var camera map[string]interface{}
	for _, class := range cameraClasses {
		camera, err = diagnosticsConn.entryOfClass(class)
		if err != nil {
			return Parts{}, err
		}
		if len(camera) > 0 {
			break
		}
	}
	faceID, err := diagnosticsConn.entryOfClass("ApplePearlSEPDriver")
	if err != nil {
		return Parts{}, err
	}
	display, err := diagnosticsConn.entryOfClass("AppleCLCD2")
	if err != nil {
		return Parts{}, err
	}
	req := newIORegistryRequest()
	req.addName("product")
	product, err := diagnosticsConn.entry(req)
	if err != nil {
		return Parts{}, err
	}
	return partsFromEntries(battery, camera, faceID, display, product), nil
}

func partsFromEntries(battery, camera, faceID, display, product map[string]interface{}) Parts {
	parts := Parts{
		Battery:               text(battery["Serial"]),
		Display:               firstCode(display["Panel_ID"]),
		CoverGlass:            firstCode(product["coverglass-serial-number"]),
		RearCamera:            text(camera["BackCameraModuleSerialNumString"]),
		UltraWideCamera:       text(camera["BackSuperWideCameraModuleSerialNumString"]),
		TelephotoCamera:       text(camera["BackTeleCameraModuleSerialNumString"]),
		FrontCamera:           text(camera["FrontCameraModuleSerialNumString"]),
		FaceIDCamera:          text(camera["FrontIRCameraModuleSerialNumString"]),
		FaceIDProjector:       text(camera["FrontIRStructuredLightProjectorSerialNumString"]),
		RearCameraValidation:  text(camera["CmClValidationStatus"]),
		FrontCameraValidation: text(camera["FCClValidationStatus"]),
	}
	if parts.Display == "" {
		parts.Display = firstCode(product["raw-panel-serial-number"])
	}
	if result, ok := faceID["PearlSelfTestResult"].(uint64); ok {
		parts.FaceIDSelfTestResult = &result
	}
	if valid, ok := faceID["FDRValidated"].(bool); ok {
		parts.FaceIDFactoryDataIsValid = &valid
	}
	return parts
}

// text returns a registry string, which can also be bytes with trailing zeros.
func text(value interface{}) string {
	switch v := value.(type) {
	case string:
		return v
	case []byte:
		return strings.TrimRight(string(v), "\x00")
	}
	return ""
}

// firstCode returns the part's own serial number from a value that joins several codes with plus signs.
func firstCode(value interface{}) string {
	code, _, _ := strings.Cut(text(value), "+")
	return code
}
