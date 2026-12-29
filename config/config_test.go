package config

import (
	"math"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/buchgr/bazel-remote/v2/utils/flags"

	"github.com/google/go-cmp/cmp"
	"github.com/urfave/cli/v2"
)

func TestValidServerConfig(t *testing.T) {
	yaml := `host: localhost
port: 8080
grpc_port: 9092
dir: /opt/cache-dir
max_size: 100
htpasswd_file: /opt/.htpasswd
tls_cert_file: /opt/tls.cert
tls_key_file:  /opt/tls.key
disable_http_ac_validation: true
enable_ac_key_instance_mangling: true
enable_endpoint_metrics: true
experimental_remote_asset_api: true
http_read_timeout: 5s
http_write_timeout: 10s
access_log_level: none
log_timezone: local
`

	config, err := NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	expectedConfig := &Config{
		HTTPAddress:                 "localhost:8080",
		GRPCAddress:                 "localhost:9092",
		Dir:                         "/opt/cache-dir",
		MaxSize:                     100,
		StorageMode:                 "zstd",
		ZstdImplementation:          "go",
		HtpasswdFile:                "/opt/.htpasswd",
		MinTLSVersion:               "1.0",
		TLSCertFile:                 "/opt/tls.cert",
		TLSKeyFile:                  "/opt/tls.key",
		DisableHTTPACValidation:     true,
		EnableACKeyInstanceMangling: true,
		EnableEndpointMetrics:       true,
		ExperimentalRemoteAssetAPI:  true,
		HTTPReadTimeout:             5 * time.Second,
		HTTPWriteTimeout:            10 * time.Second,
		NumUploaders:                100,
		MaxQueuedUploads:            1000000,
		MaxBlobSize:                 math.MaxInt64,
		MaxProxyBlobSize:            math.MaxInt64,
		MetricsDurationBuckets:      []float64{.5, 1, 2.5, 5, 10, 20, 40, 80, 160, 320},
		AccessLogLevel:              "none",
		LogTimezone:                 "local",
	}

	if !reflect.DeepEqual(config, expectedConfig) {
		t.Fatalf("Expected '%+v' but got '%+v'", expectedConfig, config)
	}
}

func TestValidGCSProxyConfig(t *testing.T) {
	yaml := `host: localhost
port: 8080
grpc_port: 9092
dir: /opt/cache-dir
max_size: 100
gcs_proxy:
  bucket: gcs-bucket
  use_default_credentials: false
  json_credentials_file: /opt/creds.json
`
	config, err := NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	expectedConfig := &Config{
		HTTPAddress:        "localhost:8080",
		GRPCAddress:        "localhost:9092",
		Dir:                "/opt/cache-dir",
		MaxSize:            100,
		StorageMode:        "zstd",
		ZstdImplementation: "go",
		GoogleCloudStorage: &GoogleCloudStorageConfig{
			Bucket:                "gcs-bucket",
			UseDefaultCredentials: false,
			JSONCredentialsFile:   "/opt/creds.json",
		},
		NumUploaders:           100,
		MinTLSVersion:          "1.0",
		MaxQueuedUploads:       1000000,
		MaxBlobSize:            math.MaxInt64,
		MaxProxyBlobSize:       math.MaxInt64,
		MetricsDurationBuckets: []float64{.5, 1, 2.5, 5, 10, 20, 40, 80, 160, 320},
		AccessLogLevel:         "all",
		LogTimezone:            "UTC",
	}

	if !cmp.Equal(config, expectedConfig) {
		t.Fatalf("Expected '%+v' but got '%+v'", expectedConfig, config)
	}
}

