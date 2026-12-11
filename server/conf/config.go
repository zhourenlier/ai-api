// Package conf loads the shared service configuration.
package conf

import (
	"flag"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"github.com/google/wire"
	"github.com/spf13/viper"
)

type Http struct {
	Host string `yaml:"host" mapstructure:"host"`
	Port uint64 `yaml:"port" mapstructure:"port"`
	Mode string `yaml:"mode" mapstructure:"mode"`
}

type Server struct {
	Http    Http   `yaml:"http" mapstructure:"http"`
	Env     string `yaml:"env" mapstructure:"env"`
	Service string `yaml:"service" mapstructure:"service"`
}

func (s Server) Address() string {
	return net.JoinHostPort(s.Http.Host, fmt.Sprintf("%d", s.Http.Port))
}

type Admin struct {
	Http Http `yaml:"http" mapstructure:"http"`
}
type Other struct {
	TemplatePath string   `yaml:"template_path" mapstructure:"template_path"`
	AllowOrigins []string `yaml:"allow_origins" mapstructure:"allow_origins"`
}
type Redis struct {
	Addr         string        `yaml:"addr" mapstructure:"addr"`
	Password     string        `yaml:"password" mapstructure:"password"`
	Prefix       string        `yaml:"prefix" mapstructure:"prefix"`
	Db           int           `yaml:"db" mapstructure:"db"`
	ReadTimeout  time.Duration `yaml:"read_timeout" mapstructure:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout" mapstructure:"write_timeout"`
}
type Database struct {
	Driver string `yaml:"driver" mapstructure:"driver"`
	Source string `yaml:"source" mapstructure:"source"`
}
type Data struct {
	Redis     Redis               `yaml:"redis" mapstructure:"redis"`
	Database  Database            `yaml:"database" mapstructure:"database"`
	Databases map[string]Database `yaml:"databases" mapstructure:"databases"`
}

func (d Data) DefaultDatabase() Database {
	if db, ok := d.Databases["default"]; ok && db.Driver != "" && db.Source != "" {
		return db
	}
	return d.Database
}

type Smtp struct {
	From     string `yaml:"from"`
	Host     string `yaml:"host"`
	Port     int32  `yaml:"port"`
	Identity string `yaml:"identity"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	Tls      bool   `yaml:"tls"`
}
type RabbitMQ struct {
	Source string `yaml:"source" mapstructure:"source"`
	Prefix string `yaml:"prefix" mapstructure:"prefix"`
}
type JwtAuth struct {
	Key           string        `yaml:"key" mapstructure:"key"`
	ExpireTimeout time.Duration `yaml:"expire_timeout" mapstructure:"expire_timeout"`
}
type Upload struct {
	LocalDir string `yaml:"local_dir" mapstructure:"local_dir"`
	BaseURL  string `yaml:"base_url" mapstructure:"base_url"`
	MaxMB    int64  `yaml:"max_mb" mapstructure:"max_mb"`
}
type WechatMiniProgram struct {
	AppID     string `yaml:"app_id" mapstructure:"app_id"`
	AppSecret string `yaml:"app_secret" mapstructure:"app_secret"`
}

// Worker is the only project-specific extension to the reference configuration.
type Worker struct {
	Enabled     bool `yaml:"enabled" mapstructure:"enabled"`
	MaxAttempts int  `yaml:"max_attempts" mapstructure:"max_attempts"`
}
type Configs struct {
	Server            Server            `yaml:"server" mapstructure:"server"`
	Admin             Admin             `yaml:"admin" mapstructure:"admin"`
	Data              Data              `yaml:"data" mapstructure:"data"`
	Smtp              Smtp              `yaml:"smtp" mapstructure:"smtp"`
	RabbitMQ          RabbitMQ          `yaml:"rabbitmq" mapstructure:"rabbitmq"`
	Other             Other             `yaml:"other" mapstructure:"other"`
	JwtAuth           JwtAuth           `yaml:"jwt_auth" mapstructure:"jwt_auth"`
	Upload            Upload            `yaml:"upload" mapstructure:"upload"`
	WechatMiniProgram WechatMiniProgram `yaml:"wechat_miniprogram" mapstructure:"wechat_miniprogram"`
	Worker            Worker            `yaml:"worker" mapstructure:"worker"`
}

var configPath string
var flagOnce sync.Once

func initFlag() {
	flagOnce.Do(func() { flag.StringVar(&configPath, "config", "", "配置文件路径") })
}

// NewConfig preserves the reference project's flag-driven configuration contract.
func NewConfig() *Configs {
	initFlag()
	if !flag.Parsed() {
		flag.Parse()
	}
	fileName := configPath
	if fileName == "" {
		fileName = os.Getenv("CONFIG_FILE")
	}
	if fileName == "" {
		fileName = "deploy/configs/config.yaml"
	}
	v := viper.New()
	v.SetConfigType("yaml")
	v.SetConfigFile(fileName)
	if err := v.ReadInConfig(); err != nil {
		panic(fmt.Errorf("read config %q: %w", fileName, err))
	}
	config := new(Configs)
	if err := v.Unmarshal(config); err != nil {
		panic(fmt.Errorf("unmarshal config: %w", err))
	}
	if config.Server.Http.Host == "" {
		config.Server.Http.Host = "0.0.0.0"
	}
	if config.Worker.MaxAttempts <= 0 {
		config.Worker.MaxAttempts = 3
	}
	return config
}

var ProviderConfSet = wire.NewSet(NewConfig)
