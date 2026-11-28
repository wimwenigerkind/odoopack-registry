package config

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/spf13/viper"
	"github.com/wimwenigerkind/odoopack-registry/internal/apitoken"
)

// Config is the one schema of config.yaml, which web, worker and migrate
// share; a key reads its environment variable with dots as underscores.
type Config struct {
	ServerAddress string   `mapstructure:"server_address" validate:"required"`
	BaseURL       string   `mapstructure:"base_url" validate:"required,http_url"`
	Instance      Instance `mapstructure:"instance"`
	CORS          CORS     `mapstructure:"cors"`
	Database      Database `mapstructure:"database"`
	Storage       Storage  `mapstructure:"storage"`
	Session       Session  `mapstructure:"session"`
	Redis         Redis    `mapstructure:"redis"`
	// DevMode allows what only a single local process gets away with, such
	// as the memory session store.
	DevMode bool `mapstructure:"dev_mode"`
	// AutoMigrate is nil when unset; see MigrateOnStart.
	AutoMigrate      *bool            `mapstructure:"auto_migrate"`
	Worker           Worker           `mapstructure:"worker"`
	Log              Log              `mapstructure:"log"`
	Integrations     Integrations     `mapstructure:"integrations"`
	Auth             Auth             `mapstructure:"auth"`
	Tokens           Tokens           `mapstructure:"tokens"`
	WorkloadIdentity WorkloadIdentity `mapstructure:"workload_identity"`
	Limits           Limits           `mapstructure:"-"`
}

type Instance struct {
	// A typo or "Private" used to make the instance silently public.
	Mode Mode `mapstructure:"mode" validate:"oneof=public private"`
}

// Mode decides whether anonymous visitors see public addons.
type Mode string

const (
	ModePublic  Mode = "public"
	ModePrivate Mode = "private"
)

type CORS struct {
	AllowedOrigins []string `mapstructure:"allowed_origins"`
}

type Database struct {
	DSN string `mapstructure:"dsn" validate:"required"`
}

type Storage struct {
	Driver string       `mapstructure:"driver" validate:"oneof=local s3"`
	Local  LocalStorage `mapstructure:"local"`
	S3     S3Storage    `mapstructure:"s3"`
}

type LocalStorage struct {
	Root string `mapstructure:"root"`
}

type S3Storage struct {
	Endpoint        string        `mapstructure:"endpoint"`
	Region          string        `mapstructure:"region"`
	Bucket          string        `mapstructure:"bucket"`
	AccessKeyID     string        `mapstructure:"access_key_id"`
	SecretAccessKey string        `mapstructure:"secret_access_key"`
	UseSSL          bool          `mapstructure:"use_ssl"`
	UsePathStyle    bool          `mapstructure:"use_path_style"`
	Prefix          string        `mapstructure:"prefix"`
	PresignTTL      time.Duration `mapstructure:"presign_ttl" validate:"gt=0"`
}

type Session struct {
	Store string `mapstructure:"store" validate:"oneof=memory redis"`
}

type Redis struct {
	URL string `mapstructure:"url"`
}

type Worker struct {
	Count         int           `mapstructure:"count" validate:"min=1"`
	PollInterval  time.Duration `mapstructure:"poll_interval" validate:"gt=0"`
	HealthAddress string        `mapstructure:"health_address"`
}

type Log struct {
	Level string `mapstructure:"level"`
}

type Integrations struct {
	EncryptionKey string `mapstructure:"encryption_key"`
}

type Auth struct {
	// CookieSecure is nil when unset; see CookieSecure.
	CookieSecure *bool `mapstructure:"cookie_secure"`
	// Names is a comma separated list of providers configured in the
	// environment alone, which has no other way to name them.
	Names string `mapstructure:"providers"`
	// Providers are the other keys under auth, by provider name.
	Providers map[string]Provider `mapstructure:",remain"`
}

type Provider struct {
	Type                string              `mapstructure:"type" validate:"required"`
	AllowLogin          bool                `mapstructure:"allow_login"`
	AllowRegister       bool                `mapstructure:"allow_register"`
	AllowGitIntegration bool                `mapstructure:"allow_git_integration"`
	IssuerURL           string              `mapstructure:"issuer_url"`
	TenantID            string              `mapstructure:"tenant_id"`
	BaseURL             string              `mapstructure:"base_url"`
	ClientID            string              `mapstructure:"client_id"`
	ClientSecret        string              `mapstructure:"client_secret"`
	GroupClaimName      string              `mapstructure:"group_claim_name"`
	AdminGroup          string              `mapstructure:"admin_group"`
	GroupTeamMapRemoval bool                `mapstructure:"group_team_map_removal"`
	GroupTeamMap        map[string][]string `mapstructure:"group_team_map"`
}

