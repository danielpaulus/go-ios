package testmanagerd

import (
	"testing"

	"github.com/danielpaulus/go-ios/ios"
	"github.com/danielpaulus/go-ios/ios/installationproxy"
	"github.com/stretchr/testify/assert"
)

// Helper function to create mock data and parse the .xctestrun file
func setupParsing(t *testing.T, filePath string) []testConfiguration {
	// Act: parse version 1 of xctestrun file
	xcTestRunData, err := parseFile(filePath)
	assert.NoError(t, err, "Failed to parse .xctestrun file")
	return xcTestRunData
}

// Test Parsing an xctestrun file with format version 1
func TestParsingV1(t *testing.T) {
	xcTestRunData := setupParsing(t, "testdata/format_version_1.xctestrun")
	var expectedTestConfigurations = []testConfiguration{
		{
			Name: "",
			TestTargets: []schemeData{
				{
					TestHostBundleIdentifier: "com.example.myApp",
					TestBundlePath:           "__TESTHOST__/PlugIns/RunnerTests.xctest",
					EnvironmentVariables: map[string]any{
						"APP_DISTRIBUTOR_ID_OVERRIDE":     "com.apple.AppStore",
						"OS_ACTIVITY_DT_MODE":             "YES",
						"SQLITE_ENABLE_THREAD_ASSERTIONS": "1",
						"TERM":                            "dumb",
					},
					TestingEnvironmentVariables: map[string]any{
						"DYLD_INSERT_LIBRARIES": "__TESTHOST__/Frameworks/libXCTestBundleInject.dylib",
						"XCInjectBundleInto":    "unused",
						"Test":                  "xyz",
					},
					CommandLineArguments: []string{},
					OnlyTestIdentifiers: []string{
						"TestClass1/testMethod1",
						"TestClass2/testMethod1",
					},
					SkipTestIdentifiers: []string{
						"TestClass1/testMethod2",
						"TestClass2/testMethod2",
					},
					IsUITestBundle: true,
				},
			},
		},
	}
	assert.Equal(t, expectedTestConfigurations, xcTestRunData)
}

// Test Building test configs from a parsed xctestrun file with format version 1
func TestBuildTestConfigV1(t *testing.T) {
	// Arrange: Create parsed XCTestRunData using the helper function
	testConfigurations := setupParsing(t, "testdata/format_version_1.xctestrun")

	// Mock dependencies
	mockDevice := ios.DeviceEntry{
		DeviceID: 8110,
	}
	mockListener := &TestListener{}

	// Act: Convert testConfigSpecification to TestConfig
	var testConfigs []TestConfig
	for _, testConfigSpecification := range testConfigurations {
		for _, r := range testConfigSpecification.TestTargets {
			tc, _ := r.buildTestConfig(mockDevice, mockListener, nil)
			testConfigs = append(testConfigs, tc)
		}
	}

	var expected = []TestConfig{
		{
			TestRunnerBundleId: "com.example.myApp",
			XctestConfigName:   "RunnerTests.xctest",
			Args:               []string{},
			Env: map[string]any{
				"APP_DISTRIBUTOR_ID_OVERRIDE":     "com.apple.AppStore",
				"OS_ACTIVITY_DT_MODE":             "YES",
				"SQLITE_ENABLE_THREAD_ASSERTIONS": "1",
				"TERM":                            "dumb",
				"DYLD_INSERT_LIBRARIES":           "__TESTHOST__/Frameworks/libXCTestBundleInject.dylib",
				"XCInjectBundleInto":              "unused",
				"Test":                            "xyz",
			},
			TestsToRun: []string{
				"TestClass1/testMethod1",
				"TestClass2/testMethod1",
			},
			TestsToSkip: []string{
				"TestClass1/testMethod2",
				"TestClass2/testMethod2",
			},
			XcTest:   false,
			Device:   mockDevice,
			Listener: mockListener,
		},
	}
	assert.Equal(t, expected, testConfigs)
}