func TestValidHttpProxyConfig(t *testing.T) {
	yaml := `host: localhost
port: 8080
grpc_port: 9092
dir: /opt/cache-dir
max_size: 100
http_proxy:
  url: https://remote-cache.com:8080/cache
  mode: zstd
`
	config, err := NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	url, err := url.Parse("https://remote-cache.com:8080/cache")
	if err != nil {
		t.Fatal(err)
	}
	expectedConfig := &Config{
		HTTPAddress:        "localhost:8080",
		GRPCAddress:        "localhost:9092",
		Dir:                "/opt/cache-dir",
		MaxSize:            100,
		StorageMode:        "zstd",
		ZstdImplementation: "go",
		HTTPBackend: &URLBackendConfig{
			BaseURL: url,
		},
		NumUploaders:           100,
		MinTLSVersion:          "1.0",
		MaxQueuedUploads:       1000000,
		MaxBlobSize:            math.MaxInt64,
		MaxProxyBlobSize:       math.MaxInt64,
		MetricsDurationBuckets: []float64{.5, 1, 2.5, 5, 10, 20, 40, 80, 160, 320},
		AccessLogLevel:         "all",
		LogTimezone:            "UTC",
	}

	if !cmp.Equal(config, expectedConfig) {
		t.Fatalf("Expected '%+v' but got '%+v'", expectedConfig, config)
	}
}

func TestValidGrpcProxyTLSConfig(t *testing.T) {
	yaml := `host: localhost
port: 8080
grpc_port: 9092
dir: /opt/cache-dir
max_size: 100
grpc_proxy:
  url: grpcs://remote-cache.com:9092
  cert_file: /opt/client.crt
  key_file: /opt/client.key
  ca_file: /opt/ca.crt
`
	config, err := NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	url, err := url.Parse("grpcs://remote-cache.com:9092")
	if err != nil {
		t.Fatal(err)
	}
	expected := &URLBackendConfig{
		BaseURL:  url,
		CertFile: "/opt/client.crt",
		KeyFile:  "/opt/client.key",
		CaFile:   "/opt/ca.crt",
	}

	if !cmp.Equal(config.GRPCBackend, expected) {
		t.Fatalf("Expected '%+v' but got '%+v'", expected, config.GRPCBackend)
	}
}

func TestValidHTTPProxyTLSConfig(t *testing.T) {
	yaml := `host: localhost
port: 8080
grpc_port: 9092
dir: /opt/cache-dir
max_size: 100
http_proxy:
  url: https://remote-cache.com:8080/cache
  cert_file: /opt/client.crt
  key_file: /opt/client.key
  ca_file: /opt/ca.crt
`
	config, err := NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	url, err := url.Parse("https://remote-cache.com:8080/cache")
	if err != nil {
		t.Fatal(err)
	}
	expected := &URLBackendConfig{
		BaseURL:  url,
		CertFile: "/opt/client.crt",
		KeyFile:  "/opt/client.key",
		CaFile:   "/opt/ca.crt",
	}

	if !cmp.Equal(config.HTTPBackend, expected) {
		t.Fatalf("Expected '%+v' but got '%+v'", expected, config.HTTPBackend)
	}
}

func TestDirRequired(t *testing.T) {
	testConfig := &Config{
		HTTPAddress: "localhost:8080",
		GRPCAddress: "localhost:9092",
		MaxSize:     100,
	}
	err := validateConfig(testConfig)
	if err == nil {
		t.Fatal("Expected an error because no 'dir' was specified")
	}
	if !strings.Contains(err.Error(), "'dir'") {
		t.Fatal("Expected the error message to mention the missing 'dir' key/flag")
	}
}

func TestMaxSizeRequired(t *testing.T) {
	testConfig := &Config{
		HTTPAddress: "localhost:8080",
		GRPCAddress: "localhost:9092",
		Dir:         "/opt/cache-dir",
	}
	err := validateConfig(testConfig)
	if err == nil {
		t.Fatal("Expected an error because no 'max_size' was specified")
	}
	if !strings.Contains(err.Error(), "'max_size'") {
		t.Fatal("Expected the error message to mention the missing 'max_size' key/flag")
	}
}

