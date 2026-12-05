package monitor

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"tinystat/internal/config"
	"tinystat/internal/database"
	"tinystat/internal/model"
	"tinystat/internal/notify"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

// CheckResult holds the outcome of a single service probe.
type CheckResult struct {
	Success bool
	Reason  string
}

// Engine periodically probes all configured services concurrently.
type Engine struct {
	cfg            *config.Config
	store          *database.Store
	mu             sync.Mutex
	OnStatusChange func()
}

// NewEngine creates a new monitoring engine.
func NewEngine(cfg *config.Config, store *database.Store) *Engine {
	return &Engine{cfg: cfg, store: store}
}

// Start runs the monitoring loop until ctx is canceled.
func (e *Engine) Start(ctx context.Context) {
	interval := time.Duration(e.cfg.General.CheckInterval) * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	e.RunOnce(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.RunOnce(ctx)
		}
	}
}

// RunOnce checks all services once using bounded concurrency.
func (e *Engine) RunOnce(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()

	services, err := e.store.GetServices()
	if err != nil {
		log.Printf("[monitor] failed to load services: %v", err)
		return
	}
	if len(services) == 0 {
		return
	}

	const maxWorkers = 20
	sem := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup

	for _, svc := range services {
		svc := svc
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()

			res := e.CheckService(ctx, svc)
			if res.Success {
				log.Printf("[monitor] Service %s (%s) is online", svc.Name, svc.Host)
			} else {
				log.Printf("[monitor] Service %s (%s) is offline, reason: %s", svc.Name, svc.Host, res.Reason)
			}
			e.applyResult(svc, res)
		}()
	}
	wg.Wait()
}

// CheckService executes the appropriate probe for a service.
func (e *Engine) CheckService(ctx context.Context, svc model.Service) CheckResult {
	timeout := time.Duration(e.cfg.General.TimeoutSec) * time.Second
	switch svc.Type {
	case "http":
		return CheckHTTP(ctx, svc, timeout)
	case "tcp":
		return CheckTCP(ctx, svc.Host, svc.Port, timeout)
	case "udp":
		return CheckUDP(ctx, svc.Host, svc.Port, timeout)
	case "icmp":
		return CheckICMP(ctx, svc.Host, timeout)
	default:
		return CheckResult{Success: false, Reason: "Unsupported service type: " + svc.Type}
	}
}

func (e *Engine) applyResult(svc model.Service, res CheckResult) {
	today := time.Now().Format("2006.01.02")

	if res.Success {
		if err := e.store.ResetServiceFailure(svc.ID); err != nil {
			log.Printf("[monitor] reset failure for %d failed: %v", svc.ID, err)
		}
		e.updateDayStatus(svc, today, "normal", "")
		return
	}

	failures, err := e.store.IncrementServiceFailure(svc.ID)
	if err != nil {
		log.Printf("[monitor] increment failure for %d failed: %v", svc.ID, err)
		return
	}

	if failures >= e.cfg.General.ErrFailure {
		e.updateDayStatus(svc, today, "error", res.Reason)
	} else if failures >= e.cfg.General.WarnFailure {
		e.updateDayStatus(svc, today, "warning", res.Reason)
	} else {
		// Ensure a day record exists even before warning threshold is reached.
		existing, err := e.store.GetDayStatus(svc.ID, today)
		if err == nil && existing == nil {
			_ = e.store.UpsertDayStatus(svc.ID, today, "normal", []model.StatusIncident{})
		}
	}
}

func (e *Engine) updateDayStatus(svc model.Service, date, newStatus, reason string) {
	existing, err := e.store.GetDayStatus(svc.ID, date)
	if err != nil {
		log.Printf("[monitor] get day status for %d failed: %v", svc.ID, err)
		return
	}

	now := time.Now().Unix()

	if existing == nil {
		if err := e.store.ClosePreviousOpenIncidents(svc.ID, date); err != nil {
			log.Printf("[monitor] close previous incidents for %d failed: %v", svc.ID, err)
		}
		incidents := []model.StatusIncident{}
		if newStatus != "normal" {
			incidents = append(incidents, model.StatusIncident{
				Start:  now,
				End:    nil,
				Status: newStatus,
				Reason: reason,
			})
		}
		if err := e.store.UpsertDayStatus(svc.ID, date, newStatus, incidents); err != nil {
			log.Printf("[monitor] insert day status for %d failed: %v", svc.ID, err)
			return
		}
		if e.OnStatusChange != nil {
			e.OnStatusChange()
		}
		if newStatus != "normal" {
			go notify.SendAll(e.cfg, e.store, svc.ID, svc.Name, newStatus, reason)
		}
		return
	}

	if existing.Status == newStatus {
		return
	}

	incidents := existing.Incident
	for i := range incidents {
		if incidents[i].End == nil {
			endTs := now
			incidents[i].End = &endTs
		}
	}

	// Only record incident intervals for degraded/error states; recovery just closes the open interval.
	if newStatus != "normal" {
		incidents = append(incidents, model.StatusIncident{
			Start:  now,
			End:    nil,
			Status: newStatus,
			Reason: reason,
		})
	} else {
		if err := e.store.ClosePreviousOpenIncidents(svc.ID, date); err != nil {
			log.Printf("[monitor] close previous incidents on recovery for %d failed: %v", svc.ID, err)
		}
	}

	if err := e.store.UpsertDayStatus(svc.ID, date, newStatus, incidents); err != nil {
		log.Printf("[monitor] update day status for %d failed: %v", svc.ID, err)
		return
	}
	if e.OnStatusChange != nil {
		e.OnStatusChange()
	}
	go notify.SendAll(e.cfg, e.store, svc.ID, svc.Name, newStatus, reason)
}

