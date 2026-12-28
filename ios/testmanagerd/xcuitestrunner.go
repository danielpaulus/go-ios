package testmanagerd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"strings"

	"github.com/Masterminds/semver"
	"github.com/danielpaulus/go-ios/ios/afc"
	"github.com/danielpaulus/go-ios/ios/appservice"
	"github.com/danielpaulus/go-ios/ios/house_arrest"

	"github.com/danielpaulus/go-ios/ios"
	dtx "github.com/danielpaulus/go-ios/ios/dtx_codec"
	"github.com/danielpaulus/go-ios/ios/golog"
	"github.com/danielpaulus/go-ios/ios/installationproxy"
	"github.com/danielpaulus/go-ios/ios/nskeyedarchiver"
	"github.com/google/uuid"
)

type XCTestManager_IDEInterface struct {
	IDEDaemonProxy         *dtx.Channel
	testBundleReadyChannel chan dtx.Message
	testConfig             nskeyedarchiver.XCTestConfiguration
}
type XCTestManager_DaemonConnectionInterface struct {
	IDEDaemonProxy *dtx.Channel
}

func (xide XCTestManager_IDEInterface) testBundleReady() (uint64, uint64, error) {
	msg := <-xide.testBundleReadyChannel
	args := msg.Auxiliary.GetArguments()
	if len(args) < 2 {
		return 0, 0, fmt.Errorf("testBundleReady: expected at least 2 arguments, got %d", len(args))
	}

	protocolVersionBytes, ok := args[0].([]byte)
	if !ok {
		return 0, 0, fmt.Errorf("testBundleReady: protocol version argument is not a byte slice")
	}
	minimalVersionBytes, ok := args[1].([]byte)
	if !ok {
		return 0, 0, fmt.Errorf("testBundleReady: minimal version argument is not a byte slice")
	}

	protocolVersion, err := nskeyedarchiver.Unarchive(protocolVersionBytes)
	if err != nil {
		return 0, 0, fmt.Errorf("testBundleReady: cannot unarchive protocol version: %w", err)
	}
	minimalVersion, err := nskeyedarchiver.Unarchive(minimalVersionBytes)
	if err != nil {
		return 0, 0, fmt.Errorf("testBundleReady: cannot unarchive minimal version: %w", err)
	}

	if len(protocolVersion) == 0 {
		return 0, 0, fmt.Errorf("testBundleReady: protocol version payload is empty")
	}
	if len(minimalVersion) == 0 {
		return 0, 0, fmt.Errorf("testBundleReady: minimal version payload is empty")
	}

	protocolVersionValue, ok := protocolVersion[0].(uint64)
	if !ok {
		return 0, 0, fmt.Errorf("testBundleReady: protocol version is not a uint64")
	}
	minimalVersionValue, ok := minimalVersion[0].(uint64)
	if !ok {
		return 0, 0, fmt.Errorf("testBundleReady: minimal version is not a uint64")
	}

	return protocolVersionValue, minimalVersionValue, nil
}

func testRunnerReadyWithCapabilitiesConfig(testConfig nskeyedarchiver.XCTestConfiguration) dtx.MethodWithResponse {
	return func(msg dtx.Message) (interface{}, error) {
		// protocolVersion, _ := nskeyedarchiver.Unarchive(msg.Auxiliary.GetArguments()[0].([]byte))
		// nskeyedarchiver.XCTCapabilities
		response := testConfig
		// caps := protocolVersion[0].(nskeyedarchiver.XCTCapabilities)

		return response, nil
	}
}

func (xdc XCTestManager_DaemonConnectionInterface) startExecutingTestPlanWithProtocolVersion(channel *dtx.Channel, version uint64) error {
	return channel.MethodCallAsync("_IDE_startExecutingTestPlanWithProtocolVersion:", version)
}

func (xdc XCTestManager_DaemonConnectionInterface) authorizeTestSessionWithProcessID(pid uint64) (bool, error) {
	rply, err := xdc.IDEDaemonProxy.MethodCall("_IDE_authorizeTestSessionWithProcessID:", pid)
	if err != nil {
		golog.Error("authorizeTestSessionWithProcessID failed", "module", logModule, "pid", pid, "error", err)
		return false, err
	}
	returnValue := rply.Payload[0]
	var val bool
	var ok bool
	if val, ok = returnValue.(bool); !ok {
		return val, fmt.Errorf("_IDE_authorizeTestSessionWithProcessID: got wrong returnvalue: %s", rply.Payload)
	}
	golog.Debug("_IDE_authorizeTestSessionWithProcessID: reply", "module", logModule, "pid", pid, "channel_id", ideToDaemonProxyChannelName, "reply", rply)

	return val, err
}