func TestValidS3CloudStorageConfig(t *testing.T) {
	yaml := `host: localhost
port: 8080
dir: /opt/cache-dir
max_size: 100
s3_proxy:
  endpoint: minio.example.com:9000
  bucket: test-bucket
  prefix: test-prefix
  auth_method: access_key
  access_key_id: EXAMPLE_ACCESS_KEY
  secret_access_key: EXAMPLE_SECRET_KEY
  max_conns: 256
`
	config, err := NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	expectedConfig := &Config{
		HTTPAddress:        "localhost:8080",
		Dir:                "/opt/cache-dir",
		MaxSize:            100,
		StorageMode:        "zstd",
		ZstdImplementation: "go",
		S3CloudStorage: &S3CloudStorageConfig{
			Endpoint:        "minio.example.com:9000",
			Bucket:          "test-bucket",
			Prefix:          "test-prefix",
			AuthMethod:      "access_key",
			AccessKeyID:     "EXAMPLE_ACCESS_KEY",
			SecretAccessKey: "EXAMPLE_SECRET_KEY",
			MaxIdleConns:    1024,
			MaxConns:        256,
		},
		NumUploaders:           100,
		MinTLSVersion:          "1.0",
		MaxQueuedUploads:       1000000,
		MaxBlobSize:            math.MaxInt64,
		MaxProxyBlobSize:       math.MaxInt64,
		MetricsDurationBuckets: []float64{.5, 1, 2.5, 5, 10, 20, 40, 80, 160, 320},
		AccessLogLevel:         "all",
		LogTimezone:            "UTC",
	}

	if !cmp.Equal(config, expectedConfig) {
		t.Fatalf("Expected '%+v' but got '%+v'", expectedConfig, config)
	}
}

func TestS3ConnectionFlags(t *testing.T) {
	args := []string{
		"bazel-remote", "--dir", "/opt/cache-dir", "--max_size", "100",
		"--s3.endpoint", "minio.example.com:9000", "--s3.bucket", "test-bucket",
		"--s3.auth_method", "access_key", "--s3.access_key_id", "EXAMPLE_ACCESS_KEY",
		"--s3.secret_access_key", "EXAMPLE_SECRET_KEY",
	}

	for _, tc := range []struct {
		extraArgs    []string
		maxIdleConns int
		maxConns     int
	}{
		{nil, 1024, 0},
		{[]string{"--s3.max_idle_conns", "10"}, 10, 0},
		{[]string{"--s3.max_conns", "20"}, 1024, 20},
	} {
		var s3 *S3CloudStorageConfig
		app := cli.NewApp()
		app.Flags = flags.GetCliFlags()
		app.Action = func(ctx *cli.Context) error {
			c, err := get(ctx)
			if err != nil {
				return err
			}
			s3 = c.S3CloudStorage
			return nil
		}

		err := app.Run(append(args, tc.extraArgs...))
		if err != nil {
			t.Fatal(err)
		}
		if s3.MaxIdleConns != tc.maxIdleConns {
			t.Errorf("%v: expected MaxIdleConns %d, got %d", tc.extraArgs, tc.maxIdleConns, s3.MaxIdleConns)
		}
		if s3.MaxConns != tc.maxConns {
			t.Errorf("%v: expected MaxConns %d, got %d", tc.extraArgs, tc.maxConns, s3.MaxConns)
		}
	}
}