// CheckHTTP probes an HTTP/HTTPS endpoint.
func CheckHTTP(ctx context.Context, svc model.Service, timeout time.Duration) CheckResult {
	parsed, err := url.Parse(svc.Host)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return CheckResult{Success: false, Reason: "Invalid HTTP URL"}
	}

	method := strings.ToUpper(strings.TrimSpace(svc.Extra.Method))
	if method == "" {
		method = http.MethodGet
	}

	var bodyReader io.Reader
	if svc.Extra.Data != "" && (method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch) {
		bodyReader = strings.NewReader(svc.Extra.Data)
	}

	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, method, svc.Host, bodyReader)
	if err != nil {
		return CheckResult{Success: false, Reason: err.Error()}
	}

	for _, h := range svc.Extra.Headers {
		if strings.ContainsAny(h, "\r\n") {
			continue
		}
		parts := strings.SplitN(h, ":", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			val := strings.TrimSpace(parts[1])
			if key != "" {
				req.Header.Add(key, val)
			}
		}
	}

	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: !svc.Extra.SSLVerify,
		},
		DisableKeepAlives: true,
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}

	resp, err := client.Do(req)
	if err != nil {
		return CheckResult{Success: false, Reason: fmt.Sprintf("HTTP request error: %v", err)}
	}
	defer resp.Body.Close()

	// Limit read to 2 MiB to prevent memory exhaustion.
	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return CheckResult{Success: false, Reason: fmt.Sprintf("HTTP read error: %v", err)}
	}

	if svc.Status != nil && *svc.Status > 0 && resp.StatusCode != *svc.Status {
		return CheckResult{
			Success: false,
			Reason:  fmt.Sprintf("HTTP status code error: %d, expected %d", resp.StatusCode, *svc.Status),
		}
	}

	if svc.Response != "" && !strings.Contains(string(bodyBytes), svc.Response) {
		return CheckResult{
			Success: false,
			Reason:  fmt.Sprintf("HTTP response error: expected substring %q not found", svc.Response),
		}
	}

	return CheckResult{Success: true}
}

// CheckTCP probes a TCP host:port.
func CheckTCP(ctx context.Context, host string, port int, timeout time.Duration) CheckResult {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return CheckResult{Success: false, Reason: err.Error()}
	}
	_ = conn.Close()
	return CheckResult{Success: true}
}

// CheckUDP probes a UDP host:port.
func CheckUDP(ctx context.Context, host string, port int, timeout time.Duration) CheckResult {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "udp", addr)
	if err != nil {
		return CheckResult{Success: false, Reason: err.Error()}
	}
	_ = conn.Close()
	return CheckResult{Success: true}
}

// CheckICMP sends an ICMP Echo Request to the target host and awaits an Echo Reply.
func CheckICMP(ctx context.Context, host string, timeout time.Duration) CheckResult {
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return CheckResult{Success: false, Reason: fmt.Sprintf("DNS lookup failed: %v", err)}
	}

	targetIP := ips[0].IP
	isV6 := targetIP.To4() == nil

	var network, listenAddr string
	var proto int
	var reqType icmp.Type
	var replyType icmp.Type

	if isV6 {
		network = "udp6"
		listenAddr = "::"
		proto = 58
		reqType = ipv6.ICMPTypeEchoRequest
		replyType = ipv6.ICMPTypeEchoReply
	} else {
		network = "udp4"
		listenAddr = "0.0.0.0"
		proto = 1
		reqType = ipv4.ICMPTypeEcho
		replyType = ipv4.ICMPTypeEchoReply
	}

	conn, err := icmp.ListenPacket(network, listenAddr)
	var dst net.Addr = &net.UDPAddr{IP: targetIP}
	if err != nil {
		// Fall back to raw ICMP socket if unprivileged ICMP is disabled.
		if isV6 {
			network = "ip6:ipv6-icmp"
		} else {
			network = "ip4:icmp"
		}
		conn, err = icmp.ListenPacket(network, listenAddr)
		if err != nil {
			return CheckResult{Success: false, Reason: "Failed to open ICMP socket: " + err.Error()}
		}
		dst = &net.IPAddr{IP: targetIP}
	}
	defer conn.Close()

	id := os.Getpid() & 0xffff
	msg := icmp.Message{
		Type: reqType,
		Code: 0,
		Body: &icmp.Echo{
			ID:   id,
			Seq:  1,
			Data: []byte("TinyStat-Ping"),
		},
	}
	wb, err := msg.Marshal(nil)
	if err != nil {
		return CheckResult{Success: false, Reason: err.Error()}
	}

	_ = conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.WriteTo(wb, dst); err != nil {
		return CheckResult{Success: false, Reason: err.Error()}
	}

	rb := make([]byte, 1500)
	for {
		n, _, err := conn.ReadFrom(rb)
		if err != nil {
			return CheckResult{Success: false, Reason: "Request timeout: " + err.Error()}
		}
		rm, err := icmp.ParseMessage(proto, rb[:n])
		if err != nil {
			continue
		}
		if rm.Type == replyType {
			return CheckResult{Success: true}
		}
	}
}