func (xdc XCTestManager_DaemonConnectionInterface) initiateSessionWithIdentifierAndCaps(uuid uuid.UUID, caps nskeyedarchiver.XCTCapabilities) (nskeyedarchiver.XCTCapabilities, error) {
	var val nskeyedarchiver.XCTCapabilities
	var ok bool
	rply, err := xdc.IDEDaemonProxy.MethodCall("_IDE_initiateSessionWithIdentifier:capabilities:", nskeyedarchiver.NewNSUUID(uuid), caps)
	if err != nil {
		golog.Error("initiateSessionWithIdentifierAndCaps failed", "module", logModule, "channel_id", ideToDaemonProxyChannelName, "error", err)
		return val, err
	}
	returnValue := rply.Payload[0]
	if val, ok = returnValue.(nskeyedarchiver.XCTCapabilities); !ok {
		return val, fmt.Errorf("_IDE_initiateSessionWithIdentifier:capabilities: got wrong returnvalue: %s", rply.Payload)
	}
	golog.Debug("_IDE_initiateSessionWithIdentifier:capabilities: reply", "module", logModule, "channel_id", ideToDaemonProxyChannelName, "reply", rply)

	return val, err
}

func (xdc XCTestManager_DaemonConnectionInterface) initiateControlSessionWithCapabilities(caps nskeyedarchiver.XCTCapabilities) (nskeyedarchiver.XCTCapabilities, error) {
	var val nskeyedarchiver.XCTCapabilities
	var ok bool
	rply, err := xdc.IDEDaemonProxy.MethodCall("_IDE_initiateControlSessionWithCapabilities:", caps)
	if err != nil {
		golog.Error("initiateControlSessionWithCapabilities failed", "module", logModule, "channel_id", ideToDaemonProxyChannelName, "error", err)
		return val, err
	}
	returnValue := rply.Payload[0]

	if val, ok = returnValue.(nskeyedarchiver.XCTCapabilities); !ok {
		return val, fmt.Errorf("_IDE_initiateControlSessionWithCapabilities got wrong returnvalue: %s", rply.Payload)
	}
	golog.Debug("_IDE_initiateControlSessionWithCapabilities reply", "module", logModule, "channel_id", ideToDaemonProxyChannelName, "reply", rply)

	return val, err
}

func (xdc XCTestManager_DaemonConnectionInterface) initiateSessionWithIdentifier(sessionIdentifier uuid.UUID, protocolVersion uint64) (uint64, error) {
	golog.Debug("Launching init test Session", "module", logModule, "channel_id", ideToDaemonProxyChannelName)
	var val uint64
	var ok bool
	rply, err := xdc.IDEDaemonProxy.MethodCall(
		"_IDE_initiateSessionWithIdentifier:forClient:atPath:protocolVersion:",
		nskeyedarchiver.NewNSUUID(sessionIdentifier),
		"thephonedoesntcarewhatisendhereitseems",
		"/Applications/Xcode.app",
		protocolVersion)
	if err != nil {
		golog.Error("initiateSessionWithIdentifier failed", "module", logModule, "channel_id", ideToDaemonProxyChannelName, "error", err)
		return val, err
	}
	returnValue := rply.Payload[0]
	if val, ok = returnValue.(uint64); !ok {
		return 0, fmt.Errorf("initiateSessionWithIdentifier got wrong returnvalue: %s", rply.Payload)
	}
	golog.Debug("init test session reply", "module", logModule, "channel_id", ideToDaemonProxyChannelName, "reply", rply)

	return val, err
}

func (xdc XCTestManager_DaemonConnectionInterface) initiateControlSessionForTestProcessID(pid uint64, protocolVersion uint64) error {
	rply, err := xdc.IDEDaemonProxy.MethodCall("_IDE_initiateControlSessionForTestProcessID:protocolVersion:", pid, protocolVersion)
	if err != nil {
		return err
	}
	golog.Debug("initiateControlSessionForTestProcessID reply", "module", logModule, "pid", pid, "channel_id", ideToDaemonProxyChannelName, "reply", rply)
	return nil
}