// Tokens bounds the API tokens of users and service accounts. A token that
// outlives MaxLifetimeDays is refused even when it was issued under a higher
// maximum.
type Tokens struct {
	MaxLifetimeDays int `mapstructure:"max_lifetime_days" validate:"min=1"`
}

// WorkloadIdentity is off without providers.
type WorkloadIdentity struct {
	Providers []WorkloadIdentityProvider `mapstructure:"providers" validate:"unique=Name,dive"`
}

// WorkloadIdentityProvider is an issuer of CI tokens such as GitHub Actions.
// Without JWKSURL the keys come from the issuer's OIDC discovery.
type WorkloadIdentityProvider struct {
	Name    string `mapstructure:"name" validate:"required,slug"`
	Issuer  string `mapstructure:"issuer" validate:"required,https_url"`
	JWKSURL string `mapstructure:"jwks_url" validate:"omitempty,https_url"`
}

// file is config.yaml as decoded and the schema unknownKeys checks against.
// limits only names its keys here; loadLimits parses them.
type file struct {
	Config `mapstructure:",squash"`
	Limits struct {
		ZipMaxSize      any `mapstructure:"zip_max_size"`
		CloneMaxSize    any `mapstructure:"clone_max_size"`
		TagsPerSync     any `mapstructure:"tags_per_sync"`
		BranchesPerSync any `mapstructure:"branches_per_sync"`
		SyncInterval    any `mapstructure:"sync_interval"`
		JobTimeout      any `mapstructure:"job_timeout"`
	} `mapstructure:"limits"`
}

// unsetByDefault are the keys without a default, which the environment only
// reaches when bound.
var unsetByDefault = []string{"auto_migrate", "auth.cookie_secure"}

func setDefaults(v *viper.Viper) {
	v.SetDefault("server_address", "0.0.0.0:6969")
	v.SetDefault("base_url", "http://localhost:6969")
	v.SetDefault("instance.mode", string(ModePublic))
	v.SetDefault("cors.allowed_origins", []string{})
	v.SetDefault("database.dsn", "host=postgres port=5432 user=odoopack password=odoopack dbname=odoopack sslmode=disable")
	v.SetDefault("storage.driver", "local")
	v.SetDefault("storage.local.root", "./data/storage")
	v.SetDefault("storage.s3.endpoint", "")
	v.SetDefault("storage.s3.region", "us-east-1")
	v.SetDefault("storage.s3.bucket", "")
	v.SetDefault("storage.s3.access_key_id", "")
	v.SetDefault("storage.s3.secret_access_key", "")
	v.SetDefault("storage.s3.use_ssl", true)
	v.SetDefault("storage.s3.use_path_style", false)
	v.SetDefault("storage.s3.prefix", "")
	v.SetDefault("storage.s3.presign_ttl", "5m")
	v.SetDefault("session.store", "memory")
	v.SetDefault("dev_mode", false)
	v.SetDefault("redis.url", "redis://localhost:6379/0")
	v.SetDefault("worker.count", 2)
	v.SetDefault("worker.poll_interval", "2s")
	v.SetDefault("worker.health_address", "")
	v.SetDefault("log.level", "info")
	v.SetDefault("integrations.encryption_key", "")
	v.SetDefault("tokens.max_lifetime_days", apitoken.DefaultMaxLifetimeDays)
	setLimitDefaults(v)
}

func Load() (*Config, error) {
	return load(viper.New())
}

func load(v *viper.Viper) (*Config, error) {
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(".")
	setDefaults(v)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	for _, key := range unsetByDefault {
		if err := v.BindEnv(key); err != nil {
			return nil, err
		}
	}
	// Without a file the environment and the defaults carry everything.
	if err := v.ReadInConfig(); err != nil && !errors.As(err, new(viper.ConfigFileNotFoundError)) {
		return nil, fmt.Errorf("config file: %w", err)
	}
	if err := bindProviderEnv(v); err != nil {
		return nil, err
	}

	if err := unknownKeys(v); err != nil {
		return nil, err
	}
	var f file
	if err := v.Unmarshal(&f); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	cfg := f.Config
	errs := validationErrors(validate.Struct(&cfg), "")
	for name, p := range cfg.Auth.Providers {
		errs = append(errs, validationErrors(validate.Struct(p), "auth."+name+".")...)
	}
	limits, err := loadLimits(v)
	if err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	cfg.Limits = limits
	return &cfg, nil
}

