package scheduler

import (
	"fmt"
	"strings"
	"sync"

	"github.com/gangz1o/clash4docker/internal/config"
	"github.com/robfig/cron/v3"
)

type Scheduler struct {
	mu      sync.Mutex
	cron    *cron.Cron
	started bool
}

func New() *Scheduler {
	return &Scheduler{
		cron: cron.New(),
	}
}

func ValidateCron(expr string) error {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil
	}
	if strings.ContainsAny(expr, "\r\n;&|$`") {
		return fmt.Errorf("cron 表达式包含非法字符")
	}
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return fmt.Errorf("cron 表达式必须是标准 5 段格式（分 时 日 月 周）")
	}
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	if _, err := parser.Parse(expr); err != nil {
		return fmt.Errorf("无效的 cron 表达式: %w", err)
	}
	return nil
}

func (s *Scheduler) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started {
		s.cron.Start()
		s.started = true
	}
}

func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started {
		ctx := s.cron.Stop()
		<-ctx.Done()
		s.started = false
	}
}

// CronJob defines an additional scheduled maintenance job.
type CronJob struct {
	Cron string
	Fn   func()
}

// Sync replaces all scheduled jobs with current profiles, geodata, and extra maintenance crons.
func (s *Scheduler) Sync(
	profiles []config.Profile,
	geodataCron string,
	onProfileRefresh func(profileID string),
	onGeodataRefresh func(),
	extra ...CronJob,
) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, entry := range s.cron.Entries() {
		s.cron.Remove(entry.ID)
	}
	for _, p := range profiles {
		if p.Type != config.ProfileTypeSubscription || strings.TrimSpace(p.Cron) == "" {
			continue
		}
		if ValidateCron(p.Cron) != nil {
			continue
		}
		id := p.ID
		_, _ = s.cron.AddFunc(strings.TrimSpace(p.Cron), func() {
			onProfileRefresh(id)
		})
	}
	if strings.TrimSpace(geodataCron) != "" && ValidateCron(geodataCron) == nil && onGeodataRefresh != nil {
		_, _ = s.cron.AddFunc(strings.TrimSpace(geodataCron), onGeodataRefresh)
	}
	for _, job := range extra {
		expr := strings.TrimSpace(job.Cron)
		if expr == "" || job.Fn == nil || ValidateCron(expr) != nil {
			continue
		}
		fn := job.Fn
		_, _ = s.cron.AddFunc(expr, fn)
	}
}
