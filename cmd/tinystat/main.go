package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/mail"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"tinystat/internal/api"
	"tinystat/internal/config"
	"tinystat/internal/database"
	"tinystat/internal/monitor"
	"tinystat/internal/notify"
	"tinystat/web"
)

func main() {
	configPath := flag.String("config", "config.yaml", "Path to configuration file")
	noCron := flag.Bool("no-cron", false, "Disable built-in monitoring loop in serve mode")
	yesFlag := flag.Bool("yes", false, "Skip confirmation prompts")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	args := flag.Args()
	action := "serve"
	if len(args) > 0 {
		action = strings.ToLower(args[0])
	}

	store, err := database.Open(&cfg.Database)
	if err != nil {
		log.Fatalf("Failed to connect database: %v", err)
	}
	defer store.Close()

	switch action {
	case "serve":
		runServe(cfg, store, !*noCron)
	case "cron":
		runCron(cfg, store)
	case "install":
		runInstall(store, *yesFlag)
	case "createuser":
		runCreateUser(store)
	case "changepassword":
		runChangePassword(store)
	case "getconfig":
		runGetConfig(store)
	case "setconfig":
		if len(args) < 3 {
			fmt.Println("Usage: tinystat setconfig <key> <value>")
			os.Exit(1)
		}
		runSetConfig(store, args[1], args[2])
	case "testnotify":
		if len(args) < 2 {
			fmt.Println("Usage: tinystat testnotify <mail|discord|kook|dingtalk|wecom|freemobile> [email]")
			os.Exit(1)
		}
		target := ""
		if len(args) >= 3 {
			target = args[2]
		}
		runTestNotify(cfg, args[1], target)
	default:
		printHelp()
	}
}

func runServe(cfg *config.Config, store *database.Store, withCron bool) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := api.NewServer(cfg, store, web.DistFS())

	if withCron {
		engine := monitor.NewEngine(cfg, store)
		engine.OnStatusChange = srv.InvalidateCache
		go engine.Start(ctx)
		log.Printf("[tinystat] Monitor engine started (interval=%ds)", cfg.General.CheckInterval)
	}
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("[tinystat] HTTP server listening on http://%s", addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[tinystat] HTTP server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("[tinystat] Shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
}

func runCron(cfg *config.Config, store *database.Store) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	engine := monitor.NewEngine(cfg, store)
	log.Printf("[tinystat] Monitor worker started (interval=%ds)", cfg.General.CheckInterval)
	engine.Start(ctx)
}

func runInstall(store *database.Store, skipConfirm bool) {
	if !skipConfirm {
		fmt.Print("Are you sure you want to install? This will overwrite all existing data. (y/n): ")
		reader := bufio.NewReader(os.Stdin)
		line, _ := reader.ReadString('\n')
		if strings.ToLower(strings.TrimSpace(line)) != "y" {
			fmt.Println("Aborted.")
			return
		}
	}
	if err := store.ResetSchema(); err != nil {
		log.Fatalf("Install failed: %v", err)
	}
	fmt.Println("Database installed successfully.")
}

func runCreateUser(store *database.Store) {
	reader := bufio.NewReader(os.Stdin)
	var username, email, password string

	for {
		fmt.Print("Username: ")
		line, _ := reader.ReadString('\n')
		username = strings.TrimSpace(line)
		if len(username) < 4 {
			fmt.Println("Username must be at least 4 characters.")
			continue
		}
		existing, err := store.GetUserByUsername(username)
		if err != nil {
			log.Fatalf("Database error: %v", err)
		}
		if existing != nil {
			fmt.Println("Username already exists.")
			continue
		}
		break
	}

	for {
		fmt.Print("Email: ")
		line, _ := reader.ReadString('\n')
		email = strings.TrimSpace(line)
		if _, err := mail.ParseAddress(email); err != nil {
			fmt.Println("Invalid email address.")
			continue
		}
		existing, err := store.GetUserByEmail(email)
		if err != nil {
			log.Fatalf("Database error: %v", err)
		}
		if existing != nil {
			fmt.Println("Email address already exists.")
			continue
		}
		break
	}

	for {
		fmt.Print("Password: ")
		p1, _ := reader.ReadString('\n')
		password = strings.TrimSpace(p1)
		if len(password) < 6 {
			fmt.Println("Password must be at least 6 characters.")
			continue
		}
		fmt.Print("Confirm password: ")
		p2, _ := reader.ReadString('\n')
		if password != strings.TrimSpace(p2) {
			fmt.Println("Passwords do not match.")
			continue
		}
		break
	}

	hash, salt, err := api.HashPassword(password)
	if err != nil {
		log.Fatalf("Failed to hash password: %v", err)
	}
	if err := store.CreateUser(username, email, hash, salt); err != nil {
		log.Fatalf("Failed to create user: %v", err)
	}
	fmt.Println("User created successfully.")
}