func TestValidLDAPConfig(t *testing.T) {
	yaml := `host: localhost
port: 8080
dir: /opt/cache-dir
max_size: 100
ldap:
  url: ldap://ldap.example.com
  base_dn: OU=My Users,DC=example,DC=com
  username_attribute: sAMAccountName
  bind_user: ldapuser
  bind_password: ldappassword
  cache_time: 3600s
  groups_query: (|(memberOf=CN=bazel-users,OU=Groups,OU=My Users,DC=example,DC=com)(memberOf=CN=other-users,OU=Groups2,OU=Alien Users,DC=foo,DC=org))
`
	config, err := NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	expectedConfig := &Config{
		HTTPAddress:        "localhost:8080",
		Dir:                "/opt/cache-dir",
		MaxSize:            100,
		StorageMode:        "zstd",
		ZstdImplementation: "go",
		LDAP: &LDAPConfig{
			URL:               "ldap://ldap.example.com",
			BaseDN:            "OU=My Users,DC=example,DC=com",
			BindUser:          "ldapuser",
			BindPassword:      "ldappassword",
			UsernameAttribute: "sAMAccountName",
			GroupsQuery:       "(|(memberOf=CN=bazel-users,OU=Groups,OU=My Users,DC=example,DC=com)(memberOf=CN=other-users,OU=Groups2,OU=Alien Users,DC=foo,DC=org))",
			CacheTime:         3600 * time.Second,
		},
		NumUploaders:           100,
		MinTLSVersion:          "1.0",
		MaxQueuedUploads:       1000000,
		MaxBlobSize:            math.MaxInt64,
		MaxProxyBlobSize:       math.MaxInt64,
		MetricsDurationBuckets: []float64{.5, 1, 2.5, 5, 10, 20, 40, 80, 160, 320},
		AccessLogLevel:         "all",
		LogTimezone:            "UTC",
	}

	if !cmp.Equal(config, expectedConfig) {
		t.Fatalf("Expected '%+v' but got '%+v'", expectedConfig, config)
	}
}

func TestLDAPCacheTimeYAML(t *testing.T) {
	testCases := []struct {
		cacheTime string
		expected  time.Duration
	}{
		{cacheTime: "", expected: time.Hour},
		{cacheTime: "cache_time: 3600", expected: time.Hour},
		{cacheTime: "cache_time: 100", expected: 100 * time.Second},
		// Durations with a unit are still accepted, for existing configs.
		{cacheTime: "cache_time: 30m", expected: 30 * time.Minute},
		{cacheTime: "cache_time: 3600s", expected: time.Hour},
	}

	for _, tc := range testCases {
		yaml := `host: localhost
port: 8080
dir: /opt/cache-dir
max_size: 100
ldap:
  url: ldap://ldap.example.com
  base_dn: OU=My Users,DC=example,DC=com
  ` + tc.cacheTime + "\n"
		config, err := NewFromYaml([]byte(yaml))
		if err != nil {
			t.Fatalf("With %q: %v", tc.cacheTime, err)
		}

		if config.LDAP.CacheTime != tc.expected {
			t.Errorf("With %q: expected an LDAP cache time of %v, got %v", tc.cacheTime, tc.expected, config.LDAP.CacheTime)
		}
	}

	for _, cacheTime := range []string{"cache_time: soon", "cache_time: 9223372036854775807"} {
		yaml := `host: localhost
port: 8080
dir: /opt/cache-dir
max_size: 100
ldap:
  url: ldap://ldap.example.com
  base_dn: OU=My Users,DC=example,DC=com
  ` + cacheTime + "\n"
		if _, err := NewFromYaml([]byte(yaml)); err == nil {
			t.Errorf("With %q: expected an error", cacheTime)
		}
	}
}

// runLDAPCacheTimeFlag runs the CLI with the given extra args and returns the
// resulting config, or the error from parsing the args.
func runLDAPCacheTimeFlag(t *testing.T, args ...string) (*Config, error) {
	t.Helper()

	var cfg *Config
	app := &cli.App{
		Flags: flags.GetCliFlags(),
		Action: func(ctx *cli.Context) error {
			var err error
			cfg, err = get(ctx)
			return err
		},
	}

	argv := append([]string{"bazel-remote",
		"--dir", t.TempDir(), "--max_size", "1",
		"--ldap.url", "ldap://ldap.example.com",
		"--ldap.base_dn", "DC=example,DC=com"}, args...)
	err := app.Run(argv)
	return cfg, err
}