// Test Parsing an xctestrun file with format version 2
func TestParsingV2(t *testing.T) {
	testTargets := setupParsing(t, "testdata/format_version_2.xctestrun")

	var expectedTestConfigurations = []testConfiguration{
		{
			Name: "Test Scheme Action",
			TestTargets: []schemeData{
				{
					TestHostBundleIdentifier: "saucelabs.FakeCounterApp",
					TestBundlePath:           "__TESTHOST__/PlugIns/FakeCounterAppTests.xctest",
					EnvironmentVariables: map[string]any{
						"APP_DISTRIBUTOR_ID_OVERRIDE":     "com.apple.AppStore",
						"OS_ACTIVITY_DT_MODE":             "YES",
						"SQLITE_ENABLE_THREAD_ASSERTIONS": "1",
						"TERM":                            "dumb",
					},
					TestingEnvironmentVariables: map[string]any{
						"DYLD_INSERT_LIBRARIES": "__TESTHOST__/Frameworks/libXCTestBundleInject.dylib",
						"XCInjectBundleInto":    "unused",
					},
					CommandLineArguments: []string{},
					OnlyTestIdentifiers:  nil,
					SkipTestIdentifiers: []string{
						"SkippedTests", "SkippedTests/testThatAlwaysFailsAndShouldBeSkipped",
					},
					IsUITestBundle:                  false,
					UITargetAppEnvironmentVariables: nil,
					UITargetAppPath:                 "",
				},
				{
					TestHostBundleIdentifier: "saucelabs.FakeCounterAppUITests.xctrunner",
					TestBundlePath:           "__TESTHOST__/PlugIns/FakeCounterAppUITests.xctest",
					EnvironmentVariables: map[string]any{
						"APP_DISTRIBUTOR_ID_OVERRIDE":     "com.apple.AppStore",
						"OS_ACTIVITY_DT_MODE":             "YES",
						"SQLITE_ENABLE_THREAD_ASSERTIONS": "1",
						"TERM":                            "dumb",
					},
					TestingEnvironmentVariables: map[string]any{},
					CommandLineArguments:        []string{},
					OnlyTestIdentifiers:         nil,
					SkipTestIdentifiers:         nil,
					IsUITestBundle:              true,
					UITargetAppEnvironmentVariables: map[string]any{
						"APP_DISTRIBUTOR_ID_OVERRIDE": "com.apple.AppStore",
					},
					UITargetAppPath: "__TESTROOT__/Debug-iphoneos/FakeCounterApp.app",
				},
			},
		},
	}

	assert.Equal(t, expectedTestConfigurations, testTargets)
}

