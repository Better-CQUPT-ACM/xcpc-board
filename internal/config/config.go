// Package config reads server settings. Admin and Hydro credentials are separate.
package config

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
	"golang.org/x/term"
)

type Hydro struct {
	Origin, ContestURL, Username, Password string
}

type Config struct {
	Hydro                    Hydro
	Listen, DataDir          string
	AdminUser, AdminPassword string
	SecureCookies            bool
	Demo, Trial, Once        bool
}

func Parse(args []string) (Config, error) {
	var c Config
	fs := flag.NewFlagSet("xcpc-board", flag.ContinueOnError)
	fs.BoolVar(&c.Demo, "demo", false, "本机虚构赛事，不读取配置或连接 Hydro")
	fs.BoolVar(&c.Once, "once", false, "仅启动时同步一次，关闭自动同步")
	fs.BoolVar(&c.Trial, "try", false, "在本机终端临时输入 Hydro 比赛和凭据")
	fs.StringVar(&c.Listen, "listen", "", "覆盖监听地址")
	env := fs.String("env", ".env", "配置文件路径")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if fs.NArg() != 0 || c.Demo && c.Trial {
		return c, errors.New("请检查启动参数，-demo 与 -try 不可同时使用")
	}
	var file map[string]string
	if !c.Demo && !c.Trial {
		var err error
		file, err = godotenv.Read(*env)
		if err != nil && (!os.IsNotExist(err) || *env != ".env") {
			return c, errors.New("无法载入配置文件，请检查路径和格式")
		}
	}
	value := func(key, fallback string) string {
		if !c.Demo && !c.Trial {
			if v, ok := os.LookupEnv(key); ok {
				return v
			}
			// Empty fields in a copied .env.example use the program defaults.
			if v := file[key]; v != "" {
				return v
			}
		}
		return fallback
	}
	if c.Listen == "" {
		c.Listen = value("BOARD_LISTEN", "127.0.0.1:8790")
		if c.Trial {
			c.Listen = "127.0.0.1:8791"
		}
	}
	if c.Demo || c.Trial {
		host, _, err := net.SplitHostPort(c.Listen)
		if err != nil || host != "localhost" && !net.ParseIP(host).IsLoopback() {
			return c, errors.New("临时预览只支持本机回环地址")
		}
		if c.Trial {
			c.Hydro, err = interactiveHydro()
		}
		return c, err
	}
	c.DataDir = strings.TrimSpace(value("BOARD_DATA_DIR", "data"))
	if c.DataDir == "" {
		return c, errors.New("BOARD_DATA_DIR 不能为空")
	}
	c.AdminUser = strings.TrimSpace(value("BOARD_ADMIN_USER", "admin"))
	c.AdminPassword = value("BOARD_ADMIN_PASSWORD", "")
	secureCookies, err := strconv.ParseBool(value("BOARD_SECURE_COOKIE", "false"))
	if err != nil {
		return c, errors.New("BOARD_SECURE_COOKIE 应为 true 或 false")
	}
	c.SecureCookies = secureCookies
	c.Hydro = Hydro{
		Origin:     strings.TrimSpace(value("HYDRO_ORIGIN", "")),
		ContestURL: strings.TrimSpace(value("HYDRO_CONTEST_URL", "")),
		Username:   strings.TrimSpace(value("HYDRO_USERNAME", "admin")),
		Password:   value("HYDRO_PASSWORD", ""),
	}
	if c.Hydro.Username == "" {
		c.Hydro.Username = "admin"
	}
	if c.Hydro.Origin == "" && c.Hydro.ContestURL == "" {
		return c, errors.New("请先在 .env 指定可信的 Hydro 站点 HYDRO_ORIGIN")
	}
	if v := value("PUBLISH_PROFILES", "true"); !strings.EqualFold(v, "true") || value("BOARD_ROSTER", "") != "" {
		return c, errors.New("本版使用 displayName 与后台 XLSX 名单，请确认公开设置后移除旧的 PUBLISH_PROFILES 和 BOARD_ROSTER")
	}
	return c, nil
}

// This mode deliberately ignores stored credentials. The URL and password
// come from the same terminal session and never appear in process arguments.
func interactiveHydro() (Hydro, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return Hydro{}, errors.New("-try 需要交互式终端，请在 PowerShell 或终端中运行")
	}
	in := bufio.NewReader(os.Stdin)
	fmt.Print("Hydro 比赛页或普通榜单链接 > ")
	contest, err := in.ReadString('\n')
	if err != nil {
		return Hydro{}, err
	}
	fmt.Print("登录用户名（直接回车使用 admin） > ")
	account, err := in.ReadString('\n')
	if err != nil {
		return Hydro{}, err
	}
	account = strings.TrimSpace(account)
	if account == "" {
		account = "admin"
	}
	fmt.Print("Hydro 密码（输入隐藏，留空以游客身份读取） > ")
	password, err := term.ReadPassword(fd)
	fmt.Println()
	if err != nil {
		return Hydro{}, errors.New("未能读取密码")
	}
	defer clear(password)
	return Hydro{ContestURL: strings.TrimSpace(contest), Username: account, Password: string(password)}, nil
}
