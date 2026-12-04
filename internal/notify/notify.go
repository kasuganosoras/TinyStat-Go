package notify

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/smtp"
	"net/url"
	"strings"
	"time"

	"tinystat/internal/config"
	"tinystat/internal/database"
	"tinystat/internal/i18n"
)

var httpClient = &http.Client{
	Timeout: 10 * time.Second,
}

// SendAll dispatches notifications to all enabled channels and matching email subscribers.
func SendAll(cfg *config.Config, store *database.Store, serviceID int64, serviceName, status, reason string) {
	loc := cfg.General.Locale
	statusText := i18n.T(loc, "status.label."+status)
	if strings.TrimSpace(reason) == "" {
		reason = i18n.T(loc, "notify.reason.none")
	}

	if cfg.Notify.Email && store != nil {
		subject := i18n.TF(loc, "notify.email.title", serviceName)
		body := i18n.TF(loc, "notify.email.content", serviceName, statusText, reason)
		sentEmails := make(map[string]struct{})

		if users, err := store.GetAllUsers(); err != nil {
			log.Printf("[notify] failed to load users for email: %v", err)
		} else {
			for _, u := range users {
				email := strings.TrimSpace(u.Email)
				if email == "" {
					continue
				}
				sentEmails[strings.ToLower(email)] = struct{}{}
				if err := SendEmail(&cfg.SMTP, email, subject, body); err != nil {
					log.Printf("[notify] email to %s failed: %v", email, err)
				}
			}
		}

		if subs, err := store.GetSubscriptionsForService(serviceID); err != nil {
			log.Printf("[notify] failed to load subscriptions: %v", err)
		} else {
			for _, sub := range subs {
				email := strings.TrimSpace(sub.Email)
				if email == "" {
					continue
				}
				if _, already := sentEmails[strings.ToLower(email)]; already {
					continue
				}
				sentEmails[strings.ToLower(email)] = struct{}{}
				if err := SendEmail(&cfg.SMTP, email, subject, body); err != nil {
					log.Printf("[notify] subscriber email to %s failed: %v", email, err)
				}
			}
		}
	}

	if cfg.Notify.Discord {
		if err := SendDiscord(cfg, serviceName, statusText, reason); err != nil {
			log.Printf("[notify] discord failed: %v", err)
		}
	}
	if cfg.Notify.Kook {
		if err := SendKook(cfg, serviceName, statusText, reason); err != nil {
			log.Printf("[notify] kook failed: %v", err)
		}
	}
	if cfg.Notify.DingTalk {
		if err := SendDingTalk(cfg, serviceName, statusText, reason); err != nil {
			log.Printf("[notify] dingtalk failed: %v", err)
		}
	}
	if cfg.Notify.WeCom {
		if err := SendWeCom(cfg, serviceName, statusText, reason); err != nil {
			log.Printf("[notify] wecom failed: %v", err)
		}
	}
	if cfg.Notify.FreeMobile {
		if err := SendFreeMobile(cfg, serviceName, statusText, reason); err != nil {
			log.Printf("[notify] freemobile failed: %v", err)
		}
	}
}

func sanitizeHeader(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", "")
	return s
}