func (xdc XCTestManager_DaemonConnectionInterface) initiateControlSessionWithProtocolVersion(protocolVersion uint64) (uint64, error) {
	rply, err := xdc.IDEDaemonProxy.MethodCall("_IDE_initiateControlSessionWithProtocolVersion:", protocolVersion)
	if err != nil {
		return 0, err
	}
	returnValue := rply.Payload[0]
	var val uint64
	var ok bool
	if val, ok = returnValue.(uint64); !ok {
		return val, fmt.Errorf("_IDE_initiateControlSessionWithProtocolVersion got wrong returnvalue: %s", rply.Payload)
	}
	golog.Debug("initiateControlSessionForTestProcessID reply", "module", logModule, "channel_id", ideToDaemonProxyChannelName, "reply", rply)
	return val, nil
}

func (xdc XCTestManager_DaemonConnectionInterface) initiateControlSession(pid uint64, version uint64) error {
	_, err := xdc.IDEDaemonProxy.MethodCall("_IDE_initiateControlSessionForTestProcessID:protocolVersion:", pid, version)
	return err
}

func startExecutingTestPlanWithProtocolVersion(channel *dtx.Channel, protocolVersion uint64) error {
	rply, err := channel.MethodCall("_IDE_startExecutingTestPlanWithProtocolVersion:", protocolVersion)
	if err != nil {
		return err
	}
	golog.Debug("_IDE_startExecutingTestPlanWithProtocolVersion reply", "module", logModule, "channel_id", ideToDaemonProxyChannelName, "reply", rply)
	return nil
}

const logModule = "go-ios/testmanagerd"

const ideToDaemonProxyChannelName = "dtxproxy:XCTestManager_IDEInterface:XCTestManager_DaemonConnectionInterface"

type dtxproxy struct {
	ideInterface     XCTestManager_IDEInterface
	daemonConnection XCTestManager_DaemonConnectionInterface
	IDEDaemonProxy   *dtx.Channel
	dtxConnection    *dtx.Connection
	proxyDispatcher  proxyDispatcher
}

func newDtxProxy(dtxConnection *dtx.Connection) dtxproxy {
	testBundleReadyChannel := make(chan dtx.Message, 1)
	//(xide XCTestManager_IDEInterface)
	proxyDispatcher := proxyDispatcher{testBundleReadyChannel: testBundleReadyChannel, dtxConnection: dtxConnection}
	IDEDaemonProxy := dtxConnection.RequestChannelIdentifier(ideToDaemonProxyChannelName, proxyDispatcher)
	ideInterface := XCTestManager_IDEInterface{IDEDaemonProxy: IDEDaemonProxy, testBundleReadyChannel: testBundleReadyChannel}

	return dtxproxy{
		IDEDaemonProxy:   IDEDaemonProxy,
		ideInterface:     ideInterface,
		daemonConnection: XCTestManager_DaemonConnectionInterface{IDEDaemonProxy},
		dtxConnection:    dtxConnection,
		proxyDispatcher:  proxyDispatcher,
	}
}

func newDtxProxyWithConfig(dtxConnection *dtx.Connection, testConfig nskeyedarchiver.XCTestConfiguration, testListener *TestListener) dtxproxy {
	testBundleReadyChannel := make(chan dtx.Message, 1)
	//(xide XCTestManager_IDEInterface)
	proxyDispatcher := proxyDispatcher{
		testBundleReadyChannel:          testBundleReadyChannel,
		dtxConnection:                   dtxConnection,
		testRunnerReadyWithCapabilities: testRunnerReadyWithCapabilitiesConfig(testConfig),
		testListener:                    testListener,
	}
	IDEDaemonProxy := dtxConnection.RequestChannelIdentifier(ideToDaemonProxyChannelName, proxyDispatcher)
	ideInterface := XCTestManager_IDEInterface{IDEDaemonProxy: IDEDaemonProxy, testConfig: testConfig, testBundleReadyChannel: testBundleReadyChannel}

	return dtxproxy{
		IDEDaemonProxy:   IDEDaemonProxy,
		ideInterface:     ideInterface,
		daemonConnection: XCTestManager_DaemonConnectionInterface{IDEDaemonProxy},
		dtxConnection:    dtxConnection,
		proxyDispatcher:  proxyDispatcher,
	}
}