// Test Parsing an xctestrun file with format version 2
func TestParsingV2_Multiple(t *testing.T) {
	testTargets := setupParsing(t, "testdata/format_version_2_multiple.xctestrun")

	var expectedTestConfigurations = []testConfiguration{
		{
			Name: "TestCounterApp_1",
			TestTargets: []schemeData{
				{
					TestHostBundleIdentifier: "saucelabs.FakeCounterAppUITests.xctrunner",
					TestBundlePath:           "__TESTHOST__/PlugIns/FakeCounterAppUITests.xctest",
					EnvironmentVariables: map[string]any{
						"APP_DISTRIBUTOR_ID_OVERRIDE":     "com.apple.AppStore",
						"OS_ACTIVITY_DT_MODE":             "YES",
						"SQLITE_ENABLE_THREAD_ASSERTIONS": "1",
						"TERM":                            "dumb",
					},
					TestingEnvironmentVariables: map[string]any{},
					CommandLineArguments:        []string{},
					OnlyTestIdentifiers:         nil,
					SkipTestIdentifiers:         nil,
					IsUITestBundle:              true,
					UITargetAppEnvironmentVariables: map[string]any{
						"APP_DISTRIBUTOR_ID_OVERRIDE": "com.apple.AppStore",
					},
					UITargetAppPath: "__TESTROOT__/Debug-iphoneos/FakeCounterApp.app",
				},
				{
					TestHostBundleIdentifier: "saucelabs.FakeCounterApp",
					TestBundlePath:           "__TESTHOST__/PlugIns/FakeCounterAppTests.xctest",
					EnvironmentVariables: map[string]any{
						"APP_DISTRIBUTOR_ID_OVERRIDE":     "com.apple.AppStore",
						"OS_ACTIVITY_DT_MODE":             "YES",
						"SQLITE_ENABLE_THREAD_ASSERTIONS": "1",
						"TERM":                            "dumb",
					},
					TestingEnvironmentVariables: map[string]any{
						"DYLD_INSERT_LIBRARIES": "__TESTHOST__/Frameworks/libXCTestBundleInject.dylib",
						"XCInjectBundleInto":    "unused",
					},
					CommandLineArguments: []string{},
					OnlyTestIdentifiers:  nil,
					SkipTestIdentifiers: []string{
						"SkippedTests", "SkippedTests/testThatAlwaysFailsAndShouldBeSkipped",
					},
					IsUITestBundle:                  false,
					UITargetAppEnvironmentVariables: nil,
					UITargetAppPath:                 "",
				},
			},
		},
		{
			Name: "TestDuplicateApp_2",
			TestTargets: []schemeData{
				{
					TestHostBundleIdentifier: "saucelabs.FakeCounterDuplicateApp",
					TestBundlePath:           "__TESTHOST__/PlugIns/FakeCounterDuplicateAppTests.xctest",
					SkipTestIdentifiers:      nil,
					OnlyTestIdentifiers:      nil,
					IsUITestBundle:           false,
					CommandLineArguments:     []string{},
					EnvironmentVariables: map[string]any{
						"APP_DISTRIBUTOR_ID_OVERRIDE":     "com.apple.AppStore",
						"OS_ACTIVITY_DT_MODE":             "YES",
						"SQLITE_ENABLE_THREAD_ASSERTIONS": "1",
						"TERM":                            "dumb",
					},
					TestingEnvironmentVariables: map[string]any{
						"DYLD_INSERT_LIBRARIES": "__TESTHOST__/Frameworks/libXCTestBundleInject.dylib",
						"XCInjectBundleInto":    "unused",
					},
					UITargetAppEnvironmentVariables: nil,
					UITargetAppPath:                 "",
				},
				{
					TestHostBundleIdentifier: "saucelabs.FakeCounterDuplicateAppUITests.xctrunner",
					TestBundlePath:           "__TESTHOST__/PlugIns/FakeCounterDuplicateAppUITests.xctest",
					SkipTestIdentifiers:      nil,
					OnlyTestIdentifiers:      nil,
					IsUITestBundle:           true,
					CommandLineArguments:     []string{},
					EnvironmentVariables: map[string]any{
						"APP_DISTRIBUTOR_ID_OVERRIDE":     "com.apple.AppStore",
						"OS_ACTIVITY_DT_MODE":             "YES",
						"SQLITE_ENABLE_THREAD_ASSERTIONS": "1",
						"TERM":                            "dumb",
					},
					TestingEnvironmentVariables: map[string]any{},
					UITargetAppEnvironmentVariables: map[string]any{
						"APP_DISTRIBUTOR_ID_OVERRIDE": "com.apple.AppStore",
					},
					UITargetAppPath: "__TESTROOT__/Debug-iphoneos/FakeCounterDuplicateApp.app",
				},
			},
		},
	}

	assert.Equal(t, expectedTestConfigurations, testTargets)
}

func TestBuildTestConfigV2(t *testing.T) {
	testConfigurations := setupParsing(t, "testdata/format_version_2.xctestrun")

	// Mock dependencies
	mockDevice := ios.DeviceEntry{
		DeviceID: 8110,
	}
	mockListener := &TestListener{}
	// Build allApps mock data to verify the getBundleID function
	allAppsMockData := []installationproxy.AppInfo{
		{
			"CFBundleName":       "FakeCounterApp",
			"CFBundleIdentifier": "saucelabs.FakeCounterApp",
		},
	}
	var testConfigs []TestConfig
	for _, testConfigSpecification := range testConfigurations {
		for _, r := range testConfigSpecification.TestTargets {
			tc, _ := r.buildTestConfig(mockDevice, mockListener, allAppsMockData)
			testConfigs = append(testConfigs, tc)
		}
	}

	var expected = []TestConfig{
		{
			TestRunnerBundleId: "saucelabs.FakeCounterApp",
			XctestConfigName:   "FakeCounterAppTests.xctest",
			Args:               []string{},
			Env:                map[string]any{},
			TestsToRun:         nil,
			TestsToSkip:        []string{"SkippedTests", "SkippedTests/testThatAlwaysFailsAndShouldBeSkipped"},
			XcTest:             true,
			Device:             mockDevice,
			Listener:           mockListener,
		},
		{
			BundleId:           "saucelabs.FakeCounterApp",
			TestRunnerBundleId: "saucelabs.FakeCounterAppUITests.xctrunner",
			XctestConfigName:   "FakeCounterAppUITests.xctest",
			Args:               []string{},
			Env: map[string]any{
				"APP_DISTRIBUTOR_ID_OVERRIDE":     "com.apple.AppStore",
				"OS_ACTIVITY_DT_MODE":             "YES",
				"SQLITE_ENABLE_THREAD_ASSERTIONS": "1",
				"TERM":                            "dumb",
			},
			TestsToRun:  nil,
			TestsToSkip: nil,
			XcTest:      false,
			Device:      mockDevice,
			Listener:    mockListener,
		},
	}
	assert.Equal(t, expected, testConfigs)
}

