package runner

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rroethof/ansible-ui/internal/model"
)

var outage = regexp.MustCompile(`(?i)(?:HTTP(?: Error| Code:|/[12](?:\.1)?)? |status code[: ]+)(429|500|502|503|504)\b|temporary failure in name resolution|connection (?:timed out|reset)|read timed out|network is unreachable|no such host`)
var retryAfter = regexp.MustCompile(`(?i)retry-after:\s*(\d+)`)
var blocked sync.Map

func transient(text string) (time.Duration, bool) {
	if !outage.MatchString(text) {
		return 0, false
	}
	lower := strings.ToLower(text)
	for _, v := range []string{"certificate", "tls", "unauthorized", "forbidden", "signature", "checksum", "authentication", "401 ", "403 "} {
		if strings.Contains(lower, v) {
			return 0, false
		}
	}
	if m := retryAfter.FindStringSubmatch(text); len(m) > 0 {
		n, err := strconv.Atoi(m[1])
		if err != nil || n > 30 {
			return 0, false
		}
		return time.Duration(n) * time.Second, true
	}
	if strings.Contains(lower, "retry-after:") {
		return 0, false
	}
	return 0, true
}

// The CLI may print URLs containing credentials. Keep a bounded tail for
// classification only and emit structured, non-sensitive progress instead.
func managedInstall(spec model.ExecSpec, file string, log func(string, ...any)) error {
	source := spec.Env["ANSIBLE_GALAXY_SERVER_ANSIBLE_UI_URL"]
	if until, ok := blocked.Load(source); ok && time.Now().Before(until.(time.Time)) {
		return fmt.Errorf("Galaxy source temporarily unavailable; retry after circuit cooldown")
	}
	for attempt := 0; attempt < 3; attempt++ {
		gp, err := StartGalaxy(file, spec)
		if err != nil {
			return err
		}
		timer := time.AfterFunc(120*time.Second, func() { gp.Cancel() })
		var tail string
		buf := make([]byte, 8192)
		for {
			n, e := gp.Read(buf)
			tail += string(buf[:n])
			if len(tail) > 32768 {
				tail = tail[len(tail)-32768:]
			}
			if e != nil || n == 0 {
				break
			}
		}
		code := gp.Wait()
		timer.Stop()
		if code == 0 {
			blocked.Delete(source)
			return nil
		}
		delay, temporary := transient(tail)
		if !temporary {
			return fmt.Errorf("Galaxy installation failed (exit %d); check source, trust and requirements", code)
		}
		reason := "network failure"
		if m := outage.FindStringSubmatch(tail); len(m) > 1 && m[1] != "" {
			reason = "HTTP " + m[1]
		}
		if attempt == 2 {
			blocked.Store(source, time.Now().Add(time.Minute))
			return fmt.Errorf("Galaxy unavailable (%s); previous cache retained", reason)
		}
		delay = max(delay, time.Second<<attempt) + time.Duration(rand.IntN(500))*time.Millisecond
		if spec.WindowEnd != nil && time.Now().Add(delay).After(*spec.WindowEnd) {
			return fmt.Errorf("Galaxy retry would exceed maintenance window")
		}
		galaxyRetries.Add(1)
		log("Galaxy %s · retry %d/2 in %s", reason, attempt+1, delay)
		time.Sleep(delay)
	}
	return errBundle
}