const (
	testmanagerd      = "com.apple.testmanagerd.lockdown"
	testmanagerdiOS14 = "com.apple.testmanagerd.lockdown.secure"
	testmanagerdiOS17 = "com.apple.dt.testmanagerd.remote"
)

const testBundleSuffix = "UITests.xctrunner"

// TestConfig specifies the parameters of a test execution
type TestConfig struct {
	// The identifier of the app under test
	BundleId string
	// The identifier of the test runner. For unit tests (non-UI tests) this is also the
	// app under test (BundleId can be left empty) as the .xctest bundle is packaged into the app under test
	TestRunnerBundleId string
	// XctestConfigName is the name of the
	XctestConfigName string
	// Env is passed as environment variables to the test runner
	Env map[string]any
	// Args are passed to the test runner as launch arguments
	Args []string
	// TestsToRun specifies a list of tests that should be executed. All other tests are ignored. To execute all tests
	// pass nil.
	// The format of the values is {PRODUCT_MODULE_NAME}.{CLASS}/{METHOD} where {PRODUCT_MODULE_NAME} and {METHOD} are
	// optional. If {METHOD} is omitted, all tests of {CLASS} are executed
	TestsToRun []string
	// TestsToSkip specifies a list of tests that should be skipped. See TestsToRun for the format
	TestsToSkip []string
	// XcTest needs to be set to true if the TestRunnerBundleId is a unit test and not a UI test
	XcTest bool
	// The device on which the test is executed
	Device ios.DeviceEntry
	// The listener for receiving results
	Listener *TestListener
}

// XCTestRunOptions names the test configurations of an xctestrun file to run or to skip.
type XCTestRunOptions struct {
	OnlyTestConfigurations []string
	SkipTestConfigurations []string
}

func StartXCTestWithConfig(ctx context.Context, xctestrunFilePath string, device ios.DeviceEntry, listener *TestListener) ([]TestSuite, error) {
	return StartXCTestWithOptions(ctx, xctestrunFilePath, device, listener, XCTestRunOptions{})
}

func StartXCTestWithOptions(ctx context.Context, xctestrunFilePath string, device ios.DeviceEntry, listener *TestListener, options XCTestRunOptions) ([]TestSuite, error) {
	xctestConfigurations, err := parseSelectedConfigurations(xctestrunFilePath, options)
	if err != nil {
		return nil, fmt.Errorf("error parsing xctestrun file: %w", err)
	}
	installedApps := getUserInstalledApps(err, device)
	var xcTestTargets []TestConfig
	for _, xctestSpecification := range xctestConfigurations {
		for i, r := range xctestSpecification.TestTargets {
			tc, err := r.buildTestConfig(device, listener, installedApps)
			if err != nil {
				return nil, fmt.Errorf("building test config at index %d: %w", i, err)
			}
			xcTestTargets = append(xcTestTargets, tc)
		}
	}

	var results []TestSuite
	var targetErrors []error
	for _, target := range xcTestTargets {
		listener.reset()
		suites, err := RunTestWithConfig(ctx, target)
		if err != nil {
			targetErrors = append(targetErrors, err)
		}
		results = append(results, suites...)
	}

	return results, errors.Join(targetErrors...)
}

func RunTestWithConfig(ctx context.Context, testConfig TestConfig) ([]TestSuite, error) {
	if len(testConfig.TestRunnerBundleId) == 0 {
		return nil, fmt.Errorf("RunTestWithConfig: testConfig.TestRunnerBundleId can not be empty")
	}
	version, err := ios.GetProductVersion(testConfig.Device)
	if err != nil {
		return make([]TestSuite, 0), fmt.Errorf("RunXCUIWithBundleIdsCtx: cannot determine iOS version: %w", err)
	}

	if version.LessThan(ios.IOS14()) {
		golog.Debug("iOS version detected, running with ios11 support", "module", logModule, "udid", testConfig.Device.Properties.SerialNumber, "version", version)
		return runXCUIWithBundleIdsXcode11Ctx(ctx, testConfig, version)
	}

	if version.LessThan(ios.IOS17()) {
		golog.Debug("iOS version detected, running with ios14 support", "module", logModule, "udid", testConfig.Device.Properties.SerialNumber, "version", version)
		return runXUITestWithBundleIdsXcode12Ctx(ctx, testConfig, version)
	}

	golog.Debug("iOS version detected, running with ios17 support", "module", logModule, "udid", testConfig.Device.Properties.SerialNumber, "version", version)
	return runXUITestWithBundleIdsXcode15Ctx(ctx, testConfig, version)
}