// UnmarshalYAML for LDAPConfig lists its fields by hand. This test sets every
// yaml-tagged field of LDAPConfig in a config file, so a new field that is not
// added to that list fails here instead of being silently dropped.
func TestLDAPConfigYAMLCoversAllFields(t *testing.T) {
	typ := reflect.TypeOf(LDAPConfig{})

	var ldapYAML strings.Builder
	for i := 0; i < typ.NumField(); i++ {
		tag := strings.Split(typ.Field(i).Tag.Get("yaml"), ",")[0]
		if tag == "" || tag == "-" {
			t.Fatalf("field %s of LDAPConfig needs a yaml tag", typ.Field(i).Name)
		}
		value := "value-" + tag
		if tag == "cache_time" {
			value = "100"
		}
		ldapYAML.WriteString("  " + tag + ": " + value + "\n")
	}

	yaml := `host: localhost
port: 8080
dir: /opt/cache-dir
max_size: 100
ldap:
` + ldapYAML.String()
	cfg, err := NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	v := reflect.ValueOf(*cfg.LDAP)
	for i := 0; i < typ.NumField(); i++ {
		if v.Field(i).IsZero() {
			t.Errorf("field %s (yaml %q) is not set by UnmarshalYAML; add it to raw",
				typ.Field(i).Name, typ.Field(i).Tag.Get("yaml"))
		}
	}
}

func TestLDAPCacheTimeFlag(t *testing.T) {
	testCases := []struct {
		args     []string
		expected time.Duration
	}{
		{args: nil, expected: time.Hour},
		{args: []string{"--ldap.cache_time", "100"}, expected: 100 * time.Second},
		{args: []string{"--ldap.cache_time", "1h"}, expected: time.Hour},
		{args: []string{"--ldap.cache_time", "30m"}, expected: 30 * time.Minute},
		{args: []string{"--ldap.cache_time", "1h30m"}, expected: 90 * time.Minute},
		{args: []string{"--ldap.cache_time", "3600s"}, expected: time.Hour},
	}

	for _, tc := range testCases {
		cfg, err := runLDAPCacheTimeFlag(t, tc.args...)
		if err != nil {
			t.Fatalf("With %v: %v", tc.args, err)
		}

		if cfg.LDAP.CacheTime != tc.expected {
			t.Errorf("With %v: expected an LDAP cache time of %v, got %v", tc.args, tc.expected, cfg.LDAP.CacheTime)
		}
	}
}

func TestLDAPCacheTimeFlagEnvVar(t *testing.T) {
	t.Setenv("BAZEL_REMOTE_LDAP_CACHE_TIME", "45m")

	cfg, err := runLDAPCacheTimeFlag(t)
	if err != nil {
		t.Fatal(err)
	}

	if cfg.LDAP.CacheTime != 45*time.Minute {
		t.Errorf("Expected an LDAP cache time of %v, got %v", 45*time.Minute, cfg.LDAP.CacheTime)
	}
}

func TestLDAPCacheTimeFlagInvalid(t *testing.T) {
	for _, value := range []string{"soon", "1x", "9223372036854775807", "-9223372036854775807"} {
		if _, err := runLDAPCacheTimeFlag(t, "--ldap.cache_time", value); err == nil {
			t.Errorf("With %q: expected an error", value)
		}
	}
}

func TestParseCacheTime(t *testing.T) {
	testCases := []struct {
		input    string
		expected time.Duration
	}{
		{input: "", expected: 0},
		{input: "0", expected: 0},
		{input: "-5", expected: -5 * time.Second},
		{input: "100", expected: 100 * time.Second},
		{input: "1h", expected: time.Hour},
		{input: "1.5h", expected: 90 * time.Minute},
		{input: "-1m", expected: -time.Minute},
	}

	for _, tc := range testCases {
		got, err := parseCacheTime(tc.input)
		if err != nil {
			t.Errorf("parseCacheTime(%q): unexpected error %v", tc.input, err)
			continue
		}
		if got != tc.expected {
			t.Errorf("parseCacheTime(%q): expected %v, got %v", tc.input, tc.expected, got)
		}
	}

	for _, input := range []string{"soon", "1 h", "1.5", "9223372036854775807", "-9223372036854775807", "9999999999h"} {
		if got, err := parseCacheTime(input); err == nil {
			t.Errorf("parseCacheTime(%q): expected an error, got %v", input, got)
		}
	}
}

