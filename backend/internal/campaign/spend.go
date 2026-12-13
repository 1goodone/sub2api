package campaign

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

type SpendTier struct {
	Amount     float64 `json:"amount"`
	PayPercent int     `json:"pay_percent"`
	Seconds    int     `json:"seconds"`
	Cap        float64 `json:"cap"`
}

func (s *Service) SpendAdmin(ctx context.Context) (json.RawMessage, error) {
	return s.dashboard(ctx, `SELECT coalesce(jsonb_agg(to_jsonb(s) || jsonb_build_object(
 'issued',r.issued,'saved',r.saved) ORDER BY s.id DESC),'[]'::jsonb)
 FROM spend_campaigns s CROSS JOIN LATERAL (
  SELECT count(*) issued,coalesce(sum(used),0) saved FROM model_cards WHERE spend_id=s.id
 ) r`)
}

type SpendCampaign struct {
	ID         int64       `json:"id"`
	Version    int         `json:"version"`
	Name       string      `json:"name"`
	Model      string      `json:"model"`
	StartsAt   time.Time   `json:"starts_at"`
	EndsAt     time.Time   `json:"ends_at"`
	PeriodDays int         `json:"period_days"`
	Enabled    bool        `json:"enabled"`
	Tiers      []SpendTier `json:"tiers"`
}

func (a *SpendCampaign) validate() error {
	a.Name = strings.TrimSpace(a.Name)
	a.Model = strings.ToLower(strings.TrimSpace(a.Model))
	if a.Name == "" || utf8.RuneCountInString(a.Name) > 60 || !modelID.MatchString(a.Model) {
		return invalid("请检查活动名称和计费模型 ID")
	}
	if a.StartsAt.Year() < 2000 || a.EndsAt.Year() >= 2200 || !a.EndsAt.After(a.StartsAt) ||
		a.PeriodDays < 1 || a.PeriodDays > 365 || a.StartsAt.Nanosecond() != 0 || a.EndsAt.Nanosecond() != 0 {
		return invalid("请选择精确到秒的活动起止时间，统计周期为 1 至 365 天")
	}
	if len(a.Tiers) < 1 || len(a.Tiers) > 8 {
		return invalid("需要 1 至 8 档奖励")
	}
	last, percent := 0.0, 100
	for _, t := range a.Tiers {
		if !amountOK(t.Amount) || t.Amount <= last || !amountOK(t.Cap) || t.Cap <= 0 {
			return invalid("消费门槛须递增，门槛和减免上限须为正数，最多两位小数")
		}
		if t.PayPercent < 1 || t.PayPercent >= percent || t.Seconds < 1 || t.Seconds > 365*86400 {
			return invalid("折扣需为 0.1 至 9.9 折且逐档降低，时长需为 1 秒至 365 天")
		}
		last, percent = t.Amount, t.PayPercent
	}
	return nil
}

// Freeze all thresholds and period boundaries on first enable, even after pausing.
func (s *Service) SaveSpend(ctx context.Context, a SpendCampaign) (int64, error) {
	if err := a.validate(); err != nil {
		return 0, err
	}
	tiers, err := json.Marshal(a.Tiers)
	if err != nil {
		return 0, err
	}
	args := []any{a.Name, a.Model, a.StartsAt, a.EndsAt, a.PeriodDays, string(tiers), a.Enabled}
	if a.ID == 0 {
		err = s.DB.QueryRowContext(ctx, `INSERT INTO spend_campaigns
   (name,model,starts_at,ends_at,period_days,tiers,enabled,locked)
   VALUES($1,$2,$3,$4,$5,$6,$7,$7) RETURNING id`, args...).Scan(&a.ID)
	} else {
		err = s.DB.QueryRowContext(ctx, `UPDATE spend_campaigns SET name=$1,model=$2,starts_at=$3,ends_at=$4,
   period_days=$5,tiers=$6,enabled=$7,locked=locked OR $7,version=version+1
   WHERE id=$8 AND version=$9 AND (NOT locked OR
    (name,model,starts_at,ends_at,period_days,tiers)=($1,$2,$3,$4,$5,$6)) RETURNING id`, append(args, a.ID, a.Version)...).Scan(&a.ID)
		if err == sql.ErrNoRows {
			return 0, conflict("配置已变更或已启用锁定，请刷新后重试")
		}
	}
	return a.ID, err
}