func runXUITestWithBundleIdsXcode15Ctx(
	ctx context.Context,
	config TestConfig,
	version *semver.Version,
) ([]TestSuite, error) {
	conn1, err := dtx.NewTunnelConnection(config.Device, testmanagerdiOS17)
	if err != nil {
		return make([]TestSuite, 0), fmt.Errorf("runXUITestWithBundleIdsXcode15Ctx: cannot create a tunnel connection to testmanagerd: %w", err)
	}
	defer conn1.Close()

	conn2, err := dtx.NewTunnelConnection(config.Device, testmanagerdiOS17)
	if err != nil {
		return make([]TestSuite, 0), fmt.Errorf("runXUITestWithBundleIdsXcode15Ctx: cannot create a tunnel connection to testmanagerd: %w", err)
	}
	defer conn2.Close()

	installationProxy, err := installationproxy.New(config.Device)
	if err != nil {
		return make([]TestSuite, 0), fmt.Errorf("runXUITestWithBundleIdsXcode15Ctx: cannot connect to installation proxy: %w", err)
	}
	defer installationProxy.Close()
	apps, err := installationProxy.BrowseUserApps()
	if err != nil {
		return make([]TestSuite, 0), fmt.Errorf("runXUITestWithBundleIdsXcode15Ctx: cannot browse user apps: %w", err)
	}

	testAppInfo, err := getappInfo(config.TestRunnerBundleId, apps)
	if err != nil {
		return make([]TestSuite, 0), fmt.Errorf("runXUITestWithBundleIdsXcode15Ctx: cannot get test app information: %w", err)
	}

	info := testInfo{
		testApp: testAppInfo,
	}

	if config.BundleId != "" {
		appInfo, err := getappInfo(config.BundleId, apps)
		if err != nil {
			return make([]TestSuite, 0), fmt.Errorf("runXUITestWithBundleIdsXcode15Ctx: cannot get app information: %w", err)
		}

		info.targetApp = appInfo
	}

	testSessionID := uuid.New()
	testconfig := createTestConfig(info, testSessionID, config.XctestConfigName, config.TestsToRun, config.TestsToSkip, config.XcTest, version)
	ideDaemonProxy1 := newDtxProxyWithConfig(conn1, testconfig, config.Listener)

	localCaps := nskeyedarchiver.XCTCapabilities{CapabilitiesDictionary: map[string]interface{}{
		"XCTIssue capability":                      uint64(1),
		"daemon container sandbox extension":       uint64(1),
		"delayed attachment transfer":              uint64(1),
		"expected failure test capability":         uint64(1),
		"request diagnostics for specific devices": uint64(1),
		"skipped test capability":                  uint64(1),
		"test case run configurations":             uint64(1),
		"test iterations":                          uint64(1),
		"test timeout capability":                  uint64(1),
		"ubiquitous test identifiers":              uint64(1),
	}}
	receivedCaps, err := ideDaemonProxy1.daemonConnection.initiateSessionWithIdentifierAndCaps(testSessionID, localCaps)
	if err != nil {
		return make([]TestSuite, 0), fmt.Errorf("runXUITestWithBundleIdsXcode15Ctx: cannot initiate a IDE session: %w", err)
	}
	golog.Info("got capabilities", "module", logModule, "udid", config.Device.Properties.SerialNumber, "receivedCaps", receivedCaps)

	appserviceConn, err := appservice.New(config.Device)
	if err != nil {
		return make([]TestSuite, 0), fmt.Errorf("runXUITestWithBundleIdsXcode15Ctx: cannot connect to app service: %w", err)
	}
	defer appserviceConn.Close()

	testRunnerLaunch, err := startTestRunner17(appserviceConn, config.TestRunnerBundleId, strings.ToUpper(testSessionID.String()), info.testApp.path+"/PlugIns/"+config.XctestConfigName, config.Args, config.Env, config.XcTest)
	if err != nil {
		return make([]TestSuite, 0), fmt.Errorf("runXUITestWithBundleIdsXcode15Ctx: cannot start test runner: %w", err)
	}

	defer testRunnerLaunch.Close()
	go func() {
		_, err := io.Copy(config.Listener.logWriter, testRunnerLaunch)
		if err != nil {
			golog.Warn("copying stdout failed", "module", logModule, "udid", config.Device.Properties.SerialNumber, "error", err)
		}
	}()

	ideDaemonProxy2 := newDtxProxyWithConfig(conn2, testconfig, config.Listener)
	caps, err := ideDaemonProxy2.daemonConnection.initiateControlSessionWithCapabilities(nskeyedarchiver.XCTCapabilities{CapabilitiesDictionary: map[string]interface{}{}})
	if err != nil {
		return make([]TestSuite, 0), fmt.Errorf("runXUITestWithBundleIdsXcode15Ctx: cannot initiate a control session with capabilities: %w", err)
	}
	golog.Info("got capabilities", "module", logModule, "udid", config.Device.Properties.SerialNumber, "caps", caps)
	authorized, err := ideDaemonProxy2.daemonConnection.authorizeTestSessionWithProcessID(uint64(testRunnerLaunch.Pid))
	if err != nil {
		return make([]TestSuite, 0), fmt.Errorf("runXUITestWithBundleIdsXcode15Ctx: cannot authorize test session: %w", err)
	}
	golog.Info("authorized", "module", logModule, "udid", config.Device.Properties.SerialNumber, "pid", testRunnerLaunch.Pid, "authorized", authorized)

	ideInterfaceChannel := ideDaemonProxy1.dtxConnection.ForChannelRequest(proxyDispatcher{id: "dtxproxy:XCTestDriverInterface:XCTestManager_IDEInterface", testListener: noopTestListener()})

	proto := uint64(36)
	err = ideDaemonProxy1.daemonConnection.startExecutingTestPlanWithProtocolVersion(ideInterfaceChannel, proto)
	if err != nil {
		return make([]TestSuite, 0), fmt.Errorf("runXUITestWithBundleIdsXcode15Ctx: cannot start executing test plan: %w", err)
	}

	select {
	case <-conn1.Closed():
		golog.Debug("conn1 closed", "module", logModule, "udid", config.Device.Properties.SerialNumber)
		if !errors.Is(conn1.Err(), dtx.ErrConnectionClosed) {
			golog.Error("conn1 closed unexpectedly", "module", logModule, "udid", config.Device.Properties.SerialNumber, "error", conn1.Err())
		}
		config.Listener.FinishWithError(errors.New("lost connection to testmanagerd. the test-runner may have been killed"))
		break
	case <-conn2.Closed():
		golog.Debug("conn2 closed", "module", logModule, "udid", config.Device.Properties.SerialNumber)
		if !errors.Is(conn2.Err(), dtx.ErrConnectionClosed) {
			golog.Error("conn2 closed unexpectedly", "module", logModule, "udid", config.Device.Properties.SerialNumber, "error", conn2.Err())
		}
		config.Listener.FinishWithError(errors.New("lost connection to testmanagerd. the test-runner may have been killed"))
		break
	case <-config.Listener.Done():
		break
	case <-ctx.Done():
		break
	}
	golog.Info("Killing test runner", "module", logModule, "udid", config.Device.Properties.SerialNumber, "pid", testRunnerLaunch.Pid)
	err = killTestRunner(appserviceConn, testRunnerLaunch.Pid)
	if err != nil {
		golog.Info("Nothing to kill, process is already dead", "module", logModule, "udid", config.Device.Properties.SerialNumber, "pid", testRunnerLaunch.Pid)
	} else {
		golog.Info("Test runner killed with success", "module", logModule, "udid", config.Device.Properties.SerialNumber)
	}

	golog.Debug("Done running test", "module", logModule, "udid", config.Device.Properties.SerialNumber)

	return config.Listener.TestSuites, config.Listener.err
}