// bindProviderEnv binds the environment to the keys of every provider the file
// or auth.providers names, so a secret like AUTH_ACME_CLIENT_SECRET reaches
// Unmarshal. A map like group_team_map has no environment form.
func bindProviderEnv(v *viper.Viper) error {
	names := strings.Split(v.GetString("auth.providers"), ",")
	for name, sub := range v.GetStringMap("auth") {
		if name == "providers" || name == "cookie_secure" {
			continue
		}
		// Unmarshal's own error leaves out which key it was.
		if _, ok := sub.(map[string]any); !ok {
			return fmt.Errorf("auth.%s must be a provider with a type", name)
		}
		names = append(names, name)
	}
	fields := reflect.TypeFor[Provider]()
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		for i := range fields.NumField() {
			f := fields.Field(i)
			if f.Type.Kind() == reflect.Map {
				continue
			}
			if err := v.BindEnv("auth." + name + "." + f.Tag.Get("mapstructure")); err != nil {
				return err
			}
		}
	}
	return nil
}

// unknownKeys names every key of v that no field of file decodes, by its full
// path, which UnmarshalExact's error leaves out below a map.
func unknownKeys(v *viper.Viper) error {
	var unknown []string
	for _, key := range v.AllKeys() {
		path := strings.Split(key, ".")
		if !known(reflect.TypeFor[file](), path) {
			unknown = append(unknown, key)
			continue
		}
		// A list of maps is one key to viper; its items' keys are checked here.
		items, _ := v.Get(key).([]any)
		for i, item := range items {
			fields, _ := item.(map[string]any)
			for field := range fields {
				if !known(reflect.TypeFor[file](), append(slices.Clone(path), field)) {
					unknown = append(unknown, fmt.Sprintf("%s[%d].%s", key, i, field))
				}
			}
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	slices.Sort(unknown)
	return fmt.Errorf("config: unknown keys %s", strings.Join(unknown, ", "))
}

func known(t reflect.Type, path []string) bool {
	if len(path) == 0 {
		return true
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Map:
		return known(t.Elem(), path[1:])
	case reflect.Slice:
		return known(t.Elem(), path)
	case reflect.Struct:
		for i := range t.NumField() {
			f := t.Field(i)
			name, opt, _ := strings.Cut(f.Tag.Get("mapstructure"), ",")
			switch {
			case name == "-":
			case opt == "squash" || opt == "remain":
				if known(f.Type, path) {
					return true
				}
			case name == path[0]:
				return known(f.Type, path[1:])
			}
		}
	}
	return false
}

var slugPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)

var validate = func() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	if err := v.RegisterValidation("slug", func(fl validator.FieldLevel) bool {
		return slugPattern.MatchString(fl.Field().String())
	}); err != nil {
		panic(err)
	}
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		return f.Tag.Get("mapstructure")
	})
	return v
}()

// validationErrors names each failure by its config key and leaves the value
// out, since a value may be a secret.
func validationErrors(err error, prefix string) []error {
	var fields validator.ValidationErrors
	if !errors.As(err, &fields) {
		if err != nil {
			return []error{err}
		}
		return nil
	}
	errs := make([]error, 0, len(fields))
	for _, f := range fields {
		_, key, _ := strings.Cut(f.Namespace(), ".")
		key = prefix + key
		var rule string
		switch f.Tag() {
		case "required":
			rule = "is required"
		case "oneof":
			rule = "must be one of: " + f.Param()
		case "min":
			rule = "must be at least " + f.Param()
		case "gt":
			rule = "must be greater than " + f.Param()
		case "http_url":
			rule = "must be an http or https url"
		case "https_url":
			rule = "must be an https url"
		case "slug":
			rule = "must be at most 32 lower case letters, digits and dashes"
		case "unique":
			rule = "must be unique by " + strings.ToLower(f.Param())
		default:
			rule = "fails " + f.Tag()
		}
		errs = append(errs, fmt.Errorf("%s %s", key, rule))
	}
	return errs
}

// OpenRegistration names the providers that let anybody with an account there
// sign up. On a private instance every signed in user reads all public
// addons, so a public provider such as GitHub needs allow_register false.
func (c *Config) OpenRegistration() []string {
	if c.Instance.Mode != ModePrivate {
		return nil
	}
	var names []string
	for name, p := range c.Auth.Providers {
		if p.AllowLogin && p.AllowRegister {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// MigrateOnStart reports whether the web binary migrates on start.
// Deployments run the migrate binary before the web pods start, so it is off
// unless set; in dev_mode it follows dev_mode, so a local setup needs no
// separate run.
func (c *Config) MigrateOnStart() bool {
	if c.AutoMigrate != nil {
		return *c.AutoMigrate
	}
	return c.DevMode
}

// CookieSecure decides the Secure flag of the session and state cookies.
// Unset, it follows the scheme of baseURL, so an https deployment cannot ship
// cookies a plain http hop would leak. insecure reports an explicit false on an
// https baseURL, which the caller should warn about.
func CookieSecure(baseURL string, explicit *bool) (secure, insecure bool) {
	https := false
	if u, err := url.Parse(baseURL); err == nil {
		https = u.Scheme == "https"
	}
	if explicit == nil {
		return https, false
	}
	return *explicit, https && !*explicit
}