// Test When we use an invalid xctestrun file.
func TestParseXCTestRunFormatV2ThrowsErrorEmptyTestConfigurations(t *testing.T) {
	// Act: Use the codec to parse the temp file
	_, err := parseFile("testdata/contains_invalid_test_configuration.xctestrun")
	// Assert the Error Message
	assert.Equal(t, "The .xctestrun file you provided does not contain any test configurations. Please check your test setup and ensure it includes at least one test configuration.", err.Error(), "Error Message mismatch")
}

func TestSelectConfigurations(t *testing.T) {
	only := func(names ...string) XCTestRunOptions { return XCTestRunOptions{OnlyTestConfigurations: names} }
	skip := func(names ...string) XCTestRunOptions { return XCTestRunOptions{SkipTestConfigurations: names} }
	both := func(only, skip string) XCTestRunOptions {
		return XCTestRunOptions{OnlyTestConfigurations: []string{only}, SkipTestConfigurations: []string{skip}}
	}

	tests := []struct {
		name     string
		file     string
		options  XCTestRunOptions
		expected []string
		err      string
	}{
		{name: "no options run everything", file: "testdata/format_version_2_multiple.xctestrun", expected: []string{"TestCounterApp_1", "TestDuplicateApp_2"}},
		{name: "only one", file: "testdata/format_version_2_multiple.xctestrun", options: only("TestDuplicateApp_2"), expected: []string{"TestDuplicateApp_2"}},
		{name: "only both keeps file order", file: "testdata/format_version_2_multiple.xctestrun", options: only("TestDuplicateApp_2", "TestCounterApp_1"), expected: []string{"TestCounterApp_1", "TestDuplicateApp_2"}},
		{name: "only repeated name", file: "testdata/format_version_2_multiple.xctestrun", options: only("TestCounterApp_1", "TestCounterApp_1"), expected: []string{"TestCounterApp_1"}},
		{name: "only unknown fails", file: "testdata/format_version_2_multiple.xctestrun", options: only("Nope"), err: "test configuration \"Nope\" isn't defined in the xctestrun file, it defines: TestCounterApp_1, TestDuplicateApp_2"},
		{name: "skip one", file: "testdata/format_version_2_multiple.xctestrun", options: skip("TestCounterApp_1"), expected: []string{"TestDuplicateApp_2"}},
		{name: "skip unknown is ignored", file: "testdata/format_version_2_multiple.xctestrun", options: skip("Nope"), expected: []string{"TestCounterApp_1", "TestDuplicateApp_2"}},
		{name: "skip all fails", file: "testdata/format_version_2_multiple.xctestrun", options: skip("TestCounterApp_1", "TestDuplicateApp_2"), err: "there are no test configurations left to run"},
		{name: "only and skip different names", file: "testdata/format_version_2_multiple.xctestrun", options: both("TestCounterApp_1", "TestDuplicateApp_2"), expected: []string{"TestCounterApp_1"}},
		{name: "only both and skip one", file: "testdata/format_version_2_multiple.xctestrun", options: XCTestRunOptions{OnlyTestConfigurations: []string{"TestCounterApp_1", "TestDuplicateApp_2"}, SkipTestConfigurations: []string{"TestDuplicateApp_2"}}, expected: []string{"TestCounterApp_1"}},
		{name: "only and skip same name, skip wins", file: "testdata/format_version_2_multiple.xctestrun", options: both("TestCounterApp_1", "TestCounterApp_1"), err: "there are no test configurations left to run"},
		{name: "format version 1 ignores the options", file: "testdata/format_version_1.xctestrun", options: both("Nope", "Nope"), expected: []string{""}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			configurations, err := parseSelectedConfigurations(test.file, test.options)
			if test.err != "" {
				assert.EqualError(t, err, test.err)
				return
			}
			assert.NoError(t, err)
			var names []string
			for _, configuration := range configurations {
				names = append(names, configuration.Name)
			}
			assert.Equal(t, test.expected, names)
		})
	}
}