func runChangePassword(store *database.Store) {
	reader := bufio.NewReader(os.Stdin)
	var username, password string

	for {
		fmt.Print("Username: ")
		line, _ := reader.ReadString('\n')
		username = strings.TrimSpace(line)
		if len(username) < 4 {
			fmt.Println("Username must be at least 4 characters.")
			continue
		}
		existing, err := store.GetUserByUsername(username)
		if err != nil {
			log.Fatalf("Database error: %v", err)
		}
		if existing == nil {
			fmt.Println("Username does not exist.")
			continue
		}
		break
	}

	for {
		fmt.Print("Password: ")
		p1, _ := reader.ReadString('\n')
		password = strings.TrimSpace(p1)
		if len(password) < 6 {
			fmt.Println("Password must be at least 6 characters.")
			continue
		}
		fmt.Print("Confirm password: ")
		p2, _ := reader.ReadString('\n')
		if password != strings.TrimSpace(p2) {
			fmt.Println("Passwords do not match.")
			continue
		}
		break
	}

	hash, salt, err := api.HashPassword(password)
	if err != nil {
		log.Fatalf("Failed to hash password: %v", err)
	}
	if err := store.UpdateUserPassword(username, hash, salt); err != nil {
		log.Fatalf("Failed to update password: %v", err)
	}
	fmt.Println("Password changed successfully.")
}

func runGetConfig(store *database.Store) {
	cfg, err := store.GetSiteConfig()
	if err != nil {
		log.Fatalf("Database error: %v", err)
	}
	for k, v := range cfg {
		fmt.Printf("%s: %s\n", k, v)
	}
}

func runSetConfig(store *database.Store, key, value string) {
	if err := store.SetSiteConfig(strings.ToLower(key), value); err != nil {
		log.Fatalf("Failed to set config: %v", err)
	}
	fmt.Println("Config updated successfully.")
}

func runTestNotify(cfg *config.Config, channel, target string) {
	var err error
	switch strings.ToLower(channel) {
	case "mail", "email":
		if target == "" {
			fmt.Print("Input email address to send test email to: ")
			reader := bufio.NewReader(os.Stdin)
			line, _ := reader.ReadString('\n')
			target = strings.TrimSpace(line)
		}
		err = notify.SendEmail(&cfg.SMTP, target, "Test Email", "This is a test email from TinyStat-Go.")
	case "discord":
		err = notify.SendDiscord(cfg, "Test", "Normal", "This is a test message.")
	case "kook":
		err = notify.SendKook(cfg, "Test", "Normal", "This is a test message.")
	case "dingtalk":
		err = notify.SendDingTalk(cfg, "Test", "Normal", "This is a test message.")
	case "wecom":
		err = notify.SendWeCom(cfg, "Test", "Normal", "This is a test message.")
	case "freemobile":
		err = notify.SendFreeMobile(cfg, "Test", "Normal", "This is a test message.")
	default:
		fmt.Printf("Unknown channel: %s\n", channel)
		os.Exit(1)
	}
	if err != nil {
		log.Fatalf("Test notification failed: %v", err)
	}
	fmt.Println("Test notification sent successfully.")
}

func printHelp() {
	fmt.Println("Usage: tinystat [flags] <action>")
	fmt.Println("Actions:")
	fmt.Println("  serve           Start HTTP server and built-in monitor (default)")
	fmt.Println("  cron            Run monitor worker only")
	fmt.Println("  install         Initialize/reset database tables")
	fmt.Println("  createuser      Create a new admin user")
	fmt.Println("  changepassword  Change user password")
	fmt.Println("  getconfig       Print site config")
	fmt.Println("  setconfig       Set site config <key> <value>")
	fmt.Println("  testnotify      Send test notification <channel>")
}