// SendEmail sends an HTML email via SMTP (plain, STARTTLS, or implicit SSL/TLS).
func SendEmail(cfg *config.SMTPConfig, to, subject, htmlBody string) error {
	addr := fmt.Sprintf("%s:%d", cfg.Host, cfg.Port)
	from := sanitizeHeader(cfg.From)
	to = sanitizeHeader(to)
	subject = sanitizeHeader(subject)

	encodedSubject := "=?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?="
	msg := strings.Join([]string{
		"From: " + from,
		"To: " + to,
		"Subject: " + encodedSubject,
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=UTF-8",
		"",
		htmlBody,
	}, "\r\n")

	tlsCfg := &tls.Config{
		ServerName:         cfg.Host,
		InsecureSkipVerify: !cfg.VerifyCert,
	}

	var client *smtp.Client
	var err error

	mode := strings.ToLower(strings.TrimSpace(cfg.Mode))
	if mode == "ssl" {
		conn, err := tls.Dial("tcp", addr, tlsCfg)
		if err != nil {
			return err
		}
		client, err = smtp.NewClient(conn, cfg.Host)
		if err != nil {
			_ = conn.Close()
			return err
		}
	} else {
		client, err = smtp.Dial(addr)
		if err != nil {
			return err
		}
		if mode == "tls" {
			if ok, _ := client.Extension("STARTTLS"); ok {
				if err := client.StartTLS(tlsCfg); err != nil {
					_ = client.Close()
					return err
				}
			}
		}
	}
	defer client.Close()

	if cfg.User != "" {
		auth := smtp.PlainAuth("", cfg.User, cfg.Pass, cfg.Host)
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// SendDiscord sends an embed card to a Discord webhook.
func SendDiscord(cfg *config.Config, serviceName, statusText, reason string) error {
	loc := cfg.General.Locale
	endpoint := fmt.Sprintf("https://discord.com/api/webhooks/%s/%s",
		url.PathEscape(cfg.Discord.Channel), url.PathEscape(cfg.Discord.Token))
	payload := map[string]any{
		"username": cfg.Discord.Username,
		"embeds": []map[string]any{
			{
				"fields": []map[string]any{
					{
						"name":  i18n.T(loc, "notify.card.title"),
						"value": i18n.T(loc, "notify.card.description"),
					},
					{
						"name":   i18n.T(loc, "notify.card.field.service"),
						"value":  serviceName,
						"inline": true,
					},
					{
						"name":   i18n.T(loc, "notify.card.field.status"),
						"value":  statusText,
						"inline": true,
					},
					{
						"name":  i18n.T(loc, "notify.card.field.reason"),
						"value": reason,
					},
				},
			},
		},
	}
	return postJSON(endpoint, payload, nil)
}

// SendKook sends a Kook card message to a channel.
func SendKook(cfg *config.Config, serviceName, statusText, reason string) error {
	loc := cfg.General.Locale
	fields := []map[string]string{
		{
			"type":    "kmarkdown",
			"content": fmt.Sprintf("**%s**\n%s", i18n.T(loc, "notify.card.field.service"), serviceName),
		},
		{
			"type":    "kmarkdown",
			"content": fmt.Sprintf("**%s**\n%s", i18n.T(loc, "notify.card.field.status"), statusText),
		},
		{
			"type":    "kmarkdown",
			"content": fmt.Sprintf("**%s**\n%s", i18n.T(loc, "notify.card.field.reason"), reason),
		},
	}
	card := []map[string]any{
		{
			"type":  "card",
			"theme": "secondary",
			"size":  "lg",
			"modules": []map[string]any{
				{
					"type": "section",
					"text": map[string]string{
						"type":    "kmarkdown",
						"content": fmt.Sprintf("**%s**", i18n.T(loc, "notify.card.title")),
					},
				},
				{"type": "divider"},
				{
					"type": "section",
					"text": map[string]any{
						"type":   "paragraph",
						"cols":   2,
						"fields": fields,
					},
				},
				{
					"type": "context",
					"elements": []map[string]string{
						{"type": "kmarkdown", "content": "Powered by TinyStat"},
					},
				},
			},
		},
	}
	cardJSON, err := json.Marshal(card)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"channel_id": cfg.Kook.Channel,
		"content":    string(cardJSON),
		"type":       10,
	}
	headers := map[string]string{
		"Authorization": "Bot " + cfg.Kook.Token,
	}
	return postJSON("https://www.kookapp.cn/api/v3/message/create", payload, headers)
}

// SendDingTalk sends a signed markdown message to a DingTalk robot webhook.
func SendDingTalk(cfg *config.Config, serviceName, statusText, reason string) error {
	loc := cfg.General.Locale
	ts := time.Now().UnixMilli()
	stringToSign := fmt.Sprintf("%d\n%s", ts, cfg.DingTalk.Secret)
	mac := hmac.New(sha256.New, []byte(cfg.DingTalk.Secret))
	mac.Write([]byte(stringToSign))
	sign := url.QueryEscape(base64.StdEncoding.EncodeToString(mac.Sum(nil)))

	endpoint := fmt.Sprintf("https://oapi.dingtalk.com/robot/send?access_token=%s&timestamp=%d&sign=%s",
		url.QueryEscape(cfg.DingTalk.Token), ts, sign)

	payload := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"title": i18n.T(loc, "notify.dingtalk.title"),
			"text":  i18n.TF(loc, "notify.dingtalk.content", serviceName, statusText, reason),
		},
	}
	return postJSON(endpoint, payload, nil)
}

// SendWeCom sends a markdown message to a WeCom webhook.
func SendWeCom(cfg *config.Config, serviceName, statusText, reason string) error {
	loc := cfg.General.Locale
	endpoint := fmt.Sprintf("https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=%s", url.QueryEscape(cfg.WeCom.Key))
	payload := map[string]any{
		"msgtype": "markdown",
		"markdown": map[string]string{
			"content": i18n.TF(loc, "notify.wecom.content", serviceName, statusText, reason),
		},
	}
	return postJSON(endpoint, payload, nil)
}

// SendFreeMobile sends an SMS notification via the FreeMobile API.
func SendFreeMobile(cfg *config.Config, serviceName, statusText, reason string) error {
	loc := cfg.General.Locale
	msg := i18n.TF(loc, "notify.freemobile.content", serviceName, statusText, reason)
	endpoint := fmt.Sprintf("https://smsapi.free-mobile.fr/sendmsg?user=%s&pass=%s&msg=%s",
		url.QueryEscape(cfg.FreeMobile.User),
		url.QueryEscape(cfg.FreeMobile.Pass),
		url.QueryEscape(msg),
	)
	resp, err := httpClient.Get(endpoint)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("freemobile status %d", resp.StatusCode)
	}
	return nil
}

func postJSON(endpoint string, payload any, headers map[string]string) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("webhook status %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}