type processKiller interface {
	KillProcess(pid int) error
}

func killTestRunner(killer processKiller, pid int) error {
	golog.Info("Killing test runner", "module", logModule, "pid", pid)
	err := killer.KillProcess(pid)
	if err != nil {
		return err
	}
	golog.Info("Test runner killed with success", "module", logModule, "pid", pid)

	return nil
}

func startTestRunner17(appserviceConn *appservice.Connection, bundleID string, sessionIdentifier string, testBundlePath string, testArgs []string, testEnv map[string]interface{}, isXCTest bool) (appservice.LaunchedAppWithStdIo, error) {
	args := []interface{}{}
	for _, arg := range testArgs {
		args = append(args, arg)
	}

	libraries := "/Developer/usr/lib/libMainThreadChecker.dylib"
	if isXCTest {
		libraries += ":/System/Developer/usr/lib/libXCTestBundleInject.dylib"
	}

	env := map[string]interface{}{
		"CA_ASSERT_MAIN_THREAD_TRANSACTIONS": "0",
		"CA_DEBUG_TRANSACTIONS":              "0",
		"DYLD_INSERT_LIBRARIES":              libraries,
		"DYLD_FRAMEWORK_PATH":                "/System/Developer/Library/Frameworks",
		"DYLD_LIBRARY_PATH":                  "/System/Developer/usr/lib",

		"MTC_CRASH_ON_REPORT":             "1",
		"NSUnbufferedIO":                  "YES",
		"OS_ACTIVITY_DT_MODE":             "YES",
		"SQLITE_ENABLE_THREAD_ASSERTIONS": "1",
		"XCTestBundlePath":                testBundlePath,
		"XCTestConfigurationFilePath":     "",
		"XCTestManagerVariant":            "DDI",
		"XCTestSessionIdentifier":         strings.ToUpper(sessionIdentifier),
	}

	if len(testEnv) > 0 {
		maps.Copy(env, testEnv)

		for key, value := range testEnv {
			golog.Debug("adding extra env", "module", logModule, "bundleID", bundleID, "key", key, "value", value)
		}
	}
	var opts = map[string]interface{}{}

	if !isXCTest {
		opts = map[string]interface{}{
			"ActivateSuspended":   uint64(1),
			"StartSuspendedKey":   uint64(0),
			"__ActivateSuspended": uint64(1),
		}
	}

	appLaunch, err := appserviceConn.LaunchAppWithStdIo(
		bundleID,
		args,
		env,
		opts,
		true,
	)

	if err != nil {
		return appservice.LaunchedAppWithStdIo{}, err
	}

	return appLaunch, nil
}