func TestValidProfiling(t *testing.T) {
	yaml := `host: localhost
port: 1234
dir: /opt/cache-dir
max_size: 42
profile_address: :7070
`
	config, err := NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	expectedConfig := &Config{
		HTTPAddress:            "localhost:1234",
		Dir:                    "/opt/cache-dir",
		MaxSize:                42,
		StorageMode:            "zstd",
		ZstdImplementation:     "go",
		ProfileAddress:         ":7070",
		NumUploaders:           100,
		MinTLSVersion:          "1.0",
		MaxQueuedUploads:       1000000,
		MaxBlobSize:            math.MaxInt64,
		MaxProxyBlobSize:       math.MaxInt64,
		MetricsDurationBuckets: []float64{.5, 1, 2.5, 5, 10, 20, 40, 80, 160, 320},
		AccessLogLevel:         "all",
		LogTimezone:            "UTC",
	}

	if !cmp.Equal(config, expectedConfig) {
		t.Fatalf("Expected '%+v' but got '%+v'", expectedConfig, config)
	}

	re := regexp.MustCompile("profile_address: .*")
	yaml = re.ReplaceAllString(yaml, "profile_address: \"192.168.1.1:7070\"")

	expectedConfig.ProfileAddress = "192.168.1.1:7070"

	config, err = NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	if !cmp.Equal(config, expectedConfig) {
		t.Fatalf("Expected '%+v' but got '%+v'", expectedConfig, config)
	}
}

func TestValidMetricsDurationBuckets(t *testing.T) {
	yaml := `host: localhost
port: 1234
dir: /opt/cache-dir
max_size: 42
storage_mode: zstd
endpoint_metrics_duration_buckets: [.005, .1, 5]
`
	config, err := NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	expectedConfig := &Config{
		HTTPAddress:            "localhost:1234",
		Dir:                    "/opt/cache-dir",
		MaxSize:                42,
		StorageMode:            "zstd",
		ZstdImplementation:     "go",
		MinTLSVersion:          "1.0",
		NumUploaders:           100,
		MaxQueuedUploads:       1000000,
		MaxBlobSize:            math.MaxInt64,
		MaxProxyBlobSize:       math.MaxInt64,
		MetricsDurationBuckets: []float64{0.005, 0.1, 5},
		AccessLogLevel:         "all",
		LogTimezone:            "UTC",
	}

	if !cmp.Equal(config, expectedConfig) {
		t.Fatalf("Expected '%+v' but got '%+v'", expectedConfig, config)
	}
}

func TestMetricsDurationBucketsNoDuplicates(t *testing.T) {
	testConfig := &Config{
		HTTPAddress:            "localhost:8080",
		MaxSize:                42,
		MaxBlobSize:            200,
		MaxProxyBlobSize:       math.MaxInt64,
		Dir:                    "/opt/cache-dir",
		StorageMode:            "uncompressed",
		ZstdImplementation:     "go",
		MetricsDurationBuckets: []float64{1, 2, 3, 3},
	}
	err := validateConfig(testConfig)
	if err == nil {
		t.Fatal("Expected an error because 'endpoint_metrics_duration_buckets' contained a duplicate")
	}
	if !strings.Contains(err.Error(), "'endpoint_metrics_duration_buckets'") {
		t.Fatalf("Expected the error message to mention the invalid 'endpoint_metrics_duration_buckets' key. Got '%s'", err.Error())
	}
}

func TestStorageModes(t *testing.T) {
	tests := []struct {
		yaml     string
		expected string
		invalid  bool
	}{{
		yaml: `host: localhost
port: 1234
dir: /foo/bar 
max_size: 20
`,
		expected: "zstd",
	},
		{
			yaml: `host: localhost
port: 1234
dir: /foo/bar 
max_size: 20
storage_mode: zstd
`,
			expected: "zstd",
		},
		{
			yaml: `host: localhost
port: 1234
dir: /foo/bar 
max_size: 20
storage_mode: uncompressed
`,
			expected: "uncompressed",
		},
		{
			yaml: `host: localhost
port: 1234
dir: /foo/bar 
max_size: 20
storage_mode: gzip
`,
			invalid: true,
		}}

	for _, tc := range tests {
		cfg, err := NewFromYaml([]byte(tc.yaml))
		if !tc.invalid && err != nil {
			t.Error("Expected to succeed, got", err)
		}

		if tc.invalid {
			if err == nil {
				t.Error("Expected an error, got nil")
			}
			continue
		}

		if cfg.StorageMode != tc.expected {
			t.Errorf("Expected %q, got %q", tc.expected, cfg.StorageMode)
		}
	}
}