// getTestInfo resolves the runner (and optional target) app on the device from
// the installation proxy. It performs no device-side writes, so callers that
// build the XCTestConfiguration in memory (createTestConfig) can use it without
// pushing an .xctestconfiguration file to the device.
func getTestInfo(device ios.DeviceEntry, bundleID string, testRunnerBundleID string) (testInfo, error) {
	installationProxy, err := installationproxy.New(device)
	if err != nil {
		return testInfo{}, err
	}
	defer installationProxy.Close()

	apps, err := installationProxy.BrowseUserApps()
	if err != nil {
		return testInfo{}, err
	}

	testAppInfo, err := getappInfo(testRunnerBundleID, apps)
	if err != nil {
		return testInfo{}, err
	}

	info := testInfo{
		testApp: testAppInfo,
	}

	if bundleID != "" {
		appInfo, err := getappInfo(bundleID, apps)
		if err != nil {
			return testInfo{}, err
		}
		golog.Debug("app info found", "module", logModule, "udid", device.Properties.SerialNumber, "appInfo", appInfo)

		info.targetApp = appInfo
	}

	return info, nil
}

func setupXcuiTest(device ios.DeviceEntry, bundleID string, testRunnerBundleID string, xctestConfigFileName string, testsToRun []string, testsToSkip []string, isXCTest bool, version *semver.Version) (uuid.UUID, string, nskeyedarchiver.XCTestConfiguration, testInfo, error) {
	testSessionID := uuid.New()
	installationProxy, err := installationproxy.New(device)
	if err != nil {
		return uuid.UUID{}, "", nskeyedarchiver.XCTestConfiguration{}, testInfo{}, err
	}
	defer installationProxy.Close()

	apps, err := installationProxy.BrowseUserApps()
	if err != nil {
		return uuid.UUID{}, "", nskeyedarchiver.XCTestConfiguration{}, testInfo{}, err
	}

	testAppInfo, err := getappInfo(testRunnerBundleID, apps)
	if err != nil {
		return uuid.UUID{}, "", nskeyedarchiver.XCTestConfiguration{}, testInfo{}, err
	}

	info := testInfo{
		testApp: testAppInfo,
	}

	if bundleID != "" {
		appInfo, err := getappInfo(bundleID, apps)
		if err != nil {
			return uuid.UUID{}, "", nskeyedarchiver.XCTestConfiguration{}, testInfo{}, err
		}
		golog.Debug("app info found", "module", logModule, "udid", device.Properties.SerialNumber, "appInfo", appInfo)

		info.targetApp = appInfo
	}

	houseArrestService, err := house_arrest.New(device, testRunnerBundleID)
	if err != nil {
		return uuid.UUID{}, "", nskeyedarchiver.XCTestConfiguration{}, testInfo{}, err
	}
	defer houseArrestService.Close()
	golog.Debug("creating test config", "module", logModule, "udid", device.Properties.SerialNumber)
	testConfigPath, testConfig, err := createTestConfigOnDevice(testSessionID, info, houseArrestService, xctestConfigFileName, testsToRun, testsToSkip, isXCTest, version)
	if err != nil {
		return uuid.UUID{}, "", nskeyedarchiver.XCTestConfiguration{}, testInfo{}, err
	}

	return testSessionID, testConfigPath, testConfig, info, nil
}

func createTestConfigOnDevice(testSessionID uuid.UUID, info testInfo, houseArrestService *afc.Client, xctestConfigFileName string, testsToRun []string, testsToSkip []string, isXCTest bool, version *semver.Version) (string, nskeyedarchiver.XCTestConfiguration, error) {
	relativeXcTestConfigPath := path.Join("tmp", testSessionID.String()+".xctestconfiguration")
	xctestConfigPath := path.Join(info.testApp.homePath, relativeXcTestConfigPath)

	testBundleURL := path.Join(info.testApp.path, "PlugIns", xctestConfigFileName)

	productModuleName := strings.ReplaceAll(xctestConfigFileName, ".xctest", "")
	config := nskeyedarchiver.NewXCTestConfiguration(productModuleName, testSessionID, info.targetApp.bundleID, info.targetApp.path, testBundleURL, testsToRun, testsToSkip, isXCTest, version)
	result, err := nskeyedarchiver.ArchiveXML(config)
	if err != nil {
		return "", nskeyedarchiver.XCTestConfiguration{}, err
	}

	remoteFile, err := houseArrestService.Open(relativeXcTestConfigPath, afc.WRITE_ONLY_CREATE_TRUNC)
	if err != nil {
		return "", nskeyedarchiver.XCTestConfiguration{}, err
	}
	defer remoteFile.Close()
	_, err = io.Copy(remoteFile, bytes.NewReader([]byte(result)))
	if err != nil {
		return "", nskeyedarchiver.XCTestConfiguration{}, err
	}
	return xctestConfigPath, config, nil
}

func createTestConfig(info testInfo, testSessionID uuid.UUID, xctestConfigFileName string, testsToRun []string, testsToSkip []string, isXCTest bool, version *semver.Version) nskeyedarchiver.XCTestConfiguration {
	// the default value for this generated by Xcode is the target name, and the same name is used for the '.xctest' bundle name per default
	productModuleName := strings.ReplaceAll(xctestConfigFileName, ".xctest", "")
	return nskeyedarchiver.NewXCTestConfiguration(productModuleName, testSessionID, info.targetApp.bundleID, info.targetApp.path, "PlugIns/"+xctestConfigFileName, testsToRun, testsToSkip, isXCTest, version)
}

type testInfo struct {
	testApp   appInfo
	targetApp appInfo // Optional
}

type appInfo struct {
	path       string
	bundleName string
	bundleID   string
	homePath   string
}

func getappInfo(bundleID string, apps []installationproxy.AppInfo) (appInfo, error) {
	for _, app := range apps {
		if app.CFBundleIdentifier() == bundleID {
			info := appInfo{
				path:       app.Path(),
				bundleName: app.CFBundleName(),
				bundleID:   app.CFBundleIdentifier(),
			}
			if home, ok := app.EnvironmentVariables()["HOME"].(string); ok {
				info.homePath = home
			}
			return info, nil
		}
	}

	return appInfo{}, fmt.Errorf("Did not find test app for '%s' on device. Is it installed?", bundleID)
}

func getUserInstalledApps(err error, device ios.DeviceEntry) []installationproxy.AppInfo {
	svc, err := installationproxy.New(device)
	if err != nil {
		golog.Debug("we couldn't create ios device connection", "module", logModule, "udid", device.Properties.SerialNumber, "error", err)
		return nil
	}
	defer svc.Close()
	installedApps, err := svc.BrowseUserApps()
	if err != nil {
		golog.Debug("we couldn't fetch the installed user apps", "module", logModule, "udid", device.Properties.SerialNumber, "error", err)
		return nil
	}
	return installedApps
}