func TestHttpGrpcServerPortConflict(t *testing.T) {
	testConfig := &Config{
		HTTPAddress:        ":5000",
		GRPCAddress:        ":5000",
		Dir:                "/opt/cache-dir",
		MaxSize:            100,
		StorageMode:        "zstd",
		ZstdImplementation: "go",
	}
	err := validateConfig(testConfig)
	if err == nil {
		t.Fatal("Expected an error because 'http_address' and 'grpc_address' have conflicting TCP ports")
	}
	if !strings.Contains(err.Error(), "5000") {
		t.Fatal("Expected the error message to mention the conflicting port '5000'")
	}
}

func TestValidListenerAddress(t *testing.T) {
	yaml := `http_address: localhost:1234
grpc_address: localhost:5678
dir: /opt/cache-dir
max_size: 42
storage_mode: zstd
`
	config, err := NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	expectedConfig := &Config{
		HTTPAddress:            "localhost:1234",
		GRPCAddress:            "localhost:5678",
		Dir:                    "/opt/cache-dir",
		MaxSize:                42,
		StorageMode:            "zstd",
		ZstdImplementation:     "go",
		NumUploaders:           100,
		MinTLSVersion:          "1.0",
		MaxQueuedUploads:       1000000,
		MaxBlobSize:            math.MaxInt64,
		MaxProxyBlobSize:       math.MaxInt64,
		MetricsDurationBuckets: []float64{.5, 1, 2.5, 5, 10, 20, 40, 80, 160, 320},
		AccessLogLevel:         "all",
		LogTimezone:            "UTC",
	}

	if !cmp.Equal(config, expectedConfig) {
		t.Fatalf("Expected '%+v' but got '%+v'", expectedConfig, config)
	}
}

func TestValidSocketOverride(t *testing.T) {
	yaml := `http_address: unix:///tmp/http.sock
grpc_address: unix:///tmp/grpc.sock
dir: /opt/cache-dir
max_size: 42
storage_mode: zstd
`
	config, err := NewFromYaml([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}

	expectedConfig := &Config{
		HTTPAddress:            "unix:///tmp/http.sock",
		GRPCAddress:            "unix:///tmp/grpc.sock",
		Dir:                    "/opt/cache-dir",
		MaxSize:                42,
		StorageMode:            "zstd",
		ZstdImplementation:     "go",
		NumUploaders:           100,
		MinTLSVersion:          "1.0",
		MaxQueuedUploads:       1000000,
		MaxBlobSize:            math.MaxInt64,
		MaxProxyBlobSize:       math.MaxInt64,
		MetricsDurationBuckets: []float64{.5, 1, 2.5, 5, 10, 20, 40, 80, 160, 320},
		AccessLogLevel:         "all",
		LogTimezone:            "UTC",
	}

	if !cmp.Equal(config, expectedConfig) {
		t.Fatalf("Expected '%+v' but got '%+v'", expectedConfig, config)
	}
}

func TestSocketPathMissing(t *testing.T) {
	testConfig := &Config{
		HTTPAddress:        "unix://",
		Dir:                "/opt/cache-dir",
		MaxSize:            100,
		StorageMode:        "zstd",
		ZstdImplementation: "go",
	}
	err := validateConfig(testConfig)
	if err == nil {
		t.Fatal("Expected an error because 'http_address' specifies an invalid Unix socket")
	}
	if !strings.Contains(err.Error(), "'http_address'") {
		t.Fatal("Expected the error message to mention the missing 'http_address' key/flag")
	}
}
